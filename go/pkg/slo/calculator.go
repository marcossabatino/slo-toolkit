package slo

import (
	"context"
	"fmt"
	"time"

	"github.com/msabatino/sre-slo-toolkit/pkg/datasource"
	"github.com/msabatino/sre-slo-toolkit/pkg/sli"
)

// ComplianceResult is the full evaluation of a single SLO.
type ComplianceResult struct {
	Definition  *Definition
	SLIResult   sli.Result
	ErrorBudget *ErrorBudget
	Compliant   bool
	EvaluatedAt time.Time
}

// Calculator evaluates SLOs against a metrics datasource.
type Calculator struct {
	ds datasource.Datasource
}

// NewCalculator creates a Calculator backed by the given datasource.
func NewCalculator(ds datasource.Datasource) *Calculator {
	return &Calculator{ds: ds}
}

// Evaluate fetches metrics and computes compliance for a single SLO.
func (c *Calculator) Evaluate(ctx context.Context, def *Definition) (*ComplianceResult, error) {
	if err := def.Validate(); err != nil {
		return nil, fmt.Errorf("invalid SLO definition: %w", err)
	}

	now := time.Now()
	start := def.Window.StartTime(now)

	var sliValue float64

	switch def.SLI.Type {
	case sli.TypeRatio:
		good, err := c.ds.QueryRange(ctx, def.SLI.GoodQuery, start, now)
		if err != nil {
			return nil, fmt.Errorf("query good events: %w", err)
		}
		total, err := c.ds.QueryRange(ctx, def.SLI.TotalQuery, start, now)
		if err != nil {
			return nil, fmt.Errorf("query total events: %w", err)
		}
		if total == 0 {
			return nil, fmt.Errorf("no traffic observed in window %s", def.Window.Duration)
		}
		sliValue = good / total

	case sli.TypeLatency:
		val, err := c.ds.QueryInstant(ctx, def.SLI.Query)
		if err != nil {
			return nil, fmt.Errorf("query latency percentile: %w", err)
		}
		if val <= def.SLI.Threshold {
			sliValue = 1.0
		}

	default:
		return nil, fmt.Errorf("unsupported SLI type: %s", def.SLI.Type)
	}

	budget, err := Calculate(def.Name, def.Target, def.Window.Duration, sliValue)
	if err != nil {
		return nil, err
	}

	return &ComplianceResult{
		Definition: def,
		SLIResult: sli.Result{
			Value:     sliValue,
			Timestamp: now,
			Window:    def.Window.Duration,
		},
		ErrorBudget: budget,
		Compliant:   sliValue >= def.Target,
		EvaluatedAt: now,
	}, nil
}

// EvaluateAll evaluates a slice of SLO definitions concurrently.
func (c *Calculator) EvaluateAll(ctx context.Context, defs []*Definition) ([]*ComplianceResult, []error) {
	results := make([]*ComplianceResult, len(defs))
	errs := make([]error, len(defs))

	type job struct {
		idx int
		def *Definition
	}

	jobs := make(chan job, len(defs))
	for i, d := range defs {
		jobs <- job{i, d}
	}
	close(jobs)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for j := range jobs {
			r, err := c.Evaluate(ctx, j.def)
			results[j.idx] = r
			errs[j.idx] = err
		}
	}()
	<-done

	return results, errs
}
