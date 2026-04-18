package sli

import "time"

type Type string

const (
	TypeRatio   Type = "ratio"
	TypeLatency Type = "latency"
	TypeBool    Type = "bool"
)

// Result holds a computed SLI value for a time window.
type Result struct {
	Value     float64
	GoodCount float64
	TotalCount float64
	Timestamp time.Time
	Window    time.Duration
}

// Spec is the generic SLI specification loaded from config.
type Spec struct {
	Type      Type
	GoodQuery  string
	TotalQuery string
	// Latency-specific
	Query     string
	Threshold float64
}

// Calculator computes an SLI value given raw metric data.
type Calculator interface {
	Compute(good, total float64) Result
}
