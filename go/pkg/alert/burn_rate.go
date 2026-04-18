package alert

import (
	"context"
	"fmt"
	"time"

	"github.com/msabatino/sre-slo-toolkit/pkg/datasource"
)

// BurnRateAlert implements the Google SRE multi-window burn-rate alerting strategy.
// Two windows are required: the short window detects fast burns early while the
// long window suppresses false positives from momentary spikes.
type BurnRateAlert struct {
	SLOName     string
	SLOTarget   float64
	SLOWindow   time.Duration
	ShortWindow time.Duration
	LongWindow  time.Duration
	Threshold   float64 // burn-rate multiplier
	Severity    string  // "page" | "ticket"
}

// BurnRateResult holds the evaluation outcome of a burn-rate alert rule.
type BurnRateResult struct {
	Alert       *BurnRateAlert
	ShortRate   float64
	LongRate    float64
	Firing      bool
	EvaluatedAt time.Time
}

// Evaluate queries current error rates for both windows and decides if the alert fires.
func (b *BurnRateAlert) Evaluate(ctx context.Context, ds datasource.Datasource, errorQuery string) (*BurnRateResult, error) {
	now := time.Now()

	shortStart := now.Add(-b.ShortWindow)
	longStart := now.Add(-b.LongWindow)

	shortErrors, err := ds.QueryRange(ctx, errorQuery, shortStart, now)
	if err != nil {
		return nil, fmt.Errorf("short window query: %w", err)
	}

	longErrors, err := ds.QueryRange(ctx, errorQuery, longStart, now)
	if err != nil {
		return nil, fmt.Errorf("long window query: %w", err)
	}

	allowedErrorRate := 1.0 - b.SLOTarget

	// Normalise absolute error counts into rates relative to SLO window.
	shortRate := shortErrors / (b.ShortWindow.Minutes() * allowedErrorRate)
	longRate := longErrors / (b.LongWindow.Minutes() * allowedErrorRate)

	// Both windows must exceed the threshold (AND condition) to fire.
	firing := shortRate > b.Threshold && longRate > b.Threshold

	return &BurnRateResult{
		Alert:       b,
		ShortRate:   shortRate,
		LongRate:    longRate,
		Firing:      firing,
		EvaluatedAt: now,
	}, nil
}

// BurnRateFromSLO computes the burn rate for a given error rate and SLO target.
// A burn rate of 1.0 exactly consumes the budget over the full SLO window.
func BurnRateFromSLO(observedErrorRate, sloTarget float64) float64 {
	allowedError := 1.0 - sloTarget
	if allowedError == 0 {
		return 0
	}
	return observedErrorRate / allowedError
}

// BudgetConsumedByBurnRate returns how much budget is consumed in windowMinutes
// when burning at the given rate, expressed as a fraction (0..1).
func BudgetConsumedByBurnRate(burnRate float64, windowMinutes, totalWindowMinutes float64) float64 {
	if totalWindowMinutes == 0 {
		return 0
	}
	return burnRate * windowMinutes / totalWindowMinutes
}

// RecommendedThresholds returns the standard Google SRE burn-rate alert thresholds
// for a given SLO window (e.g. 30 days = 43200 minutes).
// Returns pairs of (shortWindow, longWindow, threshold, severity).
func RecommendedThresholds(sloWindowMinutes float64) []BurnRateAlert {
	return []BurnRateAlert{
		// 2% budget in 1h → 14.4x burn rate → page
		{ShortWindow: 1 * time.Hour, LongWindow: 5 * time.Minute, Threshold: 14.4, Severity: "page"},
		// 5% budget in 6h → 6x burn rate → page
		{ShortWindow: 6 * time.Hour, LongWindow: 30 * time.Minute, Threshold: 6.0, Severity: "page"},
		// 10% budget in 3d → 3x burn rate → ticket
		{ShortWindow: 3 * 24 * time.Hour, LongWindow: 6 * time.Hour, Threshold: 3.0, Severity: "ticket"},
		// 10% budget in 3d → 1x burn rate → ticket
		{ShortWindow: 6 * 24 * time.Hour, LongWindow: 24 * time.Hour, Threshold: 1.0, Severity: "ticket"},
	}
}
