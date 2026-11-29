package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/web/entity"
)

// PortForwardRelayRequest turns an existing inbound (the landing) into a relayed line:
// a tunnel inbound on the relay machine forwards its port to the landing's port.
type PortForwardRelayRequest struct {
	LandingInboundId int `json:"landingInboundId" validate:"required" example:"3"`
	// RelayNodeId picks the relay machine; omitted means this panel's own host.
	RelayNodeId *int `json:"relayNodeId,omitempty" example:"2"`
	// RelayPort 0 picks the first free port from 30001 on the relay machine.
	RelayPort int `json:"relayPort" validate:"gte=0,lte=65535" example:"30001"`
	// The addresses default to the node's address; the panel's own host has to be named.
	RelayAddress   string `json:"relayAddress" example:"relay.example.com"`
	LandingAddress string `json:"landingAddress" example:"landing.example.com"`
	RelayRemark    string `json:"relayRemark" example:"via relay"`
	DirectRemark   string `json:"directRemark" example:"direct"`
	// DropDirect leaves only the relayed line in links when the landing had no hosts yet.
	DropDirect bool `json:"dropDirect"`
}

// PortForwardRelayResult describes what the wizard created.
type PortForwardRelayResult struct {
	RelayInboundId int    `json:"relayInboundId" example:"12"`
	RelayPort      int    `json:"relayPort" example:"30001"`
	RelayAddress   string `json:"relayAddress" example:"relay.example.com"`
	LandingAddress string `json:"landingAddress" example:"landing.example.com"`
	LandingPort    int    `json:"landingPort" example:"443"`
	HostGroupId    string `json:"hostGroupId" example:"k3j9x0a1b2c3d4e5"`
	// Firewall is the local auto-firewall summary; empty when the relay is a node.
	Firewall string `json:"firewall,omitempty" example:"opened 2 port rule(s) via ufw"`
	// FirewallOnNode means the relay is a node whose firewall the panel cannot open.
	FirewallOnNode bool `json:"firewallOnNode" example:"false"`
}

const relayPortStart = 30001

var (
	errRelaySameMachine = errors.New("relay and landing are the same machine")
	errRelayPortRange   = errors.New("relay port must be 1-65535, or 0 to pick one")
)

func portForwardableProtocol(p model.Protocol) bool {
	switch p {
	case model.VLESS, model.VMESS, model.Trojan, model.Shadowsocks, model.Hysteria, model.TUIC:
		return true
	}
	return false
}

// CreatePortForwardRelay builds the relay inbound and the "via relay" host. The relay
// only moves bytes, so encryption stays end to end and clients keep their landing identity.
func (s *InboundService) CreatePortForwardRelay(userId int, req PortForwardRelayRequest) (*PortForwardRelayResult, bool, error) {
	landing, err := s.GetInbound(req.LandingInboundId)
	if err != nil {
		return nil, false, fmt.Errorf("landing inbound %d: %w", req.LandingInboundId, err)
	}
	if !portForwardableProtocol(landing.Protocol) {
		return nil, false, fmt.Errorf("landing protocol %s cannot be relayed by port forwarding", landing.Protocol)
	}
	if req.RelayPort < 0 || req.RelayPort > 65535 {
		return nil, false, errRelayPortRange
	}
	if sameNode(landing.NodeID, req.RelayNodeId) {
		return nil, false, errRelaySameMachine
	}
	landingAddr, err := relayEndpointAddress(landing.NodeID, req.LandingAddress)
	if err != nil {
		return nil, false, fmt.Errorf("landing address: %w", err)
	}
	relayAddr, err := relayEndpointAddress(req.RelayNodeId, req.RelayAddress)
	if err != nil {
		return nil, false, fmt.Errorf("relay address: %w", err)
	}
	port := req.RelayPort
	if port == 0 {
		if port, err = freePortOnMachine(req.RelayNodeId, relayPortStart); err != nil {
			return nil, false, err
		}
	}

	settings, _ := json.Marshal(map[string]any{
		"rewriteAddress": landingAddr,
		"rewritePort":    landing.Port,
		"allowedNetwork": "tcp,udp",
		"followRedirect": false,
	})
	relay := &model.Inbound{
		UserId:       userId,
		NodeID:       req.RelayNodeId,
		Enable:       true,
		Protocol:     model.Tunnel,
		Port:         port,
		Remark:       "relay-" + landing.Remark,
		TrafficReset: "never",
		Settings:     string(settings),
	}
	created, needRestart, err := s.AddInbound(relay)
	if err != nil {
		return nil, false, fmt.Errorf("create relay inbound on port %d: %w", port, err)
	}

	groupId, err := addRelayHosts(landing, relayAddr, port, req)
	if err != nil {
		if _, delErr := s.DelInbound(created.Id); delErr != nil {
			logger.Warning("relay: rolling back relay inbound", created.Id, "failed:", delErr)
		}
		return nil, needRestart, fmt.Errorf("add relay host: %w", err)
	}

	result := &PortForwardRelayResult{
		RelayInboundId: created.Id,
		RelayPort:      port,
		RelayAddress:   relayAddr,
		LandingAddress: landingAddr,
		LandingPort:    landing.Port,
		HostGroupId:    groupId,
		FirewallOnNode: req.RelayNodeId != nil,
	}
	if req.RelayNodeId == nil {
		result.Firewall = openFirewallPorts([]int{port}, true)
	}
	return result, needRestart, nil
}

// addRelayHosts keeps the landing's direct line when it had no hosts: the first host
// replaces the inbound's own address in every link, so a blank "direct" host goes first.
func addRelayHosts(landing *model.Inbound, relayAddr string, relayPort int, req PortForwardRelayRequest) (string, error) {
	hosts := &HostService{}
	var existing int64
	if err := database.GetDB().Model(&model.Host{}).Where("inbound_id = ?", landing.Id).Count(&existing).Error; err != nil {
		return "", err
	}
	if existing == 0 && !req.DropDirect {
		direct := strings.TrimSpace(req.DirectRemark)
		if direct == "" {
			direct = "direct"
		}
		if _, err := hosts.AddHostGroup(&entity.HostGroup{InboundIds: []int{landing.Id}, Remark: direct, Security: "same"}); err != nil {
			return "", err
		}
	}
	remark := strings.TrimSpace(req.RelayRemark)
	if remark == "" {
		remark = "relay"
	}
	rows, err := hosts.AddHostGroup(&entity.HostGroup{
		InboundIds: []int{landing.Id},
		Hosts:      []string{formatHostAddr(relayAddr, relayPort)},
		Remark:     remark,
		SortOrder:  1,
		Security:   "same",
	})
	if err != nil {
		return "", err
	}
	return rows[0].GroupId, nil
}

func relayEndpointAddress(nodeId *int, given string) (string, error) {
	if addr := strings.TrimSpace(given); addr != "" {
		return addr, nil
	}
	if nodeId == nil {
		return "", errors.New("required for this panel's own host")
	}
	var node model.Node
	if err := database.GetDB().Select("address").First(&node, *nodeId).Error; err != nil {
		return "", fmt.Errorf("node %d: %w", *nodeId, err)
	}
	return node.Address, nil
}

// freePortOnMachine scans the ports inbounds already take on that machine; the API
// port only exists on the local xray.
func freePortOnMachine(nodeId *int, start int) (int, error) {
	q := database.GetDB().Model(&model.Inbound{})
	if nodeId == nil {
		q = q.Where("node_id IS NULL")
	} else {
		q = q.Where("node_id = ?", *nodeId)
	}
	var taken []int
	if err := q.Pluck("port", &taken).Error; err != nil {
		return 0, fmt.Errorf("cannot read ports in use: %w", err)
	}
	used := make(map[int]bool, len(taken)+1)
	for _, p := range taken {
		used[p] = true
	}
	if nodeId == nil {
		used[reservedAPIPort()] = true
	}
	for p := start; p <= 65535; p++ {
		if !used[p] {
			return p, nil
		}
	}
	return 0, fmt.Errorf("no free port at or above %d", start)
}
