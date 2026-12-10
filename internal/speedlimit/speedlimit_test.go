package speedlimit

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

type fakeHost struct {
	roots    map[string]string
	missing  map[string]bool
	commands []string
}

func (h *fakeHost) run(_ context.Context, _ string, name string, args ...string) (string, error) {
	h.commands = append(h.commands, name+" "+strings.Join(args, " "))
	if h.missing[name] {
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	if name == "tc" && len(args) >= 4 && args[0] == "qdisc" && args[1] == "show" {
		return h.roots[args[3]], nil
	}
	return "", nil
}

func newFakeShaper(h *fakeHost, devs ...string) *Shaper {
	s := &Shaper{run: h.run}
	s.devices = func(context.Context) ([]string, error) { return devs, nil }
	return s
}

func TestNftClassAndTcClassAgreeWhateverTheInputOrder(t *testing.T) {
	rules := []Rule{{ClientID: 7, RateKBps: 512}, {ClientID: 3, RateKBps: 2048}}
	steer := regexp.MustCompile(`meta mark 0x([0-9a-f]{8}) meta priority set 58:([0-9a-f]+)`)
	classOf := map[string]string{}
	for _, m := range steer.FindAllStringSubmatch(NftScript(rules), -1) {
		classOf[m[1]] = m[2]
	}
	rateOf := map[string]string{}
	for _, cmd := range TcCommands("eth0", rules) {
		if cmd[0] == "class" && cmd[7] != "58:1" {
			rateOf[strings.TrimPrefix(cmd[7], "58:")] = cmd[10]
		}
	}
	for mark, want := range map[string]string{"58000003": "16777216bit", "58000007": "4194304bit"} {
		if got := rateOf[classOf[mark]]; got != want {
			t.Fatalf("mark %s lands in class %q shaped at %q, want %s", mark, classOf[mark], got, want)
		}
	}
}

func TestSyncLeavesAnOperatorQdiscAloneButStillEnforcesDownloads(t *testing.T) {
	host := &fakeHost{roots: map[string]string{
		"eth0": "qdisc fq_codel 0: root refcnt 2 limit 10240p",
		"eth1": "qdisc cake 8001: root refcnt 2 bandwidth unlimited",
	}}
	s := newFakeShaper(host, "eth0", "eth1")
	err := s.Sync([]Rule{{ClientID: 1, RateKBps: 100}})
	var partial *PartialError
	if !errors.As(err, &partial) || len(partial.Problems) != 1 || !strings.HasPrefix(partial.Problems[0], "eth1:") {
		t.Fatalf("Sync error = %v, want a partial error naming only eth1", err)
	}
	if got := fmt.Sprint(s.Enforced()); got != fmt.Sprint([]Rule{{ClientID: 1, RateKBps: 100}}) {
		t.Fatalf("Enforced = %s after the nft table was applied", got)
	}
	for _, cmd := range host.commands {
		if strings.HasPrefix(cmd, "tc qdisc replace dev eth1") || strings.HasPrefix(cmd, "tc qdisc del dev eth1") {
			t.Fatalf("touched the operator's cake qdisc: %q", cmd)
		}
	}
}

func TestSyncRunsNothingForAnUnchangedRuleSet(t *testing.T) {
	host := &fakeHost{roots: map[string]string{"eth0": "qdisc noqueue 0: root refcnt 2"}}
	s := newFakeShaper(host, "eth0")
	rules := []Rule{{ClientID: 2, RateKBps: 300}, {ClientID: 1, RateKBps: 100}}
	if err := s.Sync(rules); err != nil {
		t.Fatalf("first Sync: %v", err)
	}
	host.commands = nil
	if err := s.Sync([]Rule{rules[1], rules[0]}); err != nil || len(host.commands) != 0 {
		t.Fatalf("re-sync of the same rules ran %q (err %v)", host.commands, err)
	}
}

func TestTeardownOnAHostWithoutNftIsNotAnError(t *testing.T) {
	host := &fakeHost{missing: map[string]bool{"nft": true}, roots: map[string]string{"eth0": "qdisc fq_codel 0: root"}}
	s := newFakeShaper(host, "eth0")
	if err := s.Sync(nil); err != nil {
		t.Fatalf("Sync(nil) without nft = %v, want nil: no rule was ever installed", err)
	}
	for _, cmd := range host.commands {
		if strings.HasPrefix(cmd, "tc qdisc del") {
			t.Fatalf("deleted a qdisc it never installed: %q", cmd)
		}
	}
}

// On 386/arm the int product wrapped rates above ~256 MB/s into a negative tc rate.
func TestUploadRateDoesNotWrapOnA32BitBuild(t *testing.T) {
	cmds := TcCommands("eth0", []Rule{{ClientID: 1, RateKBps: 300000}})
	got := cmds[len(cmds)-2]
	if rate := got[len(got)-3]; rate != "2457600000bit" {
		t.Fatalf("tc class rate = %q, want 2457600000bit", rate)
	}
}
