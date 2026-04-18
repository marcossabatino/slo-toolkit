package slo

import (
	"testing"
	"time"
)

func TestCalculate_FullBudget(t *testing.T) {
	// SLI == target means zero errors consumed.
	eb, err := Calculate("test-slo", 0.999, 30*24*time.Hour, 0.999)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eb.ConsumedFraction != 0 {
		t.Errorf("expected consumed=0, got %.4f", eb.ConsumedFraction)
	}
	if eb.BurnRate != 0 {
		t.Errorf("expected burn_rate=0, got %.4f", eb.BurnRate)
	}
}

func TestCalculate_PartialConsumption(t *testing.T) {
	// Error rate = 0.05%, allowed = 0.1% → 50% consumed.
	eb, err := Calculate("test-slo", 0.999, 30*24*time.Hour, 0.9995)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	const wantConsumed = 0.5
	if diff := eb.ConsumedFraction - wantConsumed; diff > 0.001 || diff < -0.001 {
		t.Errorf("expected consumed≈%.2f, got %.4f", wantConsumed, eb.ConsumedFraction)
	}
}

func TestCalculate_Exhausted(t *testing.T) {
	// SLI worse than target — budget fully consumed.
	eb, err := Calculate("test-slo", 0.999, 30*24*time.Hour, 0.998)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !eb.IsExhausted() {
		t.Error("expected budget to be exhausted")
	}
}

func TestCalculate_BurnRate(t *testing.T) {
	// Error rate = 1.44%, allowed = 0.1% → burn rate ≈ 14.4x
	eb, err := Calculate("test-slo", 0.999, 30*24*time.Hour, 1.0-0.0144)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	const wantBurnRate = 14.4
	if diff := eb.BurnRate - wantBurnRate; diff > 0.1 || diff < -0.1 {
		t.Errorf("expected burn_rate≈%.1f, got %.4f", wantBurnRate, eb.BurnRate)
	}
}

func TestCalculate_InvalidTarget(t *testing.T) {
	_, err := Calculate("bad", 1.0, 30*24*time.Hour, 0.999)
	if err == nil {
		t.Error("expected error for target=1.0")
	}
}

func TestRemainingPercent(t *testing.T) {
	eb := &ErrorBudget{ConsumedFraction: 0.75}
	if got := eb.RemainingPercent(); got != 25.0 {
		t.Errorf("expected 25.0, got %.2f", got)
	}
}

func TestRemainingPercent_Negative(t *testing.T) {
	eb := &ErrorBudget{ConsumedFraction: 1.5}
	if got := eb.RemainingPercent(); got != 0 {
		t.Errorf("expected 0 when over-consumed, got %.2f", got)
	}
}
