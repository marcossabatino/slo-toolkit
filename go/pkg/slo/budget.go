package slo

import (
	"fmt"
	"time"
)

// ErrorBudget represents the computed state of an SLO's error budget.
type ErrorBudget struct {
	SLOName string

	// Static bounds derived from the SLO definition.
	Target          float64
	AllowedErrorRate float64 // 1 - Target
	TotalMinutes    float64  // window length in minutes

	// Observed values.
	CurrentSLI  float64
	ErrorRate   float64 // observed error fraction

	// Derived budget metrics.
	ConsumedFraction float64 // how much of the budget is consumed (0..1+)
	RemainingMinutes float64 // time-equivalent minutes remaining
	BurnRate         float64 // current burn rate multiplier

	// Projection.
	TTD time.Duration // time to depletion at current burn rate (0 = already depleted)
}

// Calculate computes the error budget from an SLO definition and observed SLI.
func Calculate(name string, target float64, window time.Duration, currentSLI float64) (*ErrorBudget, error) {
	if target <= 0 || target >= 1 {
		return nil, fmt.Errorf("target must be between 0 and 1, got %f", target)
	}
	allowedError := 1.0 - target
	totalMinutes := window.Minutes()
	errorRate := 1.0 - currentSLI

	var consumedFraction float64
	if allowedError > 0 {
		consumedFraction = errorRate / allowedError
	}

	remainingFraction := 1.0 - consumedFraction
	remainingMinutes := remainingFraction * totalMinutes * allowedError
	// Simpler interpretation: remaining budget in minutes of allowed downtime.
	remainingMinutes = (1.0 - consumedFraction) * allowedError * totalMinutes

	var burnRate float64
	if allowedError > 0 {
		burnRate = errorRate / allowedError
	}

	var ttd time.Duration
	if burnRate > 0 {
		minutesLeft := (1.0 - consumedFraction) * totalMinutes / burnRate
		if minutesLeft > 0 {
			ttd = time.Duration(minutesLeft * float64(time.Minute))
		}
	}

	return &ErrorBudget{
		SLOName:          name,
		Target:           target,
		AllowedErrorRate: allowedError,
		TotalMinutes:     totalMinutes,
		CurrentSLI:       currentSLI,
		ErrorRate:        errorRate,
		ConsumedFraction: consumedFraction,
		RemainingMinutes: remainingMinutes,
		BurnRate:         burnRate,
		TTD:              ttd,
	}, nil
}

// IsExhausted returns true when more than 100% of the budget is consumed.
func (e *ErrorBudget) IsExhausted() bool {
	return e.ConsumedFraction >= 1.0
}

// RemainingPercent returns the remaining budget as a 0-100 percentage.
func (e *ErrorBudget) RemainingPercent() float64 {
	r := (1.0 - e.ConsumedFraction) * 100
	if r < 0 {
		return 0
	}
	return r
}
