// File thresholds.go declares the thresholds of the rules of detector/rt, with the defaults of the table of RFC-0008 §5 (ADR-0013).
// rt.sched_min_samples is not in that table: it protects the p99 from a few waits (RFC-0008 §10.1, 2026-11-27).

package rt

import (
	"math"

	"github.com/fsvxavier/gopherscope/detector"
)

// unbounded is the domain of a threshold with no upper bound.
var unbounded = math.Inf(1)

// ratio is the domain of a fraction in [0, 1].
var ratio = detector.Domain{Min: 0, Max: 1}

// init declares the six thresholds of the rules. A value outside its domain or a second declaration panics at start.
func init() {
	detector.DeclareThreshold("rt.gc_time_share", 0.10, "ratio", ratio)
	detector.DeclareThreshold("rt.gc_assist_share", 0.05, "ratio", ratio)
	detector.DeclareThreshold("rt.sched_p99", 10e6, "nanoseconds", detector.Domain{Min: 0, Max: unbounded})
	// rt.sched_min_samples counts only the waits of the program's goroutines (RFC-0008 §10.1, BE-F5-014): the waits of the runtime and
	// of the collector do not count toward the minimum, so a quiet service with runtime waits falls to not_evaluated.
	detector.DeclareThreshold("rt.sched_min_samples", 100, "count", detector.Domain{Min: 1, Max: unbounded})
	detector.DeclareThreshold("conc.parallel_min_util", 0.30, "ratio", ratio)
	detector.DeclareThreshold("conc.parallel_wait_share", 0.50, "ratio", ratio)
}
