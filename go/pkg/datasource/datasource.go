package datasource

import (
	"context"
	"time"
)

// Datasource is the interface all metric backends must implement.
type Datasource interface {
	// QueryInstant returns a single scalar value for a PromQL/metrics query at now.
	QueryInstant(ctx context.Context, query string) (float64, error)

	// QueryRange aggregates a query over [start, end] and returns a scalar.
	// For availability SLIs this is typically the sum of good/total counters.
	QueryRange(ctx context.Context, query string, start, end time.Time) (float64, error)
}
