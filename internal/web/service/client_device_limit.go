package service

import (
	"encoding/json"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"

	"gorm.io/gorm"
)

type deviceLimitTarget struct {
	inbound model.Inbound
	client  model.Client
}

// DeviceLimitsFor maps each email that carries a device limit to that limit.
func (s *InboundService) DeviceLimitsFor(emails []string) (map[string]int, error) {
	limits := make(map[string]int)
	if len(emails) == 0 {
		return limits, nil
	}
	var rows []model.ClientRecord
	for _, batch := range chunkStrings(emails, sqlInChunk) {
		if err := database.GetDB().Model(&model.ClientRecord{}).
			Select("email, device_limit").
			Where("email IN ? AND device_limit > 0", batch).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			limits[row.Email] = row.DeviceLimit
		}
	}
	return limits, nil
}

// DeviceBlockedEmails returns the clients the device-limit job currently keeps cut off.
func (s *InboundService) DeviceBlockedEmails(tx *gorm.DB, now time.Time) (map[string]struct{}, error) {
	if tx == nil {
		tx = database.GetDB()
	}
	var emails []string
	if err := tx.Model(&model.ClientRecord{}).
		Where("device_blocked_until > ?", now.UnixMilli()).
		Pluck("email", &emails).Error; err != nil {
		return nil, err
	}
	blocked := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		blocked[email] = struct{}{}
	}
	return blocked, nil
}

// BlockClientForDevices cuts a client off on every local xray inbound until the given
// time. It returns false when the client is already blocked or no longer exists.
func (s *InboundService) BlockClientForDevices(email string, until time.Time) (bool, error) {
	batch := newTrafficMutationBatch()
	blocked := false
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.ClientRecord{}).
			Where("email = ? AND device_blocked_until < ?", email, time.Now().UnixMilli()).
			Update("device_blocked_until", until.UnixMilli())
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		blocked = true
		targets, err := s.localDeviceLimitTargets(tx, email)
		if err != nil {
			return err
		}
		for _, target := range targets {
			batch.localPlans = append(batch.localPlans, trafficLocalApplyPlan{
				action: trafficRemoveUser, inbound: target.inbound, email: email,
			})
		}
		return nil
	})
	if err != nil || !blocked {
		return false, err
	}
	if s.applyTrafficMutationBatch(batch) {
		logger.Warning("device limit: live removal of", email, "failed; restarting xray, whose config build skips it")
		(&XrayService{}).SetToNeedRestart()
	}
	return true, nil
}

// UnblockExpiredDeviceClients restores every client whose device-limit block has run
// out, unless it was disabled or depleted in the meantime.
func (s *InboundService) UnblockExpiredDeviceClients(now time.Time) ([]string, error) {
	batch := newTrafficMutationBatch()
	var released []string
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		var emails []string
		if err := tx.Model(&model.ClientRecord{}).
			Where("device_blocked_until > 0 AND device_blocked_until <= ?", now.UnixMilli()).
			Pluck("email", &emails).Error; err != nil {
			return err
		}
		if len(emails) == 0 {
			return nil
		}
		if err := tx.Model(&model.ClientRecord{}).
			Where("email IN ?", emails).
			Update("device_blocked_until", 0).Error; err != nil {
			return err
		}
		released = emails
		for _, email := range emails {
			var traffic xray.ClientTraffic
			trafficErr := tx.Model(&xray.ClientTraffic{}).Where("email = ?", email).First(&traffic).Error
			if trafficErr == nil && !traffic.Enable {
				continue
			}
			targets, err := s.localDeviceLimitTargets(tx, email)
			if err != nil {
				return err
			}
			for _, target := range targets {
				if !target.client.Enable {
					continue
				}
				batch.localPlans = append(batch.localPlans, trafficLocalApplyPlan{
					action: trafficAddUser, inbound: target.inbound, client: xrayUserMap(&target.inbound, target.client),
				})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.applyTrafficMutationBatch(batch) {
		(&XrayService{}).SetToNeedRestart()
	}
	return released, nil
}

// localDeviceLimitTargets lists the enabled local xray inbounds a client is attached to;
// the sidecar protocols have no online-IP stats, so the limit cannot apply there.
func (s *InboundService) localDeviceLimitTargets(tx *gorm.DB, email string) ([]deviceLimitTarget, error) {
	var inbounds []model.Inbound
	if err := tx.Model(&model.Inbound{}).
		Joins("JOIN client_inbounds ON client_inbounds.inbound_id = inbounds.id").
		Joins("JOIN clients ON clients.id = client_inbounds.client_id").
		Where("clients.email = ? AND inbounds.node_id IS NULL AND inbounds.enable = ?", email, true).
		Find(&inbounds).Error; err != nil {
		return nil, err
	}
	targets := make([]deviceLimitTarget, 0, len(inbounds))
	for i := range inbounds {
		switch inbounds[i].Protocol {
		case model.MTProto, model.AmneziaWG, model.TUIC:
			continue
		}
		clients, err := s.clientService.ListForInbound(tx, inbounds[i].Id)
		if err != nil {
			return nil, err
		}
		for _, client := range clients {
			if client.Email == email {
				targets = append(targets, deviceLimitTarget{inbound: inbounds[i], client: client})
				break
			}
		}
	}
	return targets, nil
}

func xrayUserMap(inbound *model.Inbound, client model.Client) map[string]any {
	cipher := ""
	if inbound.Protocol == model.Shadowsocks {
		var settings map[string]any
		if json.Unmarshal([]byte(inbound.Settings), &settings) == nil {
			cipher, _ = settings["method"].(string)
		}
	}
	return map[string]any{
		"email":        client.Email,
		"id":           client.ID,
		"auth":         client.Auth,
		"security":     client.Security,
		"flow":         client.Flow,
		"password":     client.Password,
		"cipher":       cipher,
		"publicKey":    client.PublicKey,
		"allowedIPs":   client.AllowedIPs,
		"preSharedKey": client.PreSharedKey,
		"keepAlive":    keepAliveStr(client.KeepAliveSeconds()),
		"reverse":      client.Reverse,
	}
}
