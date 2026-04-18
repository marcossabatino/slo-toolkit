package slo

import (
	"fmt"

	"github.com/msabatino/sre-slo-toolkit/pkg/sli"
)

// Definition is a complete SLO specification.
type Definition struct {
	Name       string
	Target     float64    // e.g. 0.999
	Window     sli.Window
	SLI        sli.Spec
	Datasource DatasourceConfig
	Alerts     AlertConfig
}

// DatasourceConfig points to a metrics backend.
type DatasourceConfig struct {
	Type    string // "prometheus" | "datadog"
	URL     string
	APIKey  string
	APPKey  string
}

// AlertConfig holds burn-rate alert thresholds.
type AlertConfig struct {
	BurnRates []BurnRateThreshold
}

// BurnRateThreshold is a single multi-window burn-rate alert rule.
type BurnRateThreshold struct {
	ShortWindow string  // e.g. "1h"
	LongWindow  string  // e.g. "6h"
	Threshold   float64 // burn-rate multiplier, e.g. 14.4
	Severity    string  // "page" | "ticket"
}

// ErrorBudgetMinutes returns the total allowed downtime in minutes for the window.
func (d *Definition) ErrorBudgetMinutes() float64 {
	allowedError := 1.0 - d.Target
	return allowedError * d.Window.Duration.Minutes()
}

// Validate checks that the SLO definition is complete and coherent.
func (d *Definition) Validate() error {
	if d.Name == "" {
		return fmt.Errorf("SLO name is required")
	}
	if d.Target <= 0 || d.Target >= 1 {
		return fmt.Errorf("target must be between 0 and 1 exclusive, got %f", d.Target)
	}
	if d.Window.Duration == 0 {
		return fmt.Errorf("window duration must be non-zero")
	}
	return nil
}
