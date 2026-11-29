package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

const deviceLimitTag = "in-46100-tcp"

func seedDeviceLimitInbound(t *testing.T, deviceLimit int) {
	t.Helper()
	setupConflictDB(t)
	settings := `{"clients":[` +
		`{"id":"11111111-1111-1111-1111-111111111111","email":"phone","enable":true,"deviceLimit":` + jsonInt(deviceLimit) + `},` +
		`{"id":"22222222-2222-2222-2222-222222222222","email":"laptop","enable":true}` +
		`],"decryption":"none"}`
	in := &model.Inbound{
		Tag: deviceLimitTag, Enable: true, Listen: "127.0.0.1", Port: 46100, Protocol: model.VLESS,
		Settings: settings, StreamSettings: `{"network":"tcp","security":"none"}`,
	}
	if _, _, err := (&InboundService{}).AddInbound(in); err != nil {
		t.Fatalf("AddInbound: %v", err)
	}
}

func jsonInt(v int) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func emittedClientEmails(t *testing.T) []string {
	t.Helper()
	cfg, err := (&XrayService{}).GetXrayConfig()
	if err != nil {
		t.Fatalf("GetXrayConfig: %v", err)
	}
	for i := range cfg.InboundConfigs {
		if cfg.InboundConfigs[i].Tag != deviceLimitTag {
			continue
		}
		var settings struct {
			Clients []struct {
				Email string `json:"email"`
			} `json:"clients"`
		}
		if err := json.Unmarshal(cfg.InboundConfigs[i].Settings, &settings); err != nil {
			t.Fatalf("decode emitted settings: %v", err)
		}
		emails := make([]string, 0, len(settings.Clients))
		for _, c := range settings.Clients {
			emails = append(emails, c.Email)
		}
		return emails
	}
	t.Fatalf("inbound %s missing from the generated config", deviceLimitTag)
	return nil
}

func TestDeviceLimitIsStoredOnTheClientRecord(t *testing.T) {
	seedDeviceLimitInbound(t, 2)
	limits, err := (&InboundService{}).DeviceLimitsFor([]string{"phone", "laptop", "ghost"})
	if err != nil {
		t.Fatalf("DeviceLimitsFor: %v", err)
	}
	if len(limits) != 1 || limits["phone"] != 2 {
		t.Fatalf("limits = %v, want only phone=2", limits)
	}
}

func TestDeviceBlockKeepsClientOutOfXrayUntilItExpires(t *testing.T) {
	seedDeviceLimitInbound(t, 1)
	svc := &InboundService{}
	now := time.Now()

	blocked, err := svc.BlockClientForDevices("phone", now.Add(time.Minute))
	if err != nil || !blocked {
		t.Fatalf("BlockClientForDevices = %v, %v; want true, nil", blocked, err)
	}
	if got := strings.Join(emittedClientEmails(t), ","); got != "laptop" {
		t.Fatalf("emitted clients while blocked = %q, want only laptop", got)
	}
	again, err := svc.BlockClientForDevices("phone", now.Add(2*time.Minute))
	if err != nil || again {
		t.Fatalf("re-blocking an already blocked client = %v, %v; want false, nil", again, err)
	}

	released, err := svc.UnblockExpiredDeviceClients(now.Add(30 * time.Second))
	if err != nil || len(released) != 0 {
		t.Fatalf("unblock before expiry released %v (err %v)", released, err)
	}
	released, err = svc.UnblockExpiredDeviceClients(now.Add(61 * time.Second))
	if err != nil || strings.Join(released, ",") != "phone" {
		t.Fatalf("unblock after expiry released %v (err %v), want [phone]", released, err)
	}
	var rec model.ClientRecord
	if err := database.GetDB().Where("email = ?", "phone").First(&rec).Error; err != nil {
		t.Fatalf("reload phone: %v", err)
	}
	if rec.DeviceBlockedUntil != 0 {
		t.Fatalf("device_blocked_until = %d after release, want 0", rec.DeviceBlockedUntil)
	}
	if got := strings.Join(emittedClientEmails(t), ","); got != "phone,laptop" {
		t.Fatalf("emitted clients after release = %q, want phone,laptop", got)
	}
}
