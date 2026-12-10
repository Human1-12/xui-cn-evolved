package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func localLandingInbound(t *testing.T, port int) *model.Inbound {
	t.Helper()
	in := &model.Inbound{
		UserId: 1, Enable: true, Port: port, Protocol: model.VLESS, Remark: "jp",
		Settings:       fmt.Sprintf(`{"clients":[{"id":"%s","email":"landing-%d","enable":true}],"decryption":"none"}`, uuid.NewString(), port),
		StreamSettings: `{"network":"tcp","security":"none"}`,
	}
	created, _, err := (&InboundService{}).AddInbound(in)
	if err != nil {
		t.Fatalf("AddInbound landing: %v", err)
	}
	return created
}

func landingHosts(t *testing.T, inboundId int) []string {
	t.Helper()
	var hosts []model.Host
	if err := database.GetDB().Where("inbound_id = ?", inboundId).Order("sort_order, id").Find(&hosts).Error; err != nil {
		t.Fatalf("load hosts: %v", err)
	}
	var out []string
	for _, h := range hosts {
		out = append(out, fmt.Sprintf("%s@%s:%d", h.Remark, h.Address, h.Port))
	}
	return out
}

func TestPortForwardRelayOnANodeForwardsToTheLandingAndKeepsTheDirectLine(t *testing.T) {
	setupOneClickDB(t)
	f := newFakeNodeHTTP(t)
	relayNode := realNodeInbound(t, f, 30002, nil).NodeID
	localLandingInbound(t, 30001)
	landing := localLandingInbound(t, 443)

	res, _, err := (&InboundService{}).CreatePortForwardRelay(1, PortForwardRelayRequest{
		LandingInboundId: landing.Id, RelayNodeId: relayNode,
		LandingAddress: "jp.example.com", RelayRemark: "via-relay",
	})
	if err != nil {
		t.Fatalf("CreatePortForwardRelay: %v", err)
	}
	var relay model.Inbound
	if err := database.GetDB().First(&relay, res.RelayInboundId).Error; err != nil {
		t.Fatalf("load relay inbound: %v", err)
	}
	var settings map[string]any
	_ = json.Unmarshal([]byte(relay.Settings), &settings)
	got := fmt.Sprintf("%s node=%v port=%d -> %v:%v %v", relay.Protocol, *relay.NodeID == *relayNode, relay.Port,
		settings["rewriteAddress"], settings["rewritePort"], settings["allowedNetwork"])
	if want := "tunnel node=true port=30001 -> jp.example.com:443 tcp,udp"; got != want {
		t.Fatalf("relay inbound = %q, want %q (30001 is only taken locally, not on the node)", got, want)
	}
	var node model.Node
	_ = database.GetDB().First(&node, *relayNode).Error
	if !node.ConfigDirty {
		t.Fatal("relay node not marked dirty, so the reconcile never pushes the relay inbound")
	}
	if !res.FirewallOnNode || res.Firewall != "" {
		t.Fatalf("firewall result = %+v, want the node flagged and no local rule attempted", res)
	}
	hosts := landingHosts(t, landing.Id)
	if fmt.Sprint(hosts) != fmt.Sprint([]string{"direct@:0", fmt.Sprintf("via-relay@%s:30001", res.RelayAddress)}) {
		t.Fatalf("landing hosts = %q, want the blank direct host first, then the relay", hosts)
	}
}

func TestPortForwardRelayAddsOnlyTheRelayLineWhenHostsExist(t *testing.T) {
	setupOneClickDB(t)
	f := newFakeNodeHTTP(t)
	landing := realNodeInbound(t, f, 443, nil)
	if err := database.GetDB().Create(&model.Host{InboundId: landing.Id, Remark: "cdn", Address: "cdn.example.com"}).Error; err != nil {
		t.Fatalf("seed host: %v", err)
	}

	res, _, err := (&InboundService{}).CreatePortForwardRelay(1, PortForwardRelayRequest{
		LandingInboundId: landing.Id, RelayAddress: "relay.example.com", RelayPort: 40002,
	})
	if err != nil {
		t.Fatalf("CreatePortForwardRelay: %v", err)
	}
	var relay model.Inbound
	_ = database.GetDB().First(&relay, res.RelayInboundId).Error
	if relay.NodeID != nil || res.LandingAddress != "127.0.0.1" {
		t.Fatalf("relay node=%v landing address=%q, want a local relay aimed at the node's address", relay.NodeID, res.LandingAddress)
	}
	hosts := landingHosts(t, landing.Id)
	if fmt.Sprint(hosts) != fmt.Sprint([]string{"cdn@cdn.example.com:0", "relay@relay.example.com:40002"}) {
		t.Fatalf("landing hosts = %q, want the existing host untouched plus the relay", hosts)
	}
}

func TestPortForwardRelayRefusesARelayOnTheLandingMachine(t *testing.T) {
	setupOneClickDB(t)
	landing := localLandingInbound(t, 30010)
	_, _, err := (&InboundService{}).CreatePortForwardRelay(1, PortForwardRelayRequest{
		LandingInboundId: landing.Id, RelayAddress: "x", LandingAddress: "y",
	})
	if !errors.Is(err, errRelaySameMachine) {
		t.Fatalf("err = %v, want errRelaySameMachine", err)
	}
	var tunnels int64
	database.GetDB().Model(&model.Inbound{}).Where("protocol = ?", model.Tunnel).Count(&tunnels)
	if tunnels != 0 {
		t.Fatalf("%d tunnel inbound(s) created for a refused relay", tunnels)
	}
}

func TestPortForwardRelayRejectsAnOutOfRangePort(t *testing.T) {
	setupOneClickDB(t)
	landing := localLandingInbound(t, 30011)
	f := newFakeNodeHTTP(t)
	relayNode := realNodeInbound(t, f, 30012, nil).NodeID
	for _, port := range []int{-1, 65536} {
		_, _, err := (&InboundService{}).CreatePortForwardRelay(1, PortForwardRelayRequest{
			LandingInboundId: landing.Id, RelayNodeId: relayNode, RelayPort: port, LandingAddress: "y",
		})
		if !errors.Is(err, errRelayPortRange) {
			t.Fatalf("port %d: err = %v, want errRelayPortRange", port, err)
		}
	}
	var tunnels int64
	database.GetDB().Model(&model.Inbound{}).Where("protocol = ?", model.Tunnel).Count(&tunnels)
	if tunnels != 0 {
		t.Fatalf("%d tunnel inbound(s) created on an invalid port", tunnels)
	}
}
