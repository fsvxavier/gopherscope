// File threads_test.go checks the conc.thread_creation rule on synthetic threadcreate profiles (RFC-0006 §5 R6; PRJ-08 §3, first layer).
// The profiles are built with analysistest, and each case states its GOMAXPROCS and its thread count.

package conc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// newm is the runtime frame where the runtime creates a thread, the leaf of most threadcreate stacks (RFC-0006 §5 R6).
var newm = analysistest.Frame{Function: "runtime.newm", File: "/usr/local/go/src/runtime/proc.go", Line: 2000}

// threadsProfile is the threadcreate profile of one portrait with total threads created under stack.
func threadsProfile(total int64, stack ...analysistest.Frame) analysis.Input {
	in := analysistest.Profile("threadcreate", report.KindThreadCreate, "threadcreate", "count",
		analysistest.Sample{Stack: stack, Value: total})
	in.TakenAt = t0
	return in
}

// loadProcs builds the bundle of inputs as a process with procs as GOMAXPROCS, which R6 compares the threads with.
func loadProcs(t *testing.T, procs int, ins ...analysis.Input) *analysis.Bundle {
	t.Helper()
	b, err := analysis.Load(ins, analysis.Meta{Uptime: time.Hour, GOMAXPROCS: procs}, analysis.Options{MainModule: testModule})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// threadsDetect runs the rule on b with the defaults and fails the test on an error.
func threadsDetect(t *testing.T, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, err := threads.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return fs
}

// TestThreadsFires is R6: 120 threads with GOMAXPROCS 8 is above 8 × 10 and above 100, so the rule fires with medium confidence.
func TestThreadsFires(t *testing.T) {
	fs := threadsDetect(t, loadProcs(t, 8, threadsProfile(120, newm)))
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Code != "conc.thread_creation" || f.Confidence != report.ConfidenceMedium {
		t.Errorf("code, confidence = %s, %s; want conc.thread_creation, medium", f.Code, f.Confidence)
	}
	if got := evidence(t, f, "threadcreate_total").Value; got != 120 {
		t.Errorf("threadcreate_total = %v, want 120", got)
	}
}

// TestThreadsNotFires: 90 threads is below threads_min (100) although it is above 8 × 10, and 150 threads with GOMAXPROCS 16 is
// below 16 × 10 (160).
func TestThreadsNotFires(t *testing.T) {
	if fs := threadsDetect(t, loadProcs(t, 8, threadsProfile(90, newm))); len(fs) != 0 {
		t.Errorf("90 threads gave %+v, want none", fs)
	}
	if fs := threadsDetect(t, loadProcs(t, 16, threadsProfile(150, newm))); len(fs) != 0 {
		t.Errorf("150 threads with GOMAXPROCS 16 gave %+v, want none", fs)
	}
}

// TestThreadsExact is the limit of R6: a count equal to threads_min, or equal to GOMAXPROCS × threads_factor, does not fire.
func TestThreadsExact(t *testing.T) {
	if fs := threadsDetect(t, loadProcs(t, 8, threadsProfile(100, newm))); len(fs) != 0 {
		t.Errorf("100 threads gave %+v, want none (not above threads_min)", fs)
	}
	if fs := threadsDetect(t, loadProcs(t, 12, threadsProfile(120, newm))); len(fs) != 0 {
		t.Errorf("120 threads with GOMAXPROCS 12 gave %+v, want none (not above 12 × 10)", fs)
	}
}

// TestThreadsAttribution: a stack with only runtime frames is charged to its leaf as nearest (ADR-0005); a stack with a user frame is
// charged to that frame as user.
func TestThreadsAttribution(t *testing.T) {
	fs := threadsDetect(t, loadProcs(t, 8, threadsProfile(120, newm)))
	if len(fs) != 1 || fs[0].Attribution != report.AttributionNearest || fs[0].Location.Function != "runtime.newm" {
		t.Errorf("runtime-only stack gave %+v, want nearest at runtime.newm", fs)
	}
	user := analysistest.Frame{Function: testModule + "/cgo.Call", File: "/src/" + testModule + "/cgo/cgo.go", Line: 7}
	fs = threadsDetect(t, loadProcs(t, 8, threadsProfile(120, user, newm)))
	if len(fs) != 1 || fs[0].Attribution != report.AttributionUser || fs[0].Location.Function != testModule+"/cgo.Call" {
		t.Errorf("user stack gave %+v, want user at cgo.Call", fs)
	}
}

// TestThreadsNoGOMAXPROCS: without GOMAXPROCS the limit is unknown, so the rule is not evaluable (RFC-0006 §6).
func TestThreadsNoGOMAXPROCS(t *testing.T) {
	_, err := threads.Detect(context.Background(), loadProcs(t, 0, threadsProfile(120, newm)), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Fatalf("err = %v, want one wrapping ErrNotEvaluable", err)
	}
}

// TestThreadsNotCollected: without the threadcreate profile the run lists the rule as not collected, and does not fail.
func TestThreadsNotCollected(t *testing.T) {
	fs, nes, err := detector.Run(context.Background(), []detector.Detector{threads}, loadProcs(t, 8, gor(0)), detector.DefaultThresholds())
	if err != nil || len(fs) != 0 || len(nes) != 1 {
		t.Fatalf("Run = %+v, %+v, %v; want no finding, one not evaluated, no error", fs, nes, err)
	}
	if got, err := threads.Detect(context.Background(), loadProcs(t, 8, gor(0)), detector.DefaultThresholds()); err != nil || got != nil {
		t.Errorf("Detect without the profile = %+v, %v; want nil, nil", got, err)
	}
}

// TestThreadsHeaviest is the choice of the heaviest site: among samples with the most threads, the first one wins (a tie does not move
// the site), and a lighter site never does.
func TestThreadsHeaviest(t *testing.T) {
	user := func(fn string, line int64) analysistest.Frame {
		return analysistest.Frame{Function: testModule + "/" + fn, File: "/src/" + testModule + "/" + fn + ".go", Line: line}
	}
	first, light, tie := user("a.First", 10), user("b.Light", 20), user("c.Tie", 30)
	in := analysistest.Multi("threadcreate", report.KindThreadCreate, []analysistest.ValueType{{Name: "threadcreate", Unit: "count"}},
		analysistest.Values{Stack: []analysistest.Frame{newm, first}, Values: []int64{300}},
		analysistest.Values{Stack: []analysistest.Frame{newm, light}, Values: []int64{200}},
		analysistest.Values{Stack: []analysistest.Frame{newm, tie}, Values: []int64{300}})
	in.TakenAt = t0
	fs := threadsDetect(t, loadProcs(t, 8, in))
	if len(fs) != 1 || fs[0].Location.Function != testModule+"/a.First" {
		t.Fatalf("site = %+v, quer o primeiro dos empatados (a.First)", fs)
	}
}

// Mutante equivalente de conc/threads.go (ADR-0019 item 7), registrado aqui com o motivo:
//   - 84:20 (len(s.Values) > 0 vira >= 0): toda amostra de um perfil de threadcreate carrega um valor por tipo de amostra (pprof
//     exige isso ao ler), e esse perfil tem um tipo; com len 0 a condição nunca é avaliada no caminho real.
