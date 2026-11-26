// File cputest_test.go holds the helpers of the cpu detector tests: the window of the synthetic profiles, their frames and
// samples, and the Bundle that analysis.Load builds from them (RFC-0004 §9; PRJ-08 §3).

package cpu

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// window is W of the synthetic profiles: 10 s, so that a value of 1e9 ns is 10 % of a core.
const window = 10 * time.Second

// fr is a frame of a synthetic stack in main.go at line.
func fr(function string, line int64) analysistest.Frame {
	return analysistest.Frame{Function: function, File: "main.go", Line: line}
}

// smp is a sample of value ns on the stack given, leaf first.
func smp(value int64, stack ...analysistest.Frame) analysistest.Sample {
	return analysistest.Sample{Stack: stack, Value: value}
}

// bundleWith loads in as the cpu profile of a session of length window. The uptime is an hour, so the session is not in
// warm-up, and the main module is example.com/svc.
func bundleWith(t testing.TB, window time.Duration, in analysis.Input) *analysis.Bundle {
	t.Helper()
	meta := analysis.Meta{GoVersion: "go1.27", Uptime: time.Hour, Window: window}
	b, err := analysis.Load([]analysis.Input{in}, meta, analysis.Options{MainModule: "example.com/svc"})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	return b
}

// bundle is bundleWith for the cpu profile of samples and the window of the package.
func bundle(t testing.TB, samples ...analysistest.Sample) *analysis.Bundle {
	t.Helper()
	return bundleWith(t, window, analysistest.CPU("test", samples...))
}

// run calls Detect of d on b with the default thresholds and fails the test on an error.
func run(t testing.TB, d detector.Detector, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, err := d.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("%s: Detect: %v", d.Code(), err)
	}
	return fs
}

// TestRulesDeclare checks what the rules declare to the registry: the code and the profile they read (RFC-0004 §4.1).
func TestRulesDeclare(t *testing.T) {
	for _, d := range []detector.Detector{hotPath{}, busyLoop{}} {
		if len(d.Needs()) != 1 || d.Needs()[0] != report.KindCPU {
			t.Fatalf("%s: Needs = %v; quer [cpu]", d.Code(), d.Needs())
		}
	}
	if (hotPath{}).Code() != "cpu.hot_path" || (busyLoop{}).Code() != "cpu.busy_loop" {
		t.Fatalf("códigos = %s e %s", (hotPath{}).Code(), (busyLoop{}).Code())
	}
}

// TestNoCPUProfile: a session with no cpu profile gives nothing from either rule, and no error, because Run lists the rule as
// not evaluated before it calls Detect (RFC-0012 §5 R7).
func TestNoCPUProfile(t *testing.T) {
	heap := analysistest.Profile("heap", report.KindHeap, "inuse_space", "bytes", smp(10, fr("main.hot", 10)))
	b := bundleWith(t, window, heap)
	if fs := run(t, hotPath{}, b); len(fs) != 0 {
		t.Fatalf("hot_path sem cpu: %+v", fs)
	}
	if fs := run(t, busyLoop{}, b); len(fs) != 0 {
		t.Fatalf("busy_loop sem cpu: %+v", fs)
	}
}
