//go:build integration

// File live_integration_test.go runs the sample programs under runtime/pprof and checks that cpu.hot_path, cpu.busy_loop and the
// three category codes
// point at the marked line of the defective version, and that the corrected version gives no problem (RFC-0004 §9 T1, T6;
// PRJ-08 §3). It runs with -tags=integration.

package cpu

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/jsonheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/logspam"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/regexloop"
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

// liveCase runs the cpu rules over a live collection of the sample prog. The defective version must
// give each marked finding of code at its marked line, and no finding of the other code: each sample proves one code only
// (RFC-0004 §5 R7). The corrected version gives no finding of either code.
func liveCase(t *testing.T, prog, code string) {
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
	// The rules of one session, in the order of Run: R7 is kept by each rule, so the order given does not matter (Order).
	rules := []detector.Detector{hotPath{}, busyLoop{}, categoryRule{serialization}, categoryRule{regexCompile}, categoryRule{logging}}

	defective, _, err := detector.Run(context.Background(), rules, liveBundle(t, testprog.Collect(t, p, false, capture)), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	defective = underModule(defective, p.Source)
	for _, e := range marks {
		if e.Code == code {
			testprog.AssertFinding(t, defective, e)
		}
	}
	for _, other := range Order() {
		if other != code {
			testprog.AssertNoFinding(t, defective, other)
		}
	}

	fixed, _, err := detector.Run(context.Background(), rules, liveBundle(t, testprog.Collect(t, p, true, capture)), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, c := range Order() {
		testprog.AssertNoFinding(t, fixed, c)
	}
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

// TestHotPathLive is T1: the loop of the hotpath sample is reported at its marked line, and the corrected sample is not.
func TestHotPathLive(t *testing.T) {
	liveCase(t, "hotpath", "cpu.hot_path")
}

// TestBusyLoopLive is T6: the busy loop of the busyloop sample is reported at its marked line, and the corrected sample is not.
func TestBusyLoopLive(t *testing.T) {
	liveCase(t, "busyloop", "cpu.busy_loop")
}

// TestJSONHeavyLive is T2: the encoding in the jsonheavy sample is reported at its marked line as cpu.serialization, and the
// corrected sample is not (R2, R7).
func TestJSONHeavyLive(t *testing.T) {
	liveCase(t, "jsonheavy", "cpu.serialization")
}

// TestRegexLoopLive is T3: the compilation in the regexloop sample is reported at its marked line as cpu.regex_compile, and the
// corrected sample, which compiles once, is not (R3).
func TestRegexLoopLive(t *testing.T) {
	liveCase(t, "regexloop", "cpu.regex_compile")
}

// TestLogSpamLive is T5: the log line in the logspam sample is reported at its marked line as cpu.logging, and the corrected sample is
// not (R5).
func TestLogSpamLive(t *testing.T) {
	liveCase(t, "logspam", "cpu.logging")
}
