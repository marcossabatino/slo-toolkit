package alert

import "time"

// ExhaustionForecast projects when the error budget will be fully consumed.
type ExhaustionForecast struct {
	SLOName          string
	ConsumedFraction float64
	BurnRate         float64
	WindowRemaining  time.Duration // how much of the SLO window is left
	TTD              time.Duration // time to full depletion at current burn rate
	WillExhaust      bool
}

// Forecast computes the time-to-depletion given current budget state.
func Forecast(
	name string,
	consumedFraction float64,
	burnRate float64,
	sloWindow time.Duration,
) ExhaustionForecast {
	remainingFraction := 1.0 - consumedFraction
	if remainingFraction <= 0 {
		return ExhaustionForecast{
			SLOName:         name,
			ConsumedFraction: consumedFraction,
			BurnRate:        burnRate,
			WillExhaust:     true,
			TTD:             0,
		}
	}

	// At burn rate B consuming from a full window W, depletion happens at W/B.
	// Remaining budget / burn rate gives time left.
	var ttd time.Duration
	if burnRate > 0 {
		minutesLeft := (remainingFraction / burnRate) * sloWindow.Minutes()
		ttd = time.Duration(minutesLeft * float64(time.Minute))
	}

	return ExhaustionForecast{
		SLOName:          name,
		ConsumedFraction: consumedFraction,
		BurnRate:         burnRate,
		WillExhaust:      burnRate > 0,
		TTD:              ttd,
	}
}
