//go:build integration

// File live_integration.go holds the helpers that the live tests of the cpu rules share: the window of a live collection, the
// Bundle that analysis.Load builds from it, the path of a finding relative to the module, and the case that checks a defective and a
// corrected sample (RFC-0004 §9 T1 to T6; PRJ-08 §3). It is built only with -tags=integration.

package cpulive

import (
	"context"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/detector/cpu"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// Window is the window of a live collection (PRJ-08 §2: at most 2 s, so that the test stays under its timeout). It is not reduced:
// at 1,5 s TestBusyLoopLive failed one run in five (review M1 of PR #19).
const Window = 2 * time.Second

// Bundle loads the inputs of a live collection as the analysis does: the module of this repository is the main module, the process is
// warm, and the window is Window.
func Bundle(t *testing.T, in []analysis.Input) *analysis.Bundle {
	t.Helper()
	meta := analysis.Meta{GoVersion: runtime.Version(), Uptime: time.Hour, Window: Window}
	b, err := analysis.Load(in, meta, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	return b
}

// UnderModule returns fs with the file of each finding cut to rel when it ends with "/"+rel. Without -trimpath, analysis.relPath keeps
// the path below the directory named after the module ("gopherscope"), so a checkout or worktree with another name (as the worktrees of
// AGENTS.md §5) would keep a longer path, and the test would fail for the name of a directory. Only the location of the file changes;
// the line and the function are the ones measured.
func UnderModule(fs []report.Finding, rel string) []report.Finding {
	out := make([]report.Finding, len(fs))
	for i, f := range fs {
		if strings.HasSuffix(f.Location.File, "/"+rel) {
			f.Location.File = rel
		}
		out[i] = f
	}
	return out
}

// Case runs the rules of the cpu package over a live collection of the sample prog. The defective version must give each marked finding
// of code at its marked line, and no finding of any other code of cpu.Order (RFC-0004 §5 R7). The corrected version gives no finding of
// any code of cpu.Order. The codes in ignore are left out of both checks: a sample whose own allocation puts its collector share near
// cpu.gc_share may bring cpu.gc_pressure, and the caller names that code and says why in its test.
func Case(t *testing.T, prog, code string, ignore ...string) {
	t.Helper()
	p, ok := testprog.Get(prog)
	if !ok {
		t.Fatalf("cobaia %s não registrado", prog)
	}
	marks, err := testprog.Expectations(p.Source)
	if err != nil {
		t.Fatal(err)
	}
	capture := testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: Window}

	defective, _, err := detector.Run(context.Background(), detector.Default(), Bundle(t, testprog.Collect(t, p, false, capture)), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	defective = UnderModule(defective, p.Source)
	for _, e := range marks {
		if e.Code == code {
			testprog.AssertFinding(t, defective, e)
		}
	}
	for _, other := range cpu.Order() {
		if other != code && !slices.Contains(ignore, other) {
			testprog.AssertNoFinding(t, defective, other)
		}
	}

	fixed, _, err := detector.Run(context.Background(), detector.Default(), Bundle(t, testprog.Collect(t, p, true, capture)), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, c := range cpu.Order() {
		if !slices.Contains(ignore, c) {
			testprog.AssertNoFinding(t, fixed, c)
		}
	}
}
