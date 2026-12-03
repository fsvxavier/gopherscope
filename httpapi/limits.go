// File limits.go holds the limits the API checks before it starts a session: the interval between two sessions (RFC-0012 §5 R2) and the
// windows above their maximum (R3). The limiter has no lock of its own: the runner checks and stamps it under its mutex, so a check and
// the registration of the session it allows are one step (R4).

package httpapi

import (
	"fmt"
	"slices"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// limiter keeps the instant the last session ended, for the interval of RFC-0012 §5 R2. A zero minInterval disables the interval.
type limiter struct {
	minInterval time.Duration
	lastEnd     time.Time // zero until the first session ends
}

// retryAfter returns how long a new session must still wait at now. It returns zero when the session may start.
func (l *limiter) retryAfter(now time.Time) time.Duration {
	if l.minInterval <= 0 || l.lastEnd.IsZero() {
		return 0
	}
	left := l.lastEnd.Add(l.minInterval).Sub(now)
	if left < 0 {
		return 0
	}
	return left
}

// ended records that a session ended at now.
func (l *limiter) ended(now time.Time) { l.lastEnd = now }

// rateLimitedError is returned by runner.Start when the interval since the last session has not passed. retryAfter is the time left.
type rateLimitedError struct{ retryAfter time.Duration }

// Error implements error.
func (e *rateLimitedError) Error() string {
	return fmt.Sprintf("gopherscope: a session may start again in %s", e.retryAfter)
}

// retryAfterSeconds rounds d up to whole seconds, the unit of the Retry-After header, so the caller never retries before the time left.
func retryAfterSeconds(d time.Duration) int {
	return int((d + time.Second - 1) / time.Second)
}

// checkWindow refuses a recipe whose window is above the maximum of its kind: MaxCPUWindow for every recipe, and MaxTraceWindow too when
// the recipe collects the execution trace (RFC-0012 §5 R3). A window is refused, never cut. A zero maximum disables its check.
func (a *api) checkWindow(rc collector.Recipe) error {
	if a.cfg.MaxCPUWindow > 0 && rc.Window > a.cfg.MaxCPUWindow {
		return fmt.Errorf("window must be at most %s", a.cfg.MaxCPUWindow)
	}
	if a.cfg.MaxTraceWindow > 0 && slices.Contains(rc.Kinds, report.KindTrace) && !rc.RecentTrace &&
		max(rc.Window, rc.TraceWindow) > a.cfg.MaxTraceWindow {
		return fmt.Errorf("window of a trace recipe must be at most %s", a.cfg.MaxTraceWindow)
	}
	return nil
}
