//go:build integration

// File integration_test.go runs the public API on the live sample programs (PRJ-08 §3, third layer): a real session of Run and the
// analysis of the profiles of the cobaias. It proves the planted problems come out and that the session's own samples do not (RFC-0003
// §5 R7, T8). Run it with -tags=integration; the windows are short so that the package stays under 20 s under -race.

package gopherscope

import (
	"context"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/nplus"
	"github.com/fsvxavier/gopherscope/report"
)

// liveCapture is the capture of the cobaias: the cpu profile over a window of 2 s, which is short and enough for the samples.
var liveCapture = testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second}

// liveThresholds lowers the minimum CPU time of cpu.* detectors (cpu.min_cpu_total, ADR-0013) to what a 2 s window gives under -race,
// where the runtime takes few samples; the planted problem keeps its share of the samples, so the rule is still the one tested.
var liveThresholds = detector.Thresholds{"cpu.min_cpu_total": 5e7}

// TestEndToEnd proves that the planted problems of the samples come out of the analysis of the API.
func TestEndToEnd(t *testing.T) {
	s, err := New(WithThresholds(liveThresholds))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := testprog.Get("busyloop")
	if !ok {
		t.Fatal("cobaia busyloop not registered")
	}
	in := testprog.Collect(t, p, false, liveCapture)
	r, err := s.Analyze(context.Background(), in)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
	// The expectations are the markers "gopherscope:expect" of the sample, checked on the marked line (PRJ-08 §3).
	exps, err := testprog.Expectations("internal/testprog/busyloop/main.go")
	if err != nil || len(exps) == 0 {
		t.Fatalf("no expectations in busyloop: %v", err)
	}
	for _, e := range exps {
		testprog.AssertFinding(t, r.Findings, e)
	}
}

// TestSelfExcluded proves that the report of a real Run holds no frame of the module outside the cobaias: the session is not in the
// result, while the planted problem of the cobaia that runs beside it still is (R7, T8).
func TestSelfExcluded(t *testing.T) {
	p, ok := testprog.Get("busyloop")
	if !ok {
		t.Fatal("cobaia busyloop not registered")
	}
	// The cobaia is the entry of its goroutine, not a closure of this package: a closure would put a frame of this test in the
	// stacks, and the samples of the cobaia would be taken for the session's own.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)

	s, err := New(WithThresholds(liveThresholds))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Run(context.Background(), collector.Recipe{Name: "self", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
	if !hasCode(r.Findings, "cpu.busy_loop") {
		t.Fatalf("the cobaia's problem is missing; codes = %v", codesOf(r.Findings))
	}
	for _, f := range r.Findings {
		if isSession(f.Location.Function) {
			t.Fatalf("session frame in findings: %+v", f.Location)
		}
	}
	for _, pr := range r.Profiles {
		for _, fs := range pr.TopFlat {
			if isSession(fs.Function) {
				t.Fatalf("session frame in top_flat of %s: %s", pr.Kind, fs.Function)
			}
		}
	}
}

// isSession reports whether fn is a function of this module outside the cobaias.
func isSession(fn string) bool {
	const m = "github.com/fsvxavier/gopherscope"
	if strings.HasPrefix(fn, m+"/internal/testprog/") {
		return false
	}
	return strings.HasPrefix(fn, m+".") || strings.HasPrefix(fn, m+"/")
}

func hasCode(fs []report.Finding, code string) bool {
	for _, f := range fs {
		if f.Code == code {
			return true
		}
	}
	return false
}

func codesOf(fs []report.Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

// sessionRaws collects heap and goroutine profiles the way Run does, inside a session label, while the busyloop cobaia runs.
func sessionRaws(t *testing.T) []analysis.Input {
	t.Helper()
	p, ok := testprog.Get("busyloop")
	if !ok {
		t.Fatal("cobaia busyloop not registered")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	var raws []collector.Raw
	var err error
	pprof.Do(ctx, pprof.Labels(analysis.SelfLabel, "1"), func(ctx context.Context) {
		raws, err = collector.New().Collect(ctx, collector.Recipe{Name: "self", Kinds: []report.Kind{report.KindHeap, report.KindGoroutine}})
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	var in []analysis.Input
	for _, r := range raws {
		in = append(in, analysis.Input{Kind: r.Kind, Name: string(r.Kind), Data: r.Data, Text: r.Text, TakenAt: r.TakenAt, Duration: r.Duration, Skipped: r.Skipped})
	}
	return in
}

// sessionStacks counts the goroutines of the dump and the samples of every view that have a session frame, and the dump goroutines
// that run the cobaia.
func sessionStacks(t *testing.T, b *analysis.Bundle) (self, cobaia int) {
	t.Helper()
	d, ok := b.Dump()
	if !ok {
		t.Fatal("no goroutine dump")
	}
	for _, g := range d.Goroutines {
		for _, f := range g.Stack {
			if isSession(f.Function) {
				self++
				break
			}
		}
		for _, f := range g.Stack {
			if strings.HasPrefix(f.Function, "github.com/fsvxavier/gopherscope/internal/testprog/busyloop.") {
				cobaia++
				break
			}
		}
	}
	for _, k := range b.Kinds() {
		v, _ := b.View(k)
		for _, s := range v.Match(func(analysis.StackSample) bool { return true }) {
			for _, f := range s.Stack {
				if isSession(f.Function) {
					self++
					break
				}
			}
		}
	}
	return self, cobaia
}

// TestSelfExcludedDiscriminates is the negative proof of R7: the same session portraits, loaded without the exclusion, do hold
// session frames, so the empty result with it is the work of the exclusion and not of a profile that never saw the session. The
// goroutine dump carries no label, so this proves the frame rule; removing Options.Exclude or the frame loop of SelfMatcher fails it.
func TestSelfExcludedDiscriminates(t *testing.T) {
	in := sessionRaws(t)
	plain, err := analysis.Load(in, analysis.Meta{}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if self, _ := sessionStacks(t, plain); self == 0 {
		t.Fatal("control: the portraits hold no session frame, the proof would pass for nothing")
	}
	b, err := analysis.Load(in, analysis.Meta{}, analysis.Options{Exclude: analysis.SelfMatcher(selfModule, selfModule+"/internal/testprog")})
	if err != nil {
		t.Fatal(err)
	}
	self, cobaia := sessionStacks(t, b)
	if self != 0 {
		t.Fatalf("%d session stacks left after the exclusion", self)
	}
	if cobaia == 0 {
		t.Fatal("the cobaia goroutine was dropped with the session: the testprog exemption leaks the other way")
	}
}
