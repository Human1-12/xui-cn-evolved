//go:build linux

package speedlimit

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	e2eNetns    = "xuisl"
	e2eHostDev  = "xuisl0"
	e2ePeerDev  = "xuisl1"
	e2eHostAddr = "10.98.0.1"
	e2ePeerAddr = "10.98.0.2"
	e2ePayload  = 2 << 20
	e2eServeEnv = "XUI_SPEEDLIMIT_E2E_SERVE"
)

func TestMain(m *testing.M) {
	if os.Getenv(e2eServeEnv) == "1" {
		serveE2E()
		return
	}
	os.Exit(m.Run())
}

// serveE2E runs inside the peer namespace: "D" streams the payload back, "U" sinks an
// upload and answers with how long the bytes took to arrive.
func serveE2E() {
	ln, err := net.Listen("tcp", e2ePeerAddr+":9000")
	if err != nil {
		os.Exit(2)
	}
	payload := make([]byte, e2ePayload)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			cmd := make([]byte, 1)
			if _, err := io.ReadFull(c, cmd); err != nil {
				return
			}
			if cmd[0] == 'D' {
				_, _ = c.Write(payload)
				return
			}
			start := time.Now()
			n, _ := io.Copy(io.Discard, c)
			fmt.Fprintf(c, "%d %d", n, time.Since(start).Milliseconds())
		}(conn)
	}
}

func sh(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func dialMarked(t *testing.T, mark uint32) net.Conn {
	t.Helper()
	d := net.Dialer{Timeout: 5 * time.Second, Control: func(_, _ string, rc syscall.RawConn) error {
		var serr error
		if err := rc.Control(func(fd uintptr) {
			if mark != 0 {
				serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_MARK, int(mark))
			}
		}); err != nil {
			return err
		}
		return serr
	}}
	conn, err := d.Dial("tcp", e2ePeerAddr+":9000")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return conn
}

func downloadKBps(t *testing.T, mark uint32) float64 {
	t.Helper()
	conn := dialMarked(t, mark)
	defer conn.Close()
	start := time.Now()
	if _, err := conn.Write([]byte("D")); err != nil {
		t.Fatalf("download request: %v", err)
	}
	n, err := io.Copy(io.Discard, conn)
	if err != nil || n != e2ePayload {
		t.Fatalf("download got %d bytes (err %v)", n, err)
	}
	return float64(n) / 1024 / time.Since(start).Seconds()
}

func uploadKBps(t *testing.T, mark uint32) float64 {
	t.Helper()
	conn := dialMarked(t, mark).(*net.TCPConn)
	defer conn.Close()
	if _, err := conn.Write(append([]byte("U"), make([]byte, e2ePayload)...)); err != nil {
		t.Fatalf("upload: %v", err)
	}
	_ = conn.CloseWrite()
	reply, _ := io.ReadAll(conn)
	var n, ms int64
	if _, err := fmt.Sscanf(string(reply), "%d %d", &n, &ms); err != nil || n != e2ePayload {
		t.Fatalf("upload reply %q (err %v)", reply, err)
	}
	return float64(n) / 1024 / (float64(max(ms, 1)) / 1000)
}

// TestKernelCapsOnlyTheMarkedClient drives real nft + tc through a veth pair; it needs
// root and XUI_SPEEDLIMIT_E2E=1 (CI does not run it).
func TestKernelCapsOnlyTheMarkedClient(t *testing.T) {
	if os.Getenv("XUI_SPEEDLIMIT_E2E") != "1" || os.Geteuid() != 0 {
		t.Skip("set XUI_SPEEDLIMIT_E2E=1 and run as root")
	}
	sh(t, "ip", "netns", "add", e2eNetns)
	t.Cleanup(func() { _ = exec.Command("ip", "netns", "del", e2eNetns).Run() })
	sh(t, "ip", "link", "add", e2eHostDev, "type", "veth", "peer", "name", e2ePeerDev)
	t.Cleanup(func() { _ = exec.Command("ip", "link", "del", e2eHostDev).Run() })
	sh(t, "ip", "link", "set", e2ePeerDev, "netns", e2eNetns)
	sh(t, "ip", "addr", "add", e2eHostAddr+"/24", "dev", e2eHostDev)
	sh(t, "ip", "link", "set", e2eHostDev, "up")
	sh(t, "ip", "-n", e2eNetns, "addr", "add", e2ePeerAddr+"/24", "dev", e2ePeerDev)
	sh(t, "ip", "-n", e2eNetns, "link", "set", e2ePeerDev, "up")

	server := exec.Command("ip", "netns", "exec", e2eNetns, os.Args[0])
	server.Env = append(os.Environ(), e2eServeEnv+"=1")
	if err := server.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	time.Sleep(500 * time.Millisecond)

	const rate = 256
	rule := Rule{ClientID: 4242, Email: "capped", RateKBps: rate}
	s := NewShaper()
	s.devices = func(context.Context) ([]string, error) { return []string{e2eHostDev}, nil }
	t.Cleanup(func() {
		if err := s.Sync(nil); err != nil {
			t.Errorf("teardown: %v", err)
		}
	})
	if err := s.Sync([]Rule{rule}); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	for name, got := range map[string]float64{
		"capped download": downloadKBps(t, rule.Mark()),
		"capped upload":   uploadKBps(t, rule.Mark()),
	} {
		if got > rate*1.5 || got < rate*0.3 {
			t.Errorf("%s ran at %.0f KB/s, want about %d", name, got, rate)
		}
	}
	if got := downloadKBps(t, 0); got < rate*4 {
		t.Errorf("unmarked download ran at %.0f KB/s; the cap leaked onto other traffic", got)
	}
	if got := uploadKBps(t, markPrefix|1); got < rate*4 {
		t.Errorf("upload of another client's mark ran at %.0f KB/s; caps must not be shared", got)
	}
	t.Log("rate", strconv.Itoa(rate), "KB/s verified")
}
