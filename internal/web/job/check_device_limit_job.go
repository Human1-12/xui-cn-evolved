package job

import (
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// deviceLimitGrace absorbs a phone switching between Wi-Fi and mobile data, which
// briefly shows two IPs for one device.
const (
	deviceLimitGrace = 3 * time.Minute
	deviceLimitBlock = 2 * time.Minute
)

// CheckDeviceLimitJob cuts off a whole client whose online IPs stay above its device
// limit for deviceLimitGrace; unlike the IP limit it blocks the credential, so no fail2ban.
type CheckDeviceLimitJob struct {
	mu          sync.Mutex
	overSince   map[string]time.Time
	inbounds    *service.InboundService
	onlineUsers func() ([]xray.OnlineUser, bool, error)
	now         func() time.Time
}

func NewCheckDeviceLimitJob() *CheckDeviceLimitJob {
	xrayService := &service.XrayService{}
	return &CheckDeviceLimitJob{
		overSince:   make(map[string]time.Time),
		inbounds:    &service.InboundService{},
		onlineUsers: xrayService.GetOnlineUsers,
		now:         time.Now,
	}
}

func (j *CheckDeviceLimitJob) Run() {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := j.now()

	if released, err := j.inbounds.UnblockExpiredDeviceClients(now); err != nil {
		logger.Warning("[DeviceLimit] restoring blocked clients failed:", err)
	} else if len(released) > 0 {
		logger.Info("[DeviceLimit] block expired, restored:", released)
	}

	users, ok, err := j.onlineUsers()
	if err != nil || !ok {
		return
	}
	ipCount := make(map[string]int, len(users))
	emails := make([]string, 0, len(users))
	for _, user := range users {
		if len(user.IPs) == 0 {
			continue
		}
		ipCount[user.Email] = len(user.IPs)
		emails = append(emails, user.Email)
	}
	limits, err := j.inbounds.DeviceLimitsFor(emails)
	if err != nil {
		logger.Warning("[DeviceLimit] loading device limits failed:", err)
		return
	}

	for email := range j.overSince {
		if ipCount[email] <= limits[email] || limits[email] == 0 {
			delete(j.overSince, email)
		}
	}
	for email, limit := range limits {
		online := ipCount[email]
		if online <= limit {
			continue
		}
		since, watching := j.overSince[email]
		if !watching {
			j.overSince[email] = now
			logger.Infof("[DeviceLimit] %s has %d online IPs (limit %d); blocking if it lasts %s", email, online, limit, deviceLimitGrace)
			continue
		}
		if now.Sub(since) < deviceLimitGrace {
			continue
		}
		delete(j.overSince, email)
		blocked, err := j.inbounds.BlockClientForDevices(email, now.Add(deviceLimitBlock))
		if err != nil {
			logger.Warning("[DeviceLimit] blocking", email, "failed:", err)
			continue
		}
		if blocked {
			logger.Infof("[DeviceLimit] %s stayed at %d online IPs (limit %d); cut off for %s", email, online, limit, deviceLimitBlock)
		}
	}
}
