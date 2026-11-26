//go:build integration

// File live_integration_test.go runs the sample programs under runtime/pprof and checks that cpu.hot_path and cpu.busy_loop
// point at the marked line of the defective version, and that the corrected version gives no problem (RFC-0004 §9 T1, T6;
// PRJ-08 §3). It runs with -tags=integration.

package cpu

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	"github.com/fsvxavier/gopherscope/report"
)

// liveWindow is the window of a live collection (PRJ-08 §2: at most 2 s, so the test stays under its timeout).
const liveWindow = 2 * time.Second

// liveBundle loads the cpu input of a live collection as the analysis does: the module of this repository is the main
// module, the process is warm, and the window is liveWindow.
func liveBundle(t *testing.T, in []analysis.Input) *analysis.Bundle {
	t.Helper()
	meta := analysis.Meta{GoVersion: runtime.Version(), Uptime: time.Hour, Window: liveWindow}
	b, err := analysis.Load(in, meta, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	return b
}

// liveCase checks one sample program: the defective version must give each marked finding of code at its marked line, and
// the corrected one must give no finding of code (the idle finding is not a problem, so it is left out).
func liveCase(t *testing.T, prog, code string, d detector.Detector) {
	t.Helper()
	p, ok := testprog.Get(prog)
	if !ok {
		t.Fatalf("cobaia %s não registrado", prog)
	}
	marks, err := testprog.Expectations(p.Source)
	if err != nil {
		t.Fatal(err)
	}
	capture := testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: liveWindow}

	defective := run(t, d, liveBundle(t, testprog.Collect(t, p, false, capture)))
	for _, e := range marks {
		if e.Code == code {
			testprog.AssertFinding(t, underModule(defective, e.File), e)
		}
	}

	fixed := run(t, d, liveBundle(t, testprog.Collect(t, p, true, capture)))
	testprog.AssertNoFinding(t, withoutIdle(fixed), code)
}

// underModule returns fs with the file of each finding cut to rel when it ends with "/"+rel. Without -trimpath, analysis.relPath
// keeps the path below the directory named after the module ("gopherscope"), so a checkout or worktree with another name (as
// the worktrees of AGENTS.md §5) would keep a longer path, and the test would fail for the name of a directory. Only the
// location of the file changes; the line and the function are the ones measured.
func underModule(fs []report.Finding, rel string) []report.Finding {
	out := make([]report.Finding, len(fs))
	for i, f := range fs {
		if strings.HasSuffix(f.Location.File, "/"+rel) {
			f.Location.File = rel
		}
		out[i] = f
	}
	return out
}

// withoutIdle returns the findings that are not the idle finding of T8, which is information and not a problem.
func withoutIdle(fs []report.Finding) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if f.Subtype != "idle" {
			out = append(out, f)
		}
	}
	return out
}

// TestHotPathLive is T1: the loop of the hotpath sample is reported at its marked line, and the corrected sample is not.
func TestHotPathLive(t *testing.T) {
	liveCase(t, "hotpath", "cpu.hot_path", hotPath{})
}

// TestBusyLoopLive is T6: the busy loop of the busyloop sample is reported at its marked line, and the corrected sample is not.
func TestBusyLoopLive(t *testing.T) {
	liveCase(t, "busyloop", "cpu.busy_loop", busyLoop{})
}
