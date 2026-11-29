package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/random"
)

// OneClickRealityRequest: every field is optional. Protocol is one of reality (default),
// ss2022, vmess, vlessTcp; all presets are certificate-free so they run on a bare VPS IP.
type OneClickRealityRequest struct {
	Count        int      `json:"count"`
	PortStart    int      `json:"portStart"`
	RemarkPrefix string   `json:"remarkPrefix"`
	Protocol     string   `json:"protocol"`
	Dest         string   `json:"dest"`
	ServerNames  []string `json:"serverNames"`
}

// OneClickCreatedInbound summarizes one successfully created inbound.
type OneClickCreatedInbound struct {
	Id       int    `json:"id"`
	Port     int    `json:"port"`
	Remark   string `json:"remark"`
	Email    string `json:"email"`
	Protocol string `json:"protocol"`
}

// OneClickResult is the outcome of a batch generation run.
type OneClickResult struct {
	Requested int                      `json:"requested"`
	Created   int                      `json:"created"`
	Failed    int                      `json:"failed"`
	Inbounds  []OneClickCreatedInbound `json:"inbounds"`
	Errors    []string                 `json:"errors,omitempty"`
	// Firewall summarizes the best-effort host-firewall port opening; empty when nothing was created.
	Firewall string `json:"firewall,omitempty"`
}

// oneClickRandHex returns nBytes of cryptographically-random data as a lowercase
// hex string (2*nBytes characters).
func oneClickRandHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		// A de-hyphenated uuid is only 32 chars; concatenate so nBytes > 16 cannot panic.
		var sb strings.Builder
		for sb.Len() < nBytes*2 {
			sb.WriteString(strings.ReplaceAll(uuid.New().String(), "-", ""))
		}
		return sb.String()[:nBytes*2]
	}
	return hex.EncodeToString(b)
}

// oneClickSniffing returns the default (disabled) sniffing block shared by the presets.
func oneClickSniffing() map[string]any {
	return map[string]any{
		"enabled":      false,
		"destOverride": []string{"http", "tls", "quic", "fakedns"},
		"metadataOnly": false,
		"routeOnly":    false,
	}
}

// realityInboundParts builds the settings / streamSettings / sniffing maps for a
// VLESS + TCP + REALITY + Vision node, given a freshly generated X25519 keypair.
func realityInboundParts(req OneClickRealityRequest, email, subId, priv, pub string) (map[string]any, map[string]any, map[string]any) {
	settings := map[string]any{
		"clients": []map[string]any{{
			"id":         uuid.New().String(),
			"flow":       "xtls-rprx-vision",
			"email":      email,
			"enable":     true,
			"subId":      subId,
			"reset":      0,
			"limitIp":    0,
			"totalGB":    0,
			"expiryTime": 0,
		}},
		"decryption": "none",
		"fallbacks":  []any{},
	}
	stream := map[string]any{
		"network":  "tcp",
		"security": "reality",
		"realitySettings": map[string]any{
			"show":        false,
			"dest":        req.Dest,
			"serverNames": req.ServerNames,
			"privateKey":  priv,
			"shortIds":    []string{oneClickRandHex(4)},
			"settings": map[string]any{
				"publicKey":   pub,
				"fingerprint": "chrome",
				"spiderX":     "/",
			},
		},
		"tcpSettings": map[string]any{"header": map[string]any{"type": "none"}},
	}
	return settings, stream, oneClickSniffing()
}

// ss2022InboundParts: 2022-blake3-aes-256-gcm needs 32-byte base64 PSKs for server and
// client, which is what AddInbound's normalizeShadowsocksClientKeys validates.
func ss2022InboundParts(email, subId string) (map[string]any, map[string]any, map[string]any) {
	const ssKeyBytes = 32 // 2022-blake3-aes-256-gcm
	settings := map[string]any{
		"method":   "2022-blake3-aes-256-gcm",
		"password": random.Base64Bytes(ssKeyBytes),
		"network":  "tcp,udp",
		"clients": []map[string]any{{
			"method":     "",
			"password":   random.Base64Bytes(ssKeyBytes),
			"email":      email,
			"enable":     true,
			"subId":      subId,
			"reset":      0,
			"limitIp":    0,
			"totalGB":    0,
			"expiryTime": 0,
			"comment":    "",
		}},
		"ivCheck": false,
	}
	stream := map[string]any{
		"network":     "tcp",
		"security":    "none",
		"tcpSettings": map[string]any{"header": map[string]any{"type": "none"}},
	}
	return settings, stream, oneClickSniffing()
}

// vmessTcpInboundParts omits alterId on purpose: the panel speaks VMessAEAD only, and
// security:"auto" is stripped before xray sees it, as for a hand-made VMess inbound.
func vmessTcpInboundParts(email, subId string) (map[string]any, map[string]any, map[string]any) {
	settings := map[string]any{
		"clients": []map[string]any{{
			"id":         uuid.New().String(),
			"security":   "auto",
			"email":      email,
			"enable":     true,
			"subId":      subId,
			"reset":      0,
			"limitIp":    0,
			"totalGB":    0,
			"expiryTime": 0,
			"tgId":       0,
			"comment":    "",
		}},
	}
	stream := map[string]any{
		"network":     "tcp",
		"security":    "none",
		"tcpSettings": map[string]any{"header": map[string]any{"type": "none"}},
	}
	return settings, stream, oneClickSniffing()
}

// vlessTcpInboundParts keeps flow empty: xray refuses to start a vision flow under
// security "none", since xtls-rprx-vision needs a TLS or REALITY transport.
func vlessTcpInboundParts(email, subId string) (map[string]any, map[string]any, map[string]any) {
	settings := map[string]any{
		"clients": []map[string]any{{
			"id":         uuid.New().String(),
			"flow":       "",
			"email":      email,
			"enable":     true,
			"subId":      subId,
			"reset":      0,
			"limitIp":    0,
			"totalGB":    0,
			"expiryTime": 0,
		}},
		"decryption": "none",
		"fallbacks":  []any{},
	}
	stream := map[string]any{
		"network":     "tcp",
		"security":    "none",
		"tcpSettings": map[string]any{"header": map[string]any{"type": "none"}},
	}
	return settings, stream, oneClickSniffing()
}

// BatchCreateRealityVision creates req.Count inbounds through the normal AddInbound path;
// despite the historical name, req.Protocol picks the preset (reality by default).
func (s *InboundService) BatchCreateRealityVision(userId int, req OneClickRealityRequest) (*OneClickResult, bool, error) {
	if req.Count <= 0 {
		req.Count = 10
	}
	if req.Count > 100 {
		req.Count = 100
	}
	if req.PortStart <= 0 || req.PortStart > 65535 {
		req.PortStart = 20000
	}
	req.Protocol = strings.ToLower(strings.TrimSpace(req.Protocol))
	// Keys are lowercase because req.Protocol was lowercased above ("vlessTcp" arrives as
	// "vlesstcp"); anything not listed falls back to reality.
	oneClickDefaultPrefix := map[string]string{
		"reality":  "reality",
		"ss2022":   "ss",
		"vmess":    "vmess",
		"vlesstcp": "vless",
	}
	if _, ok := oneClickDefaultPrefix[req.Protocol]; !ok {
		req.Protocol = "reality"
	}
	if strings.TrimSpace(req.RemarkPrefix) == "" {
		req.RemarkPrefix = oneClickDefaultPrefix[req.Protocol]
	}
	req.Dest = strings.TrimSpace(req.Dest)
	if req.Dest == "" {
		req.Dest = "www.microsoft.com:443"
	}
	// REALITY dest must be host:port; default to :443 when the caller omits the port.
	if !strings.Contains(req.Dest, ":") {
		req.Dest = req.Dest + ":443"
	}
	if len(req.ServerNames) == 0 {
		host := req.Dest
		if i := strings.LastIndex(host, ":"); i > 0 {
			host = host[:i]
		}
		req.ServerNames = []string{host}
	}

	server := &ServerService{}
	result := &OneClickResult{Requested: req.Count}
	anyRestart := false

	// Failing here beats an empty usedPorts set, which would turn one DB error into a
	// pile of misleading port conflicts from every AddInbound.
	usedPorts := make(map[int]bool)
	var existingPorts []int
	if err := database.GetDB().Model(model.Inbound{}).Pluck("port", &existingPorts).Error; err != nil {
		return nil, false, fmt.Errorf("cannot read ports of existing inbounds: %w", err)
	}
	for _, p := range existingPorts {
		usedPorts[p] = true
	}
	usedPorts[reservedAPIPort()] = true

	nextPort := req.PortStart
	allocPort := func() (int, bool) {
		for nextPort <= 65535 {
			p := nextPort
			nextPort++
			if !usedPorts[p] {
				usedPorts[p] = true
				return p, true
			}
		}
		return 0, false
	}

	for i := 0; i < req.Count; i++ {
		email := fmt.Sprintf("%s-%d-%s", req.RemarkPrefix, i+1, oneClickRandHex(3))
		subId := oneClickRandHex(8)

		var proto model.Protocol
		var settings, stream, sniffing map[string]any

		switch req.Protocol {
		case "ss2022":
			proto = model.Shadowsocks
			settings, stream, sniffing = ss2022InboundParts(email, subId)
		case "vmess":
			proto = model.VMESS
			settings, stream, sniffing = vmessTcpInboundParts(email, subId)
		case "vlesstcp":
			proto = model.VLESS
			settings, stream, sniffing = vlessTcpInboundParts(email, subId)
		default: // reality
			proto = model.VLESS
			kpAny, err := server.GetNewX25519Cert()
			if err != nil {
				// Keygen shells out to xray: a first-node failure (binary missing) would repeat
				// for every node, so fail the batch with one actionable message.
				if i == 0 {
					return nil, false, fmt.Errorf("reality keygen failed (is the xray binary present?): %w", err)
				}
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("node %d: reality keygen failed: %v", i+1, err))
				continue
			}
			kp, _ := kpAny.(map[string]any)
			priv, _ := kp["privateKey"].(string)
			pub, _ := kp["publicKey"].(string)
			if priv == "" || pub == "" {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("node %d: empty reality key", i+1))
				continue
			}
			settings, stream, sniffing = realityInboundParts(req, email, subId, priv, pub)
		}

		sBytes, _ := json.Marshal(settings)
		stBytes, _ := json.Marshal(stream)
		snBytes, _ := json.Marshal(sniffing)

		inbound := &model.Inbound{
			UserId:         userId,
			Enable:         true,
			Protocol:       proto,
			Remark:         fmt.Sprintf("%s-%02d", req.RemarkPrefix, i+1),
			Listen:         "",
			Total:          0,
			ExpiryTime:     0,
			TrafficReset:   "never",
			Settings:       string(sBytes),
			StreamSettings: string(stBytes),
			Sniffing:       string(snBytes),
		}

		port, ok := allocPort()
		if !ok {
			// No free ports left in range; remaining nodes can't be placed either.
			remaining := req.Count - i
			result.Failed += remaining
			result.Errors = append(result.Errors, fmt.Sprintf(
				"ran out of free ports at/above %d; %d node(s) not created", req.PortStart, remaining))
			break
		}
		inbound.Port = port

		created, restart, addErr := s.AddInbound(inbound)
		if addErr != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s (port %d): %s", email, port, addErr.Error()))
			continue
		}

		anyRestart = anyRestart || restart
		result.Created++
		result.Inbounds = append(result.Inbounds, OneClickCreatedInbound{
			Id:       created.Id,
			Port:     created.Port,
			Remark:   created.Remark,
			Email:    email,
			Protocol: string(proto),
		})
	}

	// Never fatal: a firewall failure is reported in result.Firewall. ss2022 also
	// serves UDP, so it gets both protocols opened.
	if result.Created > 0 {
		openedPorts := make([]int, 0, len(result.Inbounds))
		for _, ib := range result.Inbounds {
			openedPorts = append(openedPorts, ib.Port)
		}
		result.Firewall = openFirewallPorts(openedPorts, req.Protocol == "ss2022")
	}

	return result, anyRestart, nil
}
