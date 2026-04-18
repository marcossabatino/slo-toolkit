package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/msabatino/sre-slo-toolkit/pkg/sli"
	"github.com/msabatino/sre-slo-toolkit/pkg/slo"
)

// File is the top-level structure of a YAML config file.
type File struct {
	SLOs []SLOConfig `yaml:"slos"`
}

// SLOConfig is the YAML representation of a single SLO.
type SLOConfig struct {
	Name       string           `yaml:"name"`
	Target     float64          `yaml:"target"`
	Window     string           `yaml:"window"` // e.g. "30d", "7d"
	SLI        SLIConfig        `yaml:"sli"`
	Datasource DatasourceConfig `yaml:"datasource"`
	Alerts     AlertsConfig     `yaml:"alerts"`
}

// SLIConfig holds query strings.
type SLIConfig struct {
	Type      string  `yaml:"type"`
	Good      string  `yaml:"good"`
	Total     string  `yaml:"total"`
	Query     string  `yaml:"query"`
	Threshold float64 `yaml:"threshold"`
}

// DatasourceConfig holds backend connection info.
type DatasourceConfig struct {
	Type   string `yaml:"type"`
	URL    string `yaml:"url"`
	APIKey string `yaml:"api_key"`
	APPKey string `yaml:"app_key"`
}

// AlertsConfig holds burn-rate thresholds.
type AlertsConfig struct {
	BurnRate []BurnRateConfig `yaml:"burn_rate"`
}

// BurnRateConfig is a single burn-rate alert rule in YAML.
type BurnRateConfig struct {
	ShortWindow string  `yaml:"short_window"`
	LongWindow  string  `yaml:"long_window"`
	Threshold   float64 `yaml:"threshold"`
	Severity    string  `yaml:"severity"`
}

// Load reads and parses a YAML config file.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}
	var f File
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse config file: %w", err)
	}
	return &f, nil
}

// ToDefinitions converts the parsed YAML config into domain SLO definitions.
func (f *File) ToDefinitions() ([]*slo.Definition, error) {
	defs := make([]*slo.Definition, 0, len(f.SLOs))
	for _, c := range f.SLOs {
		d, err := toDefinition(c)
		if err != nil {
			return nil, fmt.Errorf("SLO %q: %w", c.Name, err)
		}
		defs = append(defs, d)
	}
	return defs, nil
}

func toDefinition(c SLOConfig) (*slo.Definition, error) {
	windowDur, err := parseWindow(c.Window)
	if err != nil {
		return nil, err
	}

	spec := sli.Spec{
		Type:       sli.Type(c.SLI.Type),
		GoodQuery:  c.SLI.Good,
		TotalQuery: c.SLI.Total,
		Query:      c.SLI.Query,
		Threshold:  c.SLI.Threshold,
	}

	burnRates := make([]slo.BurnRateThreshold, 0, len(c.Alerts.BurnRate))
	for _, br := range c.Alerts.BurnRate {
		burnRates = append(burnRates, slo.BurnRateThreshold{
			ShortWindow: br.ShortWindow,
			LongWindow:  br.LongWindow,
			Threshold:   br.Threshold,
			Severity:    br.Severity,
		})
	}

	return &slo.Definition{
		Name:   c.Name,
		Target: c.Target,
		Window: sli.Window{
			Type:     sli.WindowRolling,
			Duration: windowDur,
		},
		SLI: spec,
		Datasource: slo.DatasourceConfig{
			Type:   c.Datasource.Type,
			URL:    c.Datasource.URL,
			APIKey: c.Datasource.APIKey,
			APPKey: c.Datasource.APPKey,
		},
		Alerts: slo.AlertConfig{BurnRates: burnRates},
	}, nil
}

// parseWindow converts strings like "30d", "7d", "24h" to time.Duration.
func parseWindow(s string) (time.Duration, error) {
	if len(s) < 2 {
		return 0, fmt.Errorf("invalid window %q", s)
	}
	unit := s[len(s)-1]
	valueStr := s[:len(s)-1]
	var value int
	if _, err := fmt.Sscanf(valueStr, "%d", &value); err != nil {
		return 0, fmt.Errorf("invalid window value %q", s)
	}
	switch unit {
	case 'd':
		return time.Duration(value) * 24 * time.Hour, nil
	case 'h':
		return time.Duration(value) * time.Hour, nil
	case 'w':
		return time.Duration(value) * 7 * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unknown window unit %q in %q", unit, s)
	}
}
