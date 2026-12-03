//go:build integration

// File live_integration.go holds the helpers of the live I/O cases: the Bundle that analysis.Load builds from a live collection, the rules
// that detector.Default gives for the two codes, and the check of a defective and a corrected sample (RFC-0007 §9 T1 and T3; PRJ-08 §3).
// It is built only with -tags=integration.

package iolive

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	_ "github.com/fsvxavier/gopherscope/detector/ioint"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/httppool"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/nplus"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/slowhttp"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/sqlpool"
	"github.com/fsvxavier/gopherscope/report"
)

// window is the window of a live collection (PRJ-08 §2: at most 2 s). The goroutine dump is taken at its end.
const window = 2 * time.Second

// capture is the goroutine profile and its dump over window, which the two I/O rules read.
var capture = testprog.Capture{Kinds: []report.Kind{report.KindGoroutine}, Window: window}

// cpuCapture is the CPU profile over window, which io.n_plus_one reads.
var cpuCapture = testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: window}

// ioCodes are the codes of the rules that these live cases check.
var ioCodes = map[string]bool{"io.slow_external_call": true, "io.conn_pool_starvation": true, "io.n_plus_one": true}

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

// Run collects the sample name (its defective version, or the corrected one when fixed is true) and runs the two I/O rules on it. It
// returns their findings only.
func Run(t *testing.T, name string, fixed bool) []report.Finding {
	t.Helper()
	return RunWith(t, name, fixed, capture)
}

// RunWith is Run with the capture c, for the rules that read another profile than the goroutine dump.
func RunWith(t *testing.T, name string, fixed bool, c testprog.Capture) []report.Finding {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", name)
	}
	var rules []detector.Detector
	for _, d := range detector.Default() {
		if ioCodes[d.Code()] {
			rules = append(rules, d)
		}
	}
	fs, _, err := detector.Run(context.Background(), rules, Bundle(t, testprog.Collect(t, p, fixed, c)), detector.DefaultThresholds())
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

// InFunc returns the findings of fs whose function name contains name, such as "slowhttp.fixed" for the corrected closure.
func InFunc(fs []report.Finding, name string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if strings.Contains(f.Location.Function, name) {
			out = append(out, f)
		}
	}
	return out
}

// InFile returns the findings of fs whose file starts with dir, such as "internal/testprog/sqlpool/". A binary runs every sample of the test
// in one process, so the goroutines of an earlier sample may still wait when a later one is read; the check of a sample reads only its own
// files.
func InFile(fs []report.Finding, dir string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if strings.HasPrefix(f.Location.File, dir) {
			out = append(out, f)
		}
	}
	return out
}
