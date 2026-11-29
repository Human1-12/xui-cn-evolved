package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/speedlimit"
	"github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestSpeedLimitRulesCoverOnlyCappedClientsOnEnabledLocalInbounds(t *testing.T) {
	setupConflictDB(t)
	svc := &InboundService{}
	for _, in := range []*model.Inbound{
		{
			Tag: "in-46300-tcp", Enable: true, Listen: "127.0.0.1", Port: 46300, Protocol: model.VLESS,
			Settings: `{"clients":[` +
				`{"id":"44444444-4444-4444-4444-444444444444","email":"capped","enable":true,"speedLimit":512},` +
				`{"id":"55555555-5555-5555-5555-555555555555","email":"free","enable":true}` +
				`],"decryption":"none"}`,
			StreamSettings: `{"network":"tcp","security":"none"}`,
		},
		{
			Tag: "in-46301-tcp", Enable: false, Listen: "127.0.0.1", Port: 46301, Protocol: model.VLESS,
			Settings:       `{"clients":[{"id":"66666666-6666-6666-6666-666666666666","email":"parked","enable":true,"speedLimit":256}],"decryption":"none"}`,
			StreamSettings: `{"network":"tcp","security":"none"}`,
		},
	} {
		if _, _, err := svc.AddInbound(in); err != nil {
			t.Fatalf("AddInbound %s: %v", in.Tag, err)
		}
	}
	rules, err := svc.SpeedLimitRules()
	if err != nil {
		t.Fatalf("SpeedLimitRules: %v", err)
	}
	if len(rules) != 1 || rules[0].Email != "capped" || rules[0].RateKBps != 512 || rules[0].ClientID == 0 {
		t.Fatalf("rules = %+v, want only capped at 512 KB/s", rules)
	}
}

func TestSpeedLimitKeepsEveryBlockRuleAheadOfTheCappedClient(t *testing.T) {
	cfg := &xray.Config{
		API: json_util.RawMessage(`{"tag":"api","services":["StatsService"]}`),
		OutboundConfigs: json_util.RawMessage(`[
			{"tag":"warp","protocol":"wireguard","settings":{}},
			{"tag":"ipv6-out","protocol":"freedom","settings":{"domainStrategy":"UseIPv6"}},
			{"tag":"direct","protocol":"freedom","settings":{"domainStrategy":"UseIPv4"}},
			{"tag":"blocked","protocol":"blackhole","settings":{}}]`),
		RouterConfig: json_util.RawMessage(`{"domainStrategy":"AsIs","rules":[
			{"type":"field","inboundTag":["api"],"outboundTag":"api"},
			{"type":"field","ip":["geoip:private"],"outboundTag":"blocked"},
			{"type":"field","domain":["geosite:openai"],"outboundTag":"warp"},
			{"type":"field","protocol":["bittorrent"],"outboundTag":"blocked","ruleTag":"bt"},
			{"type":"field","user":["someone-else"],"port":"25","outboundTag":"blocked"}]}`),
	}
	rule := speedlimit.Rule{ClientID: 9, Email: "capped", RateKBps: 512}
	injectSpeedLimits(cfg, []speedlimit.Rule{rule})

	var routing struct {
		Rules []map[string]any `json:"rules"`
	}
	if err := json.Unmarshal(cfg.RouterConfig, &routing); err != nil {
		t.Fatalf("routing: %v", err)
	}
	var order []string
	for _, r := range routing.Rules {
		order = append(order, fmt.Sprintf("%v %v %v", r["outboundTag"], r["user"], r["ruleTag"]))
	}
	want := []string{
		"api <nil> <nil>", "blocked <nil> <nil>",
		"blocked [capped] <nil>", "xui-speed-9 [capped] <nil>",
		"warp <nil> <nil>", "blocked <nil> bt", "blocked [someone-else] <nil>",
	}
	if fmt.Sprint(order) != fmt.Sprint(want) {
		t.Fatalf("rule order =\n%q\nwant\n%q", order, want)
	}

	var outbounds []map[string]any
	decoder := json.NewDecoder(bytes.NewReader(cfg.OutboundConfigs))
	decoder.UseNumber()
	if err := decoder.Decode(&outbounds); err != nil {
		t.Fatalf("outbounds: %v", err)
	}
	last := outbounds[len(outbounds)-1]
	got := fmt.Sprintf("%v %v %v %v", last["tag"], last["protocol"], last["settings"], last["streamSettings"])
	if wantOut := fmt.Sprintf("xui-speed-9 freedom map[domainStrategy:UseIPv4] map[sockopt:map[mark:%d]]", rule.Mark()); got != wantOut {
		t.Fatalf("speed outbound = %s, want %s", got, wantOut)
	}
}
