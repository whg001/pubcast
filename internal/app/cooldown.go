package app

import (
	"encoding/json"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultPublishIntervalSeconds enforces a 5-minute base gap between consecutive
	// API submissions on the same platform/account.
	DefaultPublishIntervalSeconds = 300
	// DefaultIntervalJitterMaxSeconds adds 0~90s random jitter to avoid robotic cadence.
	DefaultIntervalJitterMaxSeconds = 90

	// Auto-schedule defaults: 1 hour base spacing + 5~25 minutes random jitter.
	// Bilibili requires dtime to be at least 2 hours in the future, so we enforce a 2h05m floor.
	DefaultScheduleStepBase       = 1 * time.Hour
	DefaultScheduleJitterMin      = 5 * time.Minute
	DefaultScheduleJitterMax      = 25 * time.Minute
	BilibiliMinScheduleLead       = 2*time.Hour + 5*time.Minute
	DefaultFirstScheduleJitterMax = 20 * time.Minute
)

type publishState struct {
	LastSubmitUnix   int64 `json:"last_submit_unix,omitempty"`
	LastScheduleUnix int64 `json:"last_schedule_unix,omitempty"`
}

var (
	cooldownMu sync.Mutex
	jitterRng  = rand.New(rand.NewSource(time.Now().UnixNano()))
)

func cooldownStatePath() string {
	return filepath.Join(ConfigDir(), "last_publish.json")
}

func cooldownKey(platformName, accountName string) string {
	return platformName + ":" + normalizeAccount(accountName)
}

func loadPublishStateMap() map[string]publishState {
	out := map[string]publishState{}
	raw, err := os.ReadFile(cooldownStatePath())
	if err != nil {
		return out
	}
	// Support both new struct format and legacy map[string]int64 format.
	if err := json.Unmarshal(raw, &out); err == nil && len(out) > 0 {
		return out
	}
	legacy := map[string]int64{}
	if err := json.Unmarshal(raw, &legacy); err == nil {
		for k, ts := range legacy {
			out[k] = publishState{LastSubmitUnix: ts}
		}
	}
	return out
}

func savePublishStateMap(m map[string]publishState) {
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(cooldownStatePath(), raw, 0o600)
}

func resolvePublishInterval(intervalSec int) time.Duration {
	if intervalSec > 0 {
		return time.Duration(intervalSec) * time.Second
	}
	return time.Duration(DefaultPublishIntervalSeconds) * time.Second
}

func remainingPublishCooldown(platformName, accountName string, intervalSec int, now time.Time) time.Duration {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()

	stateMap := loadPublishStateMap()
	st, ok := stateMap[cooldownKey(platformName, accountName)]
	if !ok || st.LastSubmitUnix <= 0 {
		return 0
	}
	minGap := resolvePublishInterval(intervalSec)
	elapsed := now.Sub(time.Unix(st.LastSubmitUnix, 0))
	if elapsed >= minGap {
		return 0
	}
	return minGap - elapsed
}

func waitPublishCooldown(platformName, accountName string, intervalSec int) {
	rem := remainingPublishCooldown(platformName, accountName, intervalSec, time.Now())
	if rem <= 0 {
		return
	}
	// Add random jitter when using default interval to avoid exact robotic spacing.
	jitter := time.Duration(0)
	if intervalSec <= 0 && DefaultIntervalJitterMaxSeconds > 0 {
		cooldownMu.Lock()
		jitter = time.Duration(jitterRng.Intn(DefaultIntervalJitterMaxSeconds+1)) * time.Second
		cooldownMu.Unlock()
	}
	totalWait := rem + jitter
	minGap := resolvePublishInterval(intervalSec)
	log.Printf("[%s] 距离上次发布不足 %ds，自动等待 %ds（含随机抖动 %ds）后再发布...",
		platformName, int(minGap.Seconds()), int(totalWait.Seconds()+0.5), int(jitter.Seconds()))
	time.Sleep(totalWait)
}

func recordPublishTime(platformName, accountName string, at time.Time) {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()

	stateMap := loadPublishStateMap()
	k := cooldownKey(platformName, accountName)
	st := stateMap[k]
	st.LastSubmitUnix = at.Unix()
	stateMap[k] = st
	savePublishStateMap(stateMap)
}

func recordScheduleTime(platformName, accountName string, sched time.Time) {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()

	stateMap := loadPublishStateMap()
	k := cooldownKey(platformName, accountName)
	st := stateMap[k]
	if sched.Unix() > st.LastScheduleUnix {
		st.LastScheduleUnix = sched.Unix()
	}
	stateMap[k] = st
	savePublishStateMap(stateMap)
}

// nextAutoScheduleTime picks the next staggered schedule timestamp:
// at least 2h05m in the future (Bilibili minimum) and at least 1h + random(5~25m)
// after the previously scheduled video for this platform/account.
func nextAutoScheduleTime(platformName, accountName string, now time.Time) time.Time {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()

	stateMap := loadPublishStateMap()
	st := stateMap[cooldownKey(platformName, accountName)]

	minFloor := now.Add(BilibiliMinScheduleLead)
	jitterRange := int((DefaultScheduleJitterMax - DefaultScheduleJitterMin) / time.Minute)
	extraMin := DefaultScheduleJitterMin + time.Duration(jitterRng.Intn(jitterRange+1))*time.Minute
	step := DefaultScheduleStepBase + extraMin

	var candidate time.Time
	if st.LastScheduleUnix > 0 {
		candidate = time.Unix(st.LastScheduleUnix, 0).Add(step)
	}
	if candidate.Before(minFloor) {
		firstJitter := time.Duration(jitterRng.Intn(int(DefaultFirstScheduleJitterMax/time.Minute)+1)) * time.Minute
		candidate = minFloor.Add(firstJitter)
	}
	// Truncate to whole minute for clean display.
	return candidate.Truncate(time.Minute)
}

func isRateLimitError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, kw := range []string{"过于频繁", "验证码", "风控", "code=21070", "code=21540", "code=21015"} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}
