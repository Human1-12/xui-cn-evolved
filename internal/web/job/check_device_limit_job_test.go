package job

import (
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func seedDeviceLimitedClient(t *testing.T) {
	t.Helper()
	setupIntegrationDB(t)
	in := &model.Inbound{
		Tag: "in-46200-tcp", Enable: true, Listen: "127.0.0.1", Port: 46200, Protocol: model.VLESS,
		Settings:       `{"clients":[{"id":"33333333-3333-3333-3333-333333333333","email":"family","enable":true,"deviceLimit":2}],"decryption":"none"}`,
		StreamSettings: `{"network":"tcp","security":"none"}`,
	}
	if _, _, err := (&service.InboundService{}).AddInbound(in); err != nil {
		t.Fatalf("AddInbound: %v", err)
	}
}

func onlineIPs(ips ...string) []xray.OnlineUser {
	user := xray.OnlineUser{Email: "family"}
	for _, ip := range ips {
		user.IPs = append(user.IPs, xray.OnlineIP{IP: ip})
	}
	return []xray.OnlineUser{user}
}

func blockedUntil(t *testing.T) int64 {
	t.Helper()
	var rec model.ClientRecord
	if err := database.GetDB().Where("email = ?", "family").First(&rec).Error; err != nil {
		t.Fatalf("reload family: %v", err)
	}
	return rec.DeviceBlockedUntil
}

func TestDeviceLimitJobBlocksOnlyAfterTheGracePeriod(t *testing.T) {
	seedDeviceLimitedClient(t)
	clock := time.Now()
	online := onlineIPs("1.1.1.1", "2.2.2.2", "3.3.3.3")
	j := NewCheckDeviceLimitJob()
	j.now = func() time.Time { return clock }
	j.onlineUsers = func() ([]xray.OnlineUser, bool, error) { return online, true, nil }

	j.Run()
	clock = clock.Add(deviceLimitGrace - time.Second)
	j.Run()
	if got := blockedUntil(t); got != 0 {
		t.Fatalf("blocked inside the grace period (until %d)", got)
	}

	clock = clock.Add(time.Second)
	j.Run()
	if got, want := blockedUntil(t), clock.Add(deviceLimitBlock).UnixMilli(); got != want {
		t.Fatalf("device_blocked_until = %d, want %d once the grace period ran out", got, want)
	}

	clock = clock.Add(deviceLimitBlock)
	online = nil
	j.Run()
	if got := blockedUntil(t); got != 0 {
		t.Fatalf("still blocked (until %d) after the block expired", got)
	}
}

func TestDeviceLimitJobForgetsAViolationThatEnds(t *testing.T) {
	seedDeviceLimitedClient(t)
	clock := time.Now()
	online := onlineIPs("1.1.1.1", "2.2.2.2", "3.3.3.3")
	j := NewCheckDeviceLimitJob()
	j.now = func() time.Time { return clock }
	j.onlineUsers = func() ([]xray.OnlineUser, bool, error) { return online, true, nil }

	j.Run()
	clock = clock.Add(time.Minute)
	online = onlineIPs("1.1.1.1", "2.2.2.2")
	j.Run()
	clock = clock.Add(time.Minute)
	online = onlineIPs("1.1.1.1", "2.2.2.2", "4.4.4.4")
	j.Run()
	clock = clock.Add(deviceLimitGrace - time.Minute)
	j.Run()
	if got := blockedUntil(t); got != 0 {
		t.Fatalf("blocked (until %d) although the client dropped back to its limit mid-grace", got)
	}
}
