package scheduler

import (
	"testing"
	"time"

	"pricetape/internal/domain"
)

func TestNextTier(t *testing.T) {
	now := time.Now()
	stale := now.Add(-73 * time.Hour)
	fresh := now.Add(-10 * time.Hour)

	if got := NextTier(domain.TierHot, true, false, &stale, now); got != domain.TierHot {
		t.Errorf("in-stock hot shop should stay hot, got %q", got)
	}
	if got := NextTier(domain.TierHot, false, true, &stale, now); got != domain.TierHot {
		t.Errorf("hot shop that just sold out (anyChanged=true) must not immediately demote, got %q", got)
	}
	if got := NextTier(domain.TierHot, false, false, &stale, now); got != domain.TierCold {
		t.Errorf("73h inactive out-of-stock shop should demote to cold, got %q", got)
	}
	if got := NextTier(domain.TierWarm, false, false, &fresh, now); got != domain.TierWarm {
		t.Errorf("recent out-of-stock shop should stay warm, got %q", got)
	}
	if got := NextTier(domain.TierCold, true, true, &stale, now); got != domain.TierWarm {
		t.Errorf("restocked cold shop should promote to warm, got %q", got)
	}
}

func TestNextFailureCollectAt(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	d1 := NextFailureCollectAt(now, 1, false).Sub(now)
	d2 := NextFailureCollectAt(now, 2, false).Sub(now)
	waf1 := NextFailureCollectAt(now, 1, true).Sub(now)
	capD := NextFailureCollectAt(now, 20, true).Sub(now)

	if d1 != 5*time.Minute || d2 != 10*time.Minute {
		t.Errorf("unexpected normal backoff: d1=%v d2=%v", d1, d2)
	}
	if waf1 != 30*time.Minute {
		t.Errorf("expected WAF base backoff 30m, got %v", waf1)
	}
	if capD != maxBackoff {
		t.Errorf("expected backoff cap %v, got %v", maxBackoff, capD)
	}
}
