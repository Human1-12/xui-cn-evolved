package service

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/speedlimit"
	"github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// SpeedLimitRules lists the capped clients served by this host's own xray. MTProto
// runs outside xray, so its clients cannot be steered into a marked outbound.
func (s *InboundService) SpeedLimitRules() ([]speedlimit.Rule, error) {
	var rows []struct {
		ID         int
		Email      string
		SpeedLimit int
	}
	err := database.GetDB().Model(&model.ClientRecord{}).
		Distinct("clients.id", "clients.email", "clients.speed_limit").
		Joins("JOIN client_inbounds ON client_inbounds.client_id = clients.id").
		Joins("JOIN inbounds ON inbounds.id = client_inbounds.inbound_id").
		Where("clients.speed_limit > 0 AND inbounds.node_id IS NULL AND inbounds.enable = ? AND inbounds.protocol <> ?", true, model.MTProto).
		Order("clients.id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	rules := make([]speedlimit.Rule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, speedlimit.Rule{ClientID: row.ID, Email: row.Email, RateKBps: row.SpeedLimit})
	}
	return rules, nil
}

// syncSpeedLimits brings the host's shaping in line with the database before a config
// is built, so the config only marks clients the kernel actually polices.
func (s *XrayService) syncSpeedLimits() {
	rules, err := s.inboundService.SpeedLimitRules()
	if err != nil {
		logger.Warning("speed limit: loading rules failed:", err)
		return
	}
	if !speedlimit.Supported() && len(rules) == 0 {
		return
	}
	err = speedlimit.Default.Sync(rules)
	speedLimitErrLog.report(err)
}

// ReconcileSpeedLimits applies rate edits straight to the kernel and reloads xray at once
// when the set of capped clients changed; waiting for the restart tick left caps ~1 min late.
func (s *XrayService) ReconcileSpeedLimits() {
	s.syncSpeedLimits()
	process := currentXrayProcess()
	if process == nil || !process.IsRunning() {
		return
	}
	if !slices.Equal(speedLimitTags(process.GetConfig()), enforcedSpeedLimitTags()) {
		s.SetToNeedRestart()
		s.ApplyPendingRestart()
	}
}

func enforcedSpeedLimitTags() []string {
	var tags []string
	for _, rule := range speedlimit.Default.Enforced() {
		tags = append(tags, rule.OutboundTag())
	}
	slices.Sort(tags)
	return tags
}

func speedLimitTags(cfg *xray.Config) []string {
	var outbounds []struct {
		Tag string `json:"tag"`
	}
	if cfg == nil || json.Unmarshal(cfg.OutboundConfigs, &outbounds) != nil {
		return nil
	}
	var tags []string
	for _, o := range outbounds {
		if strings.HasPrefix(o.Tag, speedlimit.OutboundTagPrefix) {
			tags = append(tags, o.Tag)
		}
	}
	slices.Sort(tags)
	return tags
}

type changeLogger struct {
	mu   sync.Mutex
	last string
}

var speedLimitErrLog changeLogger

// report logs an error once per distinct message, since the reconcile runs every few seconds.
func (l *changeLogger) report(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if msg == l.last {
		return
	}
	l.last = msg
	if err != nil {
		logger.Warning("speed limit:", msg)
	} else {
		logger.Info("speed limit: shaping is in place")
	}
}

// injectSpeedLimits sends each capped client out through its own clone of the direct
// outbound carrying the client's fwmark, so the kernel can police it.
func injectSpeedLimits(cfg *xray.Config, rules []speedlimit.Rule) {
	if len(rules) == 0 {
		return
	}
	var outbounds []map[string]any
	if err := json.Unmarshal(cfg.OutboundConfigs, &outbounds); err != nil {
		logger.Warning("speed limit: outbounds section is unparsable, limits not applied:", err)
		return
	}
	routing := map[string]any{}
	if len(cfg.RouterConfig) > 0 {
		if err := json.Unmarshal(cfg.RouterConfig, &routing); err != nil {
			logger.Warning("speed limit: routing section is unparsable, limits not applied:", err)
			return
		}
	}
	template := directOutboundTemplate(outbounds)
	keepTargets := map[string]bool{apiTag(cfg): true}
	for _, o := range outbounds {
		if protocol, _ := o["protocol"].(string); protocol == "blackhole" || protocol == "dns" {
			if tag, _ := o["tag"].(string); tag != "" {
				keepTargets[tag] = true
			}
		}
	}

	emails := make([]any, 0, len(rules))
	speedRules := make([]any, 0, len(rules))
	for _, rule := range rules {
		outbound := cloneJSONMap(template)
		outbound["tag"] = rule.OutboundTag()
		stream, _ := outbound["streamSettings"].(map[string]any)
		if stream == nil {
			stream = map[string]any{}
		}
		sockopt, _ := stream["sockopt"].(map[string]any)
		if sockopt == nil {
			sockopt = map[string]any{}
		}
		sockopt["mark"] = rule.Mark()
		stream["sockopt"] = sockopt
		outbound["streamSettings"] = stream
		outbounds = append(outbounds, outbound)
		emails = append(emails, rule.Email)
		speedRules = append(speedRules, map[string]any{
			"type": "field", "user": []any{rule.Email}, "outboundTag": rule.OutboundTag(),
		})
	}

	existing, _ := routing["rules"].([]any)
	routing["rules"] = placeSpeedRules(existing, speedRules, emails, keepTargets)

	newOutbounds, err := json.MarshalIndent(outbounds, "", "  ")
	if err != nil {
		logger.Warning("speed limit: failed to rebuild outbounds, limits not applied:", err)
		return
	}
	newRouting, err := json.Marshal(routing)
	if err != nil {
		logger.Warning("speed limit: failed to rebuild routing, limits not applied:", err)
		return
	}
	cfg.OutboundConfigs = json_util.RawMessage(newOutbounds)
	cfg.RouterConfig = json_util.RawMessage(newRouting)
}

// placeSpeedRules puts the capped clients' rules after the leading api/block rules and
// repeats every later block rule for them first, so a cap never lifts a block.
func placeSpeedRules(existing, speedRules, emails []any, keepTargets map[string]bool) []any {
	isKeep := func(rule any) bool {
		m, _ := rule.(map[string]any)
		tag, _ := m["outboundTag"].(string)
		return keepTargets[tag]
	}
	split := 0
	for split < len(existing) && isKeep(existing[split]) {
		split++
	}
	placed := make([]any, 0, len(existing)+len(speedRules))
	placed = append(placed, existing[:split]...)
	for _, rule := range existing[split:] {
		if !isKeep(rule) {
			continue
		}
		if copied := restrictRuleToUsers(rule.(map[string]any), emails); copied != nil {
			placed = append(placed, copied)
		}
	}
	placed = append(placed, speedRules...)
	return append(placed, existing[split:]...)
}

func restrictRuleToUsers(rule map[string]any, emails []any) map[string]any {
	users := emails
	if own, ok := rule["user"].([]any); ok {
		users = nil
		for _, email := range emails {
			if slices.Contains(own, email) {
				users = append(users, email)
			}
		}
		if len(users) == 0 {
			return nil
		}
	}
	copied := cloneJSONMap(rule)
	delete(copied, "ruleTag")
	copied["user"] = users
	return copied
}

// directOutboundTemplate is the outbound a capped client egresses through: the one
// tagged "direct" if it is freedom, else the first freedom outbound, else a bare one.
func directOutboundTemplate(outbounds []map[string]any) map[string]any {
	var firstFreedom map[string]any
	for _, o := range outbounds {
		if protocol, _ := o["protocol"].(string); protocol != "freedom" {
			continue
		}
		if tag, _ := o["tag"].(string); tag == "direct" {
			return o
		}
		if firstFreedom == nil {
			firstFreedom = o
		}
	}
	if firstFreedom != nil {
		return firstFreedom
	}
	return map[string]any{"protocol": "freedom", "settings": map[string]any{}}
}

func cloneJSONMap(src map[string]any) map[string]any {
	raw, _ := json.Marshal(src)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func apiTag(cfg *xray.Config) string {
	var parsed struct {
		Tag string `json:"tag"`
	}
	if len(cfg.API) > 0 && json.Unmarshal(cfg.API, &parsed) == nil && parsed.Tag != "" {
		return parsed.Tag
	}
	return "api"
}
