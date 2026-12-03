//go:build integration

// File live_integration.go holds the helpers and the two live cases of the contention rules: the Bundle that analysis.Load builds from a
// live collection, the rules that detector.Default gives for the two codes, and the check of a defective and a corrected sample (RFC-0006
// §9 T5 and T6; PRJ-08 §3). It is built only with -tags=integration.

package conclive

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	_ "github.com/fsvxavier/gopherscope/detector/conc"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/chanunbuffered"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/mutexhot"
	"github.com/fsvxavier/gopherscope/report"
)

// window is the window of a live collection (PRJ-08 §2: at most 2 s). The block and mutex profiles are taken in a pair 500 ms apart, so the
// window of their delta, which the rules divide by, is 1,5 s (analysis.Bundle.DeltaSpan).
const window = 2 * time.Second

// capture is the receita latency-low-cpu (PRJ-04 §4) over window: the block and mutex profiles, taken as a pair.
var capture = testprog.Capture{
	Kinds:   []report.Kind{report.KindBlock, report.KindMutex},
	Window:  window,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

// contentionCodes are the codes of the rules that these live cases check.
var contentionCodes = map[string]bool{"conc.mutex_contention": true, "conc.channel_block": true}

// Bundle loads the inputs of a live collection as the analysis does: this repository is the main module, the process is warm, and the
// window is window.
func Bundle(t *testing.T, in []analysis.Input) *analysis.Bundle {
	t.Helper()
	meta := analysis.Meta{GoVersion: runtime.Version(), Uptime: time.Hour, Window: window}
	b, err := analysis.Load(in, meta, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	return b
}

// Run collects the sample name (its defective version, or the corrected one when fixed is true) and runs the two contention rules on it.
// It returns their findings only, so a check of one sample does not read the goroutines that another sample left behind.
func Run(t *testing.T, name string, fixed bool) []report.Finding {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", name)
	}
	var rules []detector.Detector
	for _, d := range detector.Default() {
		if contentionCodes[d.Code()] {
			rules = append(rules, d)
		}
	}
	fs, _, err := detector.Run(context.Background(), rules, Bundle(t, testprog.Collect(t, p, fixed, capture)), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs
}

// Mark returns the single marker of code in the source of the sample name, failing the test on any other set (PRJ-08 §3).
func Mark(t *testing.T, name, code string) testprog.Expect {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", name)
	}
	exps, err := testprog.Expectations(p.Source)
	if err != nil {
		t.Fatalf("Expectations(%s): %v", p.Source, err)
	}
	if len(exps) != 1 || exps[0].Code != code {
		t.Fatalf("%s: quer um marcador %s, veio %+v", p.Source, code, exps)
	}
	return exps[0]
}

// InFunc returns the findings of fs whose function name contains name, such as "mutexhot.fixed" for the corrected closure.
func InFunc(fs []report.Finding, name string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if strings.Contains(f.Location.Function, name) {
			out = append(out, f)
		}
	}
	return out
}

// CheckMutexRate fails the test when the runtime's mutex fraction is not the value it had before the test. Collect puts the rate back, so
// this checks that the sample left the profiling as it found it.
func CheckMutexRate(t *testing.T, before int) {
	t.Helper()
	if after := runtime.SetMutexProfileFraction(-1); after != before {
		t.Errorf("mutex fraction after the test = %d, want %d (restored)", after, before)
	}
}
