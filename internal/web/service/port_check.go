package service

import (
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// PortCheckItem is one port the panel expects to be reachable, with what this host can tell
// about it. Whether the provider's security group passes it is invisible from here.
type PortCheckItem struct {
	Port      int      `json:"port" example:"443"`
	Protocols []string `json:"protocols" example:"[\"tcp\",\"udp\"]"`
	Kind      string   `json:"kind" example:"inbound"`
	Name      string   `json:"name" example:"vless-reality"`
	Listening bool     `json:"listening" example:"true"`
	// Firewall is allowed, blocked, or none when no ufw/firewalld is active.
	Firewall string `json:"firewall" example:"allowed"`
}

// PortCheckResult lists the panel, subscription and local inbound ports.
type PortCheckResult struct {
	FirewallBackend string          `json:"firewallBackend" example:"ufw"`
	Items           []PortCheckItem `json:"items"`
}

// PortOpenRequest opens ports the check found blocked, for one protocol.
type PortOpenRequest struct {
	Ports    []int  `json:"ports" validate:"required,min=1,dive,gte=1,lte=65535" example:"[50001,50002]"`
	Protocol string `json:"protocol" validate:"oneof=tcp udp" example:"tcp"`
}

type portRange struct {
	from, to int
	proto    string // "" matches tcp and udp
}

func rulesAllow(rules []portRange, port int, proto string) bool {
	for _, pr := range rules {
		if port >= pr.from && port <= pr.to && (pr.proto == "" || pr.proto == proto) {
			return true
		}
	}
	return false
}

// listeningPorts reads /proc/net/{tcp,udp}[6]: TCP counts LISTEN (0A) sockets, UDP any bound one.
func listeningPorts(procNet string, tcp bool) map[int]bool {
	ports := map[int]bool{}
	for _, line := range strings.Split(procNet, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || !strings.HasSuffix(f[0], ":") {
			continue
		}
		if tcp && f[3] != "0A" {
			continue
		}
		i := strings.LastIndexByte(f[1], ':')
		if i < 0 {
			continue
		}
		if p, err := strconv.ParseInt(f[1][i+1:], 16, 32); err == nil && p > 0 {
			ports[int(p)] = true
		}
	}
	return ports
}

func parsePortSpec(spec, sep string) []portRange {
	proto := ""
	if i := strings.IndexByte(spec, '/'); i >= 0 {
		spec, proto = spec[:i], spec[i+1:]
	}
	var out []portRange
	for _, part := range strings.Split(spec, ",") {
		lo, hi, isRange := strings.Cut(part, sep)
		from, err := strconv.Atoi(lo)
		if err != nil {
			return nil
		}
		to := from
		if isRange {
			if to, err = strconv.Atoi(hi); err != nil {
				return nil
			}
		}
		out = append(out, portRange{from: from, to: to, proto: proto})
	}
	return out
}

// parseUfwRules keeps ALLOW rules from `ufw status`; app profiles such as OpenSSH are skipped.
func parseUfwRules(status string) []portRange {
	var rules []portRange
	for _, line := range strings.Split(status, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		action := f[1]
		if f[1] == "(v6)" && len(f) > 2 {
			action = f[2]
		}
		if action != "ALLOW" {
			continue
		}
		rules = append(rules, parsePortSpec(f[0], ":")...)
	}
	return rules
}

func parseFirewalldPorts(list string) []portRange {
	var rules []portRange
	for _, spec := range strings.Fields(list) {
		rules = append(rules, parsePortSpec(spec, "-")...)
	}
	return rules
}

func transportNames(bits transportBits) []string {
	var out []string
	if bits&transportTCP != 0 {
		out = append(out, "tcp")
	}
	if bits&transportUDP != 0 {
		out = append(out, "udp")
	}
	return out
}

// portCheckTargets skips node inbounds: they listen on another host.
func portCheckTargets(panelPort, subPort int) ([]PortCheckItem, error) {
	items := []PortCheckItem{{Port: panelPort, Protocols: []string{"tcp"}, Kind: "panel", Name: "panel"}}
	if subPort > 0 && subPort != panelPort {
		items = append(items, PortCheckItem{Port: subPort, Protocols: []string{"tcp"}, Kind: "sub", Name: "subscription"})
	}
	var inbounds []model.Inbound
	if err := database.GetDB().Where("node_id IS NULL AND port > 0").Order("id").Find(&inbounds).Error; err != nil {
		return nil, err
	}
	for _, ib := range inbounds {
		bits := inboundTransports(ib.Protocol, ib.StreamSettings, ib.Settings)
		items = append(items, PortCheckItem{Port: ib.Port, Protocols: transportNames(bits), Kind: "inbound", Name: ib.Remark})
	}
	return items, nil
}

func readProcNet(names ...string) string {
	var b strings.Builder
	for _, n := range names {
		if data, err := os.ReadFile("/proc/net/" + n); err == nil {
			b.Write(data)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// CheckPorts reports, for every port the panel expects to serve, whether something listens
// on it and whether the host firewall lets it in.
func (s *ServerService) CheckPorts() (*PortCheckResult, error) {
	var settings SettingService
	panelPort, err := settings.GetPort()
	if err != nil {
		return nil, err
	}
	subPort := 0
	if on, _ := settings.GetSubEnable(); on {
		subPort, _ = settings.GetSubPort()
	}
	items, err := portCheckTargets(panelPort, subPort)
	if err != nil {
		return nil, err
	}

	backend := detectFirewallBackend()
	var rules []portRange
	switch backend {
	case fwUFW:
		out, _ := runFirewallCmd("ufw", "status")
		rules = parseUfwRules(out)
	case fwFirewalld:
		out, _ := runFirewallCmd("firewall-cmd", "--list-ports")
		rules = parseFirewalldPorts(out)
	}
	tcp := listeningPorts(readProcNet("tcp", "tcp6"), true)
	udp := listeningPorts(readProcNet("udp", "udp6"), false)

	for i := range items {
		it := &items[i]
		it.Listening, it.Firewall = true, "allowed"
		if backend == fwNone {
			it.Firewall = "none"
		}
		for _, proto := range it.Protocols {
			if (proto == "tcp" && !tcp[it.Port]) || (proto == "udp" && !udp[it.Port]) {
				it.Listening = false
			}
			if backend != fwNone && !rulesAllow(rules, it.Port, proto) {
				it.Firewall = "blocked"
			}
		}
	}
	return &PortCheckResult{FirewallBackend: backend.String(), Items: items}, nil
}

// OpenPortsInFirewall opens the given ports for one protocol in ufw/firewalld.
func (s *ServerService) OpenPortsInFirewall(ports []int, protocol string) string {
	return openFirewallProtos(ports, []string{protocol})
}

// inboundFirewallProtos is empty when the host firewall is not in the path: node inbounds
// run on another host, and loopback or unix-socket listeners are never reached from outside.
func inboundFirewallProtos(ib *model.Inbound) []string {
	if ib.NodeID != nil || ib.Port <= 0 || strings.HasPrefix(ib.Listen, "/") || strings.HasPrefix(ib.Listen, "@") {
		return nil
	}
	if ip := net.ParseIP(ib.Listen); (ip != nil && ip.IsLoopback()) || ib.Listen == "localhost" {
		return nil
	}
	return transportNames(inboundTransports(ib.Protocol, ib.StreamSettings, ib.Settings))
}

// OpenInboundFirewall lets a local inbound's port through ufw/firewalld, because the
// installer turns ufw on and a beginner's new port would otherwise be silently blocked.
func OpenInboundFirewall(ib *model.Inbound) string {
	protos := inboundFirewallProtos(ib)
	if len(protos) == 0 {
		return ""
	}
	return openFirewallProtos([]int{ib.Port}, protos)
}
