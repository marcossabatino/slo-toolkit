package alert

import "testing"

func TestBurnRateFromSLO(t *testing.T) {
	tests := []struct {
		errorRate float64
		target    float64
		want      float64
	}{
		{0.001, 0.999, 1.0},    // exactly consuming at budget rate
		{0.0144, 0.999, 14.4},  // 14.4x burn — consume full 30d budget in ~2d
		{0.0, 0.999, 0.0},      // no errors
		{0.0005, 0.999, 0.5},   // half burn rate
	}

	for _, tc := range tests {
		got := BurnRateFromSLO(tc.errorRate, tc.target)
		if diff := got - tc.want; diff > 0.01 || diff < -0.01 {
			t.Errorf("BurnRateFromSLO(%.4f, %.3f) = %.4f, want %.4f",
				tc.errorRate, tc.target, got, tc.want)
		}
	}
}

func TestBudgetConsumedByBurnRate(t *testing.T) {
	// 14.4x burn for 1h in a 30d window consumes ~2% of budget.
	totalMinutes := float64(30 * 24 * 60)
	consumed := BudgetConsumedByBurnRate(14.4, 60, totalMinutes)
	const want = 0.02
	if diff := consumed - want; diff > 0.001 || diff < -0.001 {
		t.Errorf("expected %.3f, got %.4f", want, consumed)
	}
}
