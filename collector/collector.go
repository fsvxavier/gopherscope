// File collector.go declares the ports of the collector: Kind, Raw, Recipe and the Collector interface (RFC-0002 §4.1).

package collector

import (
	"context"
	"io"
	"runtime/pprof"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// Kind is the pprof profile type. It is an alias of report.Kind, which declares it (RFC-0002 §10.1).
type Kind = report.Kind

// Raw is one profile as collected, before analysis. Data is the pprof protobuf (debug=0). Text is set only for goroutine,
// in the debug=2 form. Skipped gives the reason when the profile could not be collected; then Data and Text are empty.
// Kind and TakenAt are always set.
type Raw struct {
	Kind     Kind
	TakenAt  time.Time
	Duration time.Duration // zero for a snapshot
	Data     []byte
	Text     []byte
	Skipped  string
}

// Recipe is the list of profiles to collect and their parameters (RFC-0002 §4.1). Window applies to cpu, block and mutex;
// the zero value of the optional fields means the collector's default.
type Recipe struct {
	// Name is the recipe name shown in the report (PRJ-04 §4).
	Name string
	// Window is how long cpu, block and mutex are collected.
	Window time.Duration
	// Kinds lists the profiles to collect, in the order of RFC-0002 §5.
	Kinds []Kind
	// Pair lists the profiles taken twice, PairGap apart, to compute a delta.
	Pair []Kind
	// PairGap is the time between the two snapshots of a pair.
	PairGap time.Duration
	// ForceGC runs runtime.GC before the heap snapshot so it reflects live memory.
	ForceGC bool
	// BlockRate is the block profile rate enabled only during the window (ADR-0006).
	BlockRate int
	// MutexFrac is the mutex profile fraction enabled only during the window (ADR-0006).
	MutexFrac int
	// TraceWindow is how long the execution trace is recorded when Kinds has trace and RecentTrace is false (RFC-0008 §5 R6).
	TraceWindow time.Duration
	// RecentTrace takes the trace from the flight recorder's window instead of opening a new window (RFC-0008 §5 R6).
	RecentTrace bool
}

// Collector collects the profiles of a recipe. It returns the raw profiles and the error that stopped the collection, if any.
type Collector interface {
	Collect(ctx context.Context, r Recipe) ([]Raw, error)
}

// lookup finds a predefined runtime profile by name. It is a variable so the tests can simulate a runtime without a profile
// (RFC-0002 §9 T6).
var lookup = pprof.Lookup

// write writes profile p to w in the given debug form. It is a variable so the tests can simulate a failing write, which a
// bytes.Buffer never reports.
var write = func(p *pprof.Profile, w io.Writer, debug int) error { return p.WriteTo(w, debug) }
