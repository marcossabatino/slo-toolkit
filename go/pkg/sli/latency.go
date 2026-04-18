package sli

import (
	"fmt"
	"time"
)

// LatencySLI measures the fraction of requests served below a latency threshold.
// It relies on Prometheus histogram_quantile or a pre-computed good/total split.
type LatencySLI struct {
	// Query should return a single scalar: the current percentile value in seconds.
	Query     string
	Threshold float64 // e.g. 0.3 for 300ms
}

// ComputeFromPercentile checks whether the current percentile is within threshold.
// Returns 1.0 (good) or 0.0 (bad) as a binary SLI value.
func (l *LatencySLI) ComputeFromPercentile(currentPercentile float64) (Result, error) {
	if l.Threshold <= 0 {
		return Result{}, fmt.Errorf("latency threshold must be > 0")
	}
	value := 0.0
	if currentPercentile <= l.Threshold {
		value = 1.0
	}
	return Result{
		Value:     value,
		Timestamp: time.Now(),
	}, nil
}

// Compute implements the ratio-based latency SLI where callers pre-split
// good (fast) requests from total requests using two Prometheus queries.
func (l *LatencySLI) Compute(good, total float64) (Result, error) {
	if total == 0 {
		return Result{}, fmt.Errorf("total_events is zero: no traffic observed")
	}
	return Result{
		Value:      good / total,
		GoodCount:  good,
		TotalCount: total,
		Timestamp:  time.Now(),
	}, nil
}
