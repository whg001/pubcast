package app

import (
	"errors"
	"testing"
	"time"
)

func TestPublishCooldown(t *testing.T) {
	t.Setenv("PUBCAST_CONFIG_DIR", t.TempDir())

	now := time.Unix(1700000000, 0)
	if rem := remainingPublishCooldown("bilibili", "default", 0, now); rem != 0 {
		t.Fatalf("expected 0 cooldown before first publish, got %v", rem)
	}

	recordPublishTime("bilibili", "default", now)

	rem := remainingPublishCooldown("bilibili", "default", 0, now.Add(120*time.Second))
	if rem != 180*time.Second {
		t.Fatalf("expected 180s remaining, got %v", rem)
	}

	if other := remainingPublishCooldown("douyin", "default", 0, now.Add(10*time.Second)); other != 0 {
		t.Fatalf("expected 0 cooldown for other platform, got %v", other)
	}

	if after := remainingPublishCooldown("bilibili", "default", 0, now.Add(300*time.Second)); after != 0 {
		t.Fatalf("expected 0 cooldown after 300s, got %v", after)
	}
}

func TestAutoScheduleSpacing(t *testing.T) {
	t.Setenv("PUBCAST_CONFIG_DIR", t.TempDir())

	now := time.Unix(1700000000, 0).Truncate(time.Minute)
	first := nextAutoScheduleTime("bilibili", "default", now)
	if first.Sub(now) < BilibiliMinScheduleLead-time.Minute {
		t.Fatalf("first schedule %v too close to now %v", first, now)
	}
	recordScheduleTime("bilibili", "default", first)

	second := nextAutoScheduleTime("bilibili", "default", now.Add(6*time.Minute))
	gap := second.Sub(first)
	if gap < DefaultScheduleStepBase+DefaultScheduleJitterMin || gap > DefaultScheduleStepBase+DefaultScheduleJitterMax {
		t.Fatalf("expected second schedule gap in [65m, 85m], got %v", gap)
	}
}

func TestIsRateLimitError(t *testing.T) {
	if !isRateLimitError(errors.New("投稿失败(code=21070): 投稿过于频繁")) {
		t.Fatal("expected rate limit error to be detected")
	}
	if isRateLimitError(errors.New("视频文件不存在")) {
		t.Fatal("expected normal error not to be flagged as rate limit")
	}
}
