//go:build integration

// File live_integration_test.go runs the three samples of RFC-0008 §9 (T3 serial, T4 gcheavy, T5 oversub) live, each in its defective and
// its corrected version, and checks that the rules fire on the first and not on the second (PRJ-08 §3). It runs with -tags=integration.
// It is a package of its own because it takes about 16 s under -race, past the budget of detector/rt (coverage/thresholds.yaml excludes it).

package rtlive

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	_ "github.com/fsvxavier/gopherscope/detector/rt"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/oversub"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/serial"
	"github.com/fsvxavier/gopherscope/report"
)

// liveWindow is the window of a live trace, as the window of a live collection (testprog maxWindow, 2 s).
const liveWindow = 2 * time.Second

// liveBundle loads the trace of program p, defective or corrected, and the allocs profile when withAllocs is set, into a Bundle whose
// main module is this one, so that the user frames of the sample are user code.
func liveBundle(t *testing.T, name string, fixed, withAllocs bool) *analysis.Bundle {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia %s não registrado", name)
	}
	in := []analysis.Input{testprog.CollectTrace(t, p, fixed, liveWindow)}
	if withAllocs {
		in = append(in, testprog.Collect(t, p, fixed, testprog.Capture{Kinds: []report.Kind{report.KindAllocs}, Window: liveWindow})...)
	}
	b, err := analysis.Load(in, analysis.Meta{GOMAXPROCS: 8}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestLiveSerial is T3: the global lock of the serial sample gives conc.low_parallelism located on the marked lock line; the corrected
// sample gives none.
func TestLiveSerial(t *testing.T) {
	b := liveBundle(t, "serial", false, false)
	logSummary(t, b)
	fs, ne, err := detector.Run(context.Background(), detector.Default(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	got := codeFindings(fs, "conc.low_parallelism")
	if len(got) != 1 {
		t.Fatalf("conc.low_parallelism = %d achados (não avaliados %+v); quer 1", len(got), ne)
	}
	file, line := markLine(t, "serial", "conc.low_parallelism")
	if !strings.HasSuffix(got[0].Location.File, file) || got[0].Location.Line != line {
		t.Fatalf("location %s:%d; quer %s:%d", got[0].Location.File, got[0].Location.Line, file, line)
	}
	fb := liveBundle(t, "serial", true, false)
	logSummary(t, fb)
	fixedFs, _, err := detector.Run(context.Background(), detector.Default(), fb, detector.DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(codeFindings(fixedFs, "conc.low_parallelism")); n != 0 {
		t.Fatalf("versão corrigida: %d conc.low_parallelism; quer 0", n)
	}
}

// TestLiveGCHeavy is T4: the short-lived allocations of gcheavy give rt.gc_latency, located on the allocation line with the allocs
// profile of the session; the pooled version gives none.
func TestLiveGCHeavy(t *testing.T) {
	b := liveBundle(t, "gcheavy", false, true)
	logSummary(t, b)
	fs, ne, err := detector.Run(context.Background(), detector.Default(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	got := codeFindings(fs, "rt.gc_latency")
	if len(got) != 1 {
		t.Fatalf("rt.gc_latency = %d achados (não avaliados %+v); quer 1", len(got), ne)
	}
	file, line := markLine(t, "gcheavy", "rt.gc_latency")
	if !strings.HasSuffix(got[0].Location.File, file) || got[0].Location.Line != line {
		t.Fatalf("location %s:%d; quer %s:%d", got[0].Location.File, got[0].Location.Line, file, line)
	}
	fb := liveBundle(t, "gcheavy", true, true)
	logSummary(t, fb)
	fixedFs, _, err := detector.Run(context.Background(), detector.Default(), fb, detector.DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(codeFindings(fixedFs, "rt.gc_latency")); n != 0 {
		t.Fatalf("versão corrigida: %d rt.gc_latency; quer 0", n)
	}
}

// TestLiveOversub is T5: 64 goroutines on two processors give rt.sched_latency; the pool of two workers gives none.
func TestLiveOversub(t *testing.T) {
	b := liveBundle(t, "oversub", false, false)
	logSummary(t, b)
	fs, ne, err := detector.Run(context.Background(), detector.Default(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(codeFindings(fs, "rt.sched_latency")); n != 1 {
		t.Fatalf("rt.sched_latency = %d achados (não avaliados %+v); quer 1", n, ne)
	}
	fb := liveBundle(t, "oversub", true, false)
	logSummary(t, fb)
	fixedFs, _, err := detector.Run(context.Background(), detector.Default(), fb, detector.DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(codeFindings(fixedFs, "rt.sched_latency")); n != 0 {
		t.Fatalf("versão corrigida: %d rt.sched_latency; quer 0", n)
	}
}

// codeFindings returns the findings of code among fs.
func codeFindings(fs []report.Finding, code string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

// markLine returns the file and the line of the marker for code in the sample file.
func markLine(t *testing.T, name, code string) (string, int) {
	t.Helper()
	p, _ := testprog.Get(name)
	marks, err := testprog.Expectations(p.Source)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range marks {
		if m.Code == code {
			return m.File, m.Line
		}
	}
	t.Fatalf("sem marcação %s em %s", code, p.Source)
	return "", 0
}

// logSummary writes the values the rules read, so that a failing run shows them (the summary of the trace of b).
func logSummary(t *testing.T, b *analysis.Bundle) {
	t.Helper()
	s := b.Trace()
	if s == nil {
		t.Logf("sem resumo: %v", b.TraceErr())
		return
	}
	t.Logf("duration=%v procs=%d busy=%v util=%.3f runnable_p99=%v n=%d gc_ranges=%d waits=%d partial=%v",
		s.Duration, s.Procs, s.ProcBusy, float64(s.ProcBusy)/(float64(s.Duration)*float64(s.Procs)),
		s.RunnableWait.Quantile(0.99), s.RunnableWait.N, len(s.GCRanges), len(s.TopWaits), s.Partial)
}
