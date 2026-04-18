package sli

import (
	"fmt"
	"time"
)

// WindowType distinguishes rolling vs. calendar-aligned windows.
type WindowType string

const (
	WindowRolling  WindowType = "rolling"
	WindowCalendar WindowType = "calendar"
)

// Window defines the measurement period for an SLO.
type Window struct {
	Type     WindowType
	Duration time.Duration
}

// CommonWindows provides pre-built window constants.
var (
	Window7d  = Window{Type: WindowRolling, Duration: 7 * 24 * time.Hour}
	Window28d = Window{Type: WindowRolling, Duration: 28 * 24 * time.Hour}
	Window30d = Window{Type: WindowRolling, Duration: 30 * 24 * time.Hour}
)

// PrometheusRange returns the Prometheus range string for a rolling window.
// e.g. "720h" for 30 days.
func (w Window) PrometheusRange() string {
	h := int(w.Duration.Hours())
	return formatDuration(h)
}

// StartTime returns the start of the window relative to now.
func (w Window) StartTime(now time.Time) time.Time {
	return now.Add(-w.Duration)
}

func formatDuration(hours int) string {
	if hours%24 == 0 {
		days := hours / 24
		return fmt.Sprintf("%dd", days)
	}
	return fmt.Sprintf("%dh", hours)
}
