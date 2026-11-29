// Package speedlimit enforces per-client bandwidth caps on Linux. Xray has no rate
// limiter, so each capped client egresses through its own fwmark-tagged outbound.
package speedlimit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Rule caps one client. RateKBps is kilobytes (1024 bytes) per second, applied to
// upload and download separately.
type Rule struct {
	ClientID int
	Email    string
	RateKBps int
}

const (
	markPrefix uint32 = 0x58000000
	markMask   uint32 = 0xff000000
	tcHandle          = "58"
	tableName         = "xui_speed"
	// OutboundTagPrefix marks the generated outbounds; no operator tag should use it.
	OutboundTagPrefix = "xui-speed-"
	// The default class only has to outrun the NIC; HTB caps quantum at 200000.
	unshapedRate = "10gbit"
)

// Mark is the fwmark the client's outbound sockets carry; the low 24 bits are the
// client id, so it stays stable across restarts and never collides between clients.
func (r Rule) Mark() uint32 {
	return markPrefix | uint32(r.ClientID)&^markMask
}

// OutboundTag names the xray freedom outbound that carries this client's traffic.
func (r Rule) OutboundTag() string {
	return OutboundTagPrefix + strconv.Itoa(r.ClientID)
}

func classMinor(index int) string {
	return strconv.FormatUint(uint64(index)+0x10, 16)
}

func sortedRules(rules []Rule) []Rule {
	sorted := slices.Clone(rules)
	slices.SortFunc(sorted, func(a, b Rule) int { return a.ClientID - b.ClientID })
	return sorted
}

func (r Rule) burstKB() int {
	return max(r.RateKBps/2, 32)
}

// NftScript renders the whole table: marks are copied onto conntrack so download
// packets can be policed, and upload packets are steered into their HTB class.
func NftScript(rules []Rule) string {
	rules = sortedRules(rules)
	var b strings.Builder
	fmt.Fprintf(&b, "table inet %s\ndelete table inet %s\n", tableName, tableName)
	if len(rules) == 0 {
		return b.String()
	}
	fmt.Fprintf(&b, "table inet %s {\n", tableName)
	fmt.Fprintf(&b, "\tchain output {\n\t\ttype route hook output priority mangle; policy accept;\n")
	fmt.Fprintf(&b, "\t\tmeta mark & 0x%08x == 0x%08x ct mark set meta mark\n\t}\n", markMask, markPrefix)
	fmt.Fprintf(&b, "\tchain postrouting {\n\t\ttype filter hook postrouting priority mangle; policy accept;\n")
	for i, r := range rules {
		fmt.Fprintf(&b, "\t\tmeta mark 0x%08x meta priority set %s:%s\n", r.Mark(), tcHandle, classMinor(i))
	}
	fmt.Fprintf(&b, "\t}\n\tchain prerouting {\n\t\ttype filter hook prerouting priority mangle; policy accept;\n")
	for _, r := range rules {
		fmt.Fprintf(&b, "\t\tct mark 0x%08x limit rate over %d kbytes/second burst %d kbytes drop\n", r.Mark(), r.RateKBps, r.burstKB())
	}
	fmt.Fprintf(&b, "\t}\n}\n")
	return b.String()
}

// TcCommands builds the HTB tree for one interface: a default class that leaves
// other traffic alone plus one capped class per client.
func TcCommands(dev string, rules []Rule) [][]string {
	rules = sortedRules(rules)
	root := tcHandle + ":"
	cmds := [][]string{
		{"qdisc", "replace", "dev", dev, "root", "handle", root, "htb", "default", "1"},
		{"class", "replace", "dev", dev, "parent", root, "classid", root + "1", "htb", "rate", unshapedRate, "quantum", "200000"},
		{"qdisc", "replace", "dev", dev, "parent", root + "1", "fq_codel"},
	}
	for i, r := range rules {
		classID := root + classMinor(i)
		rate := strconv.FormatInt(int64(r.RateKBps)*8192, 10) + "bit"
		cmds = append(cmds,
			[]string{"class", "replace", "dev", dev, "parent", root, "classid", classID, "htb", "rate", rate, "ceil", rate},
			[]string{"qdisc", "replace", "dev", dev, "parent", classID, "fq_codel"},
		)
	}
	return cmds
}

// replaceableRootQdiscs are kernel defaults the shaper may take over; anything else
// (cake, a hand-built tree) belongs to the operator and is left alone.
var replaceableRootQdiscs = []string{"noqueue", "pfifo_fast", "fq_codel", "fq", "mq", "pfifo", "htb " + tcHandle + ":"}

type runner func(ctx context.Context, stdin string, name string, args ...string) (string, error)

func execRunner(ctx context.Context, stdin string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// Shaper applies a rule set idempotently and only touches the host when it changes.
type Shaper struct {
	mu       sync.Mutex
	run      runner
	devices  func(ctx context.Context) ([]string, error)
	applied  string
	enforced []Rule
	devs     []string
}

var Default = NewShaper()

func NewShaper() *Shaper {
	s := &Shaper{run: execRunner}
	s.devices = s.egressDevices
	return s
}

// Supported reports whether this host can shape at all; elsewhere no rule is enforced.
func Supported() bool { return runtime.GOOS == "linux" }

// PartialError means downloads are capped but some interface refused upload shaping.
type PartialError struct{ Problems []string }

func (e *PartialError) Error() string {
	return "upload shaping incomplete (downloads are still capped): " + strings.Join(e.Problems, "; ")
}

// Enforced lists the rules whose fwmark the kernel currently polices. Only these may
// get a marked outbound: SO_MARK without the matching nft table caps nothing.
func (s *Shaper) Enforced() []Rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.enforced)
}

// Sync makes the host match rules. An empty set removes everything the shaper
// installed; an unchanged set is a no-op.
func (s *Shaper) Sync(rules []Rule) error {
	if !Supported() {
		if len(rules) > 0 {
			return errors.New("speed limits need Linux (nftables + tc)")
		}
		return nil
	}
	rules = sortedRules(rules)
	key := fmt.Sprint(rules)
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == s.applied {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if len(rules) == 0 {
		err := s.teardown(ctx)
		if err == nil {
			s.applied = key
			s.enforced = nil
		}
		return err
	}
	if out, err := s.run(ctx, NftScript(rules), "nft", "-f", "-"); err != nil {
		return fmt.Errorf("nft: %w: %s", err, out)
	}
	s.enforced = rules
	devs, err := s.devices(ctx)
	if err != nil {
		return &PartialError{Problems: []string{err.Error()}}
	}
	var problems []string
	for _, dev := range devs {
		if err := s.shapeDevice(ctx, dev, rules); err != nil {
			problems = append(problems, err.Error())
		}
	}
	for _, old := range s.devs {
		if !slices.Contains(devs, old) {
			s.dropOwnRoot(ctx, old)
		}
	}
	s.devs = devs
	if len(problems) > 0 {
		return &PartialError{Problems: problems}
	}
	s.applied = key
	return nil
}

func (s *Shaper) shapeDevice(ctx context.Context, dev string, rules []Rule) error {
	current, err := s.run(ctx, "", "tc", "qdisc", "show", "dev", dev, "root")
	if err != nil {
		return fmt.Errorf("%s: tc: %w: %s", dev, err, current)
	}
	if !rootIsReplaceable(current) {
		return fmt.Errorf("%s: root qdisc %q is not a kernel default, left untouched", dev, current)
	}
	if isOwnRoot(current) {
		if out, err := s.run(ctx, "", "tc", "qdisc", "del", "dev", dev, "root"); err != nil {
			return fmt.Errorf("%s: reset htb: %w: %s", dev, err, out)
		}
	}
	for _, args := range TcCommands(dev, rules) {
		out, err := s.run(ctx, "", "tc", args...)
		if err != nil && !isLeafQdisc(args) {
			return fmt.Errorf("%s: tc %s: %w: %s", dev, strings.Join(args, " "), err, out)
		}
	}
	return nil
}

// isLeafQdisc spots the fq_codel leaves: they only trim queueing delay, and a kernel
// without the module still caps correctly on HTB's default leaf.
func isLeafQdisc(args []string) bool {
	return args[0] == "qdisc" && slices.Contains(args, "parent")
}

func isOwnRoot(show string) bool {
	return strings.HasPrefix(strings.TrimPrefix(strings.TrimSpace(show), "qdisc "), "htb "+tcHandle+": ")
}

func rootIsReplaceable(show string) bool {
	kind := strings.TrimPrefix(strings.TrimSpace(show), "qdisc ")
	if kind == "" {
		return true
	}
	for _, allowed := range replaceableRootQdiscs {
		if strings.HasPrefix(kind, allowed+" ") || kind == allowed {
			return true
		}
	}
	return false
}

func (s *Shaper) dropOwnRoot(ctx context.Context, dev string) {
	if current, err := s.run(ctx, "", "tc", "qdisc", "show", "dev", dev, "root"); err == nil && isOwnRoot(current) {
		_, _ = s.run(ctx, "", "tc", "qdisc", "del", "dev", dev, "root")
	}
}

// teardown removes the table and our HTB roots; a host without nft never had any.
func (s *Shaper) teardown(ctx context.Context) error {
	if out, err := s.run(ctx, NftScript(nil), "nft", "-f", "-"); err != nil && !errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("nft: %w: %s", err, out)
	}
	devs := s.devs
	if len(devs) == 0 {
		devs, _ = s.devices(ctx)
	}
	for _, dev := range devs {
		s.dropOwnRoot(ctx, dev)
	}
	s.devs = nil
	return nil
}

// egressDevices are the interfaces carrying the default routes, where xray's
// outbound connections leave the host.
func (s *Shaper) egressDevices(ctx context.Context) ([]string, error) {
	var devs []string
	for _, family := range []string{"-4", "-6"} {
		out, err := s.run(ctx, "", "ip", family, "-o", "route", "show", "default")
		if err != nil {
			continue
		}
		for _, dev := range parseRouteDevices(out) {
			if !slices.Contains(devs, dev) {
				devs = append(devs, dev)
			}
		}
	}
	if len(devs) == 0 {
		return nil, errors.New("no default route found to shape")
	}
	return devs, nil
}

func parseRouteDevices(out string) []string {
	var devs []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == "dev" {
				devs = append(devs, fields[i+1])
				break
			}
		}
	}
	return devs
}
