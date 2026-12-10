package service

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func setupOneClickDB(t *testing.T) {
	t.Helper()
	setupConflictDB(t)
	t.Setenv("XUI_AUTO_FIREWALL", "false")
}

func loadOneClickInbound(t *testing.T, id int) (model.Inbound, map[string]any, map[string]any) {
	t.Helper()
	var ib model.Inbound
	if err := database.GetDB().First(&ib, id).Error; err != nil {
		t.Fatalf("load inbound %d: %v", id, err)
	}
	var settings, stream map[string]any
	if err := json.Unmarshal([]byte(ib.Settings), &settings); err != nil {
		t.Fatalf("inbound %d settings: %v", id, err)
	}
	if err := json.Unmarshal([]byte(ib.StreamSettings), &stream); err != nil {
		t.Fatalf("inbound %d streamSettings: %v", id, err)
	}
	return ib, settings, stream
}

func firstOneClickClient(t *testing.T, settings map[string]any) map[string]any {
	t.Helper()
	clients, _ := settings["clients"].([]any)
	if len(clients) != 1 {
		t.Fatalf("clients = %v, want exactly one", settings["clients"])
	}
	client, _ := clients[0].(map[string]any)
	return client
}

func TestOneClickSkipsTakenPortsAndTheXrayAPIPort(t *testing.T) {
	setupOneClickDB(t)
	seedInboundConflict(t, "holder", "", 30001, model.VLESS, `{"network":"tcp"}`, `{"clients":[]}`)
	apiPort := reservedAPIPort()

	result, _, err := (&InboundService{}).BatchCreateRealityVision(1, OneClickRealityRequest{
		Count: 3, PortStart: 30000, Protocol: "vlessTcp",
	})
	if err != nil {
		t.Fatalf("BatchCreateRealityVision: %v", err)
	}
	if result.Created != 3 || result.Failed != 0 {
		t.Fatalf("created=%d failed=%d errors=%v, want 3/0", result.Created, result.Failed, result.Errors)
	}
	got := []int{result.Inbounds[0].Port, result.Inbounds[1].Port, result.Inbounds[2].Port}
	want := []int{30000, 30002, 30003}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ports = %v, want %v (30001 is taken)", got, want)
		}
	}

	apiResult, _, err := (&InboundService{}).BatchCreateRealityVision(1, OneClickRealityRequest{
		Count: 1, PortStart: apiPort, Protocol: "vmess",
	})
	if err != nil {
		t.Fatalf("BatchCreateRealityVision at API port: %v", err)
	}
	if apiResult.Inbounds[0].Port == apiPort {
		t.Fatalf("one-click handed out the reserved xray API port %d", apiPort)
	}
}

func TestOneClickPresetsBuildCertificateFreeInbounds(t *testing.T) {
	cases := []struct {
		protocol     string
		wantProtocol model.Protocol
		wantRemark   string
		check        func(t *testing.T, settings, client map[string]any)
	}{
		{
			protocol: "ss2022", wantProtocol: model.Shadowsocks, wantRemark: "ss-01",
			check: func(t *testing.T, settings, client map[string]any) {
				if settings["method"] != "2022-blake3-aes-256-gcm" {
					t.Fatalf("method = %v", settings["method"])
				}
				for _, key := range []any{settings["password"], client["password"]} {
					raw, err := base64.StdEncoding.DecodeString(fmt.Sprint(key))
					if err != nil || len(raw) != 32 {
						t.Fatalf("PSK %v is not 32 base64 bytes (err %v)", key, err)
					}
				}
				if settings["password"] == client["password"] {
					t.Fatal("server PSK and client key must be generated independently")
				}
			},
		},
		{
			protocol: "vmess", wantProtocol: model.VMESS, wantRemark: "vmess-01",
			check: func(t *testing.T, _, client map[string]any) {
				if _, hasAlterID := client["alterId"]; hasAlterID {
					t.Fatalf("vmess client carries legacy alterId: %v", client)
				}
			},
		},
		{
			protocol: "VLESSTCP", wantProtocol: model.VLESS, wantRemark: "vless-01",
			check: func(t *testing.T, _, client map[string]any) {
				if flow, _ := client["flow"].(string); flow != "" {
					t.Fatalf("flow = %q, xray rejects a vision flow without TLS/REALITY", flow)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.protocol, func(t *testing.T) {
			setupOneClickDB(t)
			result, _, err := (&InboundService{}).BatchCreateRealityVision(1, OneClickRealityRequest{
				Count: 1, PortStart: 31000, Protocol: tc.protocol,
			})
			if err != nil {
				t.Fatalf("BatchCreateRealityVision: %v", err)
			}
			if result.Created != 1 {
				t.Fatalf("created=%d errors=%v, want 1", result.Created, result.Errors)
			}
			ib, settings, stream := loadOneClickInbound(t, result.Inbounds[0].Id)
			if ib.Protocol != tc.wantProtocol || ib.Remark != tc.wantRemark {
				t.Fatalf("protocol=%q remark=%q, want %q %q", ib.Protocol, ib.Remark, tc.wantProtocol, tc.wantRemark)
			}
			if stream["security"] != "none" || stream["network"] != "tcp" {
				t.Fatalf("stream = %v, want tcp with security none", stream)
			}
			client := firstOneClickClient(t, settings)
			if client["email"] != result.Inbounds[0].Email {
				t.Fatalf("stored email %v != reported %q", client["email"], result.Inbounds[0].Email)
			}
			tc.check(t, settings, client)
		})
	}
}

func TestOneClickClampsCountAndGivesEveryNodeItsOwnIdentity(t *testing.T) {
	setupOneClickDB(t)
	result, _, err := (&InboundService{}).BatchCreateRealityVision(1, OneClickRealityRequest{
		Count: 500, PortStart: 32000, Protocol: "vmess",
	})
	if err != nil {
		t.Fatalf("BatchCreateRealityVision: %v", err)
	}
	if result.Requested != 100 || result.Created != 100 {
		t.Fatalf("requested=%d created=%d, want the 100-node cap", result.Requested, result.Created)
	}
	seenIDs := map[string]bool{}
	seenSubIDs := map[string]bool{}
	for _, created := range result.Inbounds {
		_, settings, _ := loadOneClickInbound(t, created.Id)
		client := firstOneClickClient(t, settings)
		id, _ := client["id"].(string)
		subID, _ := client["subId"].(string)
		if seenIDs[id] || seenSubIDs[subID] {
			t.Fatalf("node %s reuses id %q / subId %q", created.Remark, id, subID)
		}
		seenIDs[id], seenSubIDs[subID] = true, true
	}
}

func TestOneClickReportsExhaustedPortRange(t *testing.T) {
	setupOneClickDB(t)
	result, _, err := (&InboundService{}).BatchCreateRealityVision(1, OneClickRealityRequest{
		Count: 3, PortStart: 65534, Protocol: "vmess",
	})
	if err != nil {
		t.Fatalf("BatchCreateRealityVision: %v", err)
	}
	if result.Created != 2 || result.Failed != 1 {
		t.Fatalf("created=%d failed=%d, want 2/1", result.Created, result.Failed)
	}
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "ran out of free ports at/above 65534; 1 node(s) not created") {
		t.Fatalf("errors = %v", result.Errors)
	}
}

func TestOneClickRealityFailsFastWithoutXrayBinary(t *testing.T) {
	setupOneClickDB(t)
	t.Setenv("XUI_BIN_FOLDER", t.TempDir())
	_, _, err := (&InboundService{}).BatchCreateRealityVision(1, OneClickRealityRequest{Count: 2, Protocol: "bogus"})
	if err == nil || !strings.HasPrefix(err.Error(), "reality keygen failed (is the xray binary present?)") {
		t.Fatalf("err = %v, want the fail-fast keygen error (unknown protocol falls back to reality)", err)
	}
	var count int64
	database.GetDB().Model(&model.Inbound{}).Count(&count)
	if count != 0 {
		t.Fatalf("%d inbounds were created before the batch failed", count)
	}
}
