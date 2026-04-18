package sli

import (
	"fmt"
	"time"
)

// RatioSLI measures availability as good_events / total_events.
type RatioSLI struct {
	GoodQuery  string
	TotalQuery string
}

func (r *RatioSLI) Compute(good, total float64) (Result, error) {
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

// ErrorRate returns 1 - SLI value (fraction of bad events).
func ErrorRate(sliValue float64) float64 {
	return 1.0 - sliValue
}
