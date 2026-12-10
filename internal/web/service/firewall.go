package service

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

// firewallBackend identifies which managed host-firewall manager is active.
type firewallBackend int

const (
	fwNone firewallBackend = iota
	fwUFW
	fwFirewalld
)

func (b firewallBackend) String() string {
	switch b {
	case fwUFW:
		return "ufw"
	case fwFirewalld:
		return "firewalld"
	default:
		return "none"
	}
}

// autoFirewallEnabled is on unless XUI_AUTO_FIREWALL is false-y, mirroring the
// XUI_ENABLE_FAIL2BAN convention.
func autoFirewallEnabled() bool {
	v, ok := os.LookupEnv("XUI_AUTO_FIREWALL")
	if !ok {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "false", "0", "off", "no":
		return false
	default:
		return true
	}
}

// runFirewallCmd runs a firewall command with a short timeout and returns its
// combined output plus error, so every call site can log uniformly.
func runFirewallCmd(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var buf bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return strings.TrimSpace(buf.String()), err
}

// detectFirewallBackend never falls back to raw iptables/nftables: those rules do not
// survive a reboot, and hosts without ufw/firewalld usually rely on a cloud security group.
func detectFirewallBackend() firewallBackend {
	// ufw prints "Status: active" when enabled.
	if out, err := runFirewallCmd("ufw", "status"); err == nil {
		if strings.Contains(strings.ToLower(out), "status: active") {
			return fwUFW
		}
	}
	// firewalld: `firewall-cmd --state` prints "running" and exits 0 when up.
	if out, err := runFirewallCmd("firewall-cmd", "--state"); err == nil {
		if strings.Contains(strings.ToLower(out), "running") {
			return fwFirewalld
		}
	}
	return fwNone
}

// openFirewallPorts is best-effort and idempotent: failures land in the returned summary,
// never in an error, because a firewall problem must not fail node creation.
func openFirewallPorts(ports []int, alsoUDP bool) string {
	protos := []string{"tcp"}
	if alsoUDP {
		protos = append(protos, "udp")
	}
	return openFirewallProtos(ports, protos)
}

func openFirewallProtos(ports []int, protos []string) string {
	if len(ports) == 0 {
		return ""
	}
	if !autoFirewallEnabled() {
		return "auto-firewall disabled (XUI_AUTO_FIREWALL); opened no ports"
	}
	backend := detectFirewallBackend()
	if backend == fwNone {
		msg := "no managed firewall (ufw/firewalld) active; skipped — ensure your cloud security group allows the new ports"
		logger.Info("one-click firewall:", msg)
		return msg
	}

	opened := 0
	var failed []string
	for _, port := range ports {
		for _, proto := range protos {
			if err := openOnePort(backend, port, proto); err != nil {
				failed = append(failed, fmt.Sprintf("%d/%s", port, proto))
				logger.Warning("one-click firewall: failed to open", port, proto, "via", backend.String(), ":", err)
			} else {
				opened++
			}
		}
	}
	// firewalld applies --permanent rules only after a reload.
	if backend == fwFirewalld {
		if out, err := runFirewallCmd("firewall-cmd", "--reload"); err != nil {
			logger.Warning("one-click firewall: firewalld reload failed:", out, err)
		}
	}

	summary := fmt.Sprintf("%s: opened %d rule(s) across %d port(s)", backend.String(), opened, len(ports))
	if len(failed) > 0 {
		summary += "; failed: " + strings.Join(failed, ", ")
	}
	logger.Info("one-click firewall:", summary)
	return summary
}

// openOnePort adds a single idempotent allow rule for one port/proto.
func openOnePort(backend firewallBackend, port int, proto string) error {
	p := strconv.Itoa(port)
	switch backend {
	case fwUFW:
		// `ufw allow <port>/<proto>` is idempotent (skips an existing rule).
		_, err := runFirewallCmd("ufw", "allow", p+"/"+proto)
		return err
	case fwFirewalld:
		// --permanent only takes effect after the caller's reload; ALREADY_ENABLED exits 0,
		// so repeating it is harmless.
		_, err := runFirewallCmd("firewall-cmd", "--permanent", "--add-port="+p+"/"+proto)
		return err
	default:
		return fmt.Errorf("no firewall backend")
	}
}
