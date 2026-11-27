// File hotpath_test.go checks the rule cpu.hot_path (RFC-0004 §5 R1, R7) on synthetic profiles: the three cases of PRJ-08 §3
// and the idle profile of T8 (RFC-0004 §9).

package cpu

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// stdJSON is a stdlib sample with no user frame: encoding/json.Marshal on the leaf.
func stdJSON(value int64) analysistest.Sample {
	return smp(value, analysistest.Frame{Function: "encoding/json.Marshal", File: "encode.go", Line: 1})
}

// firstEvidence returns the first evidence of f and fails the test when there is none.
func firstEvidence(t testing.TB, f report.Finding) report.Evidence {
	t.Helper()
	if len(f.Evidence) == 0 {
		t.Fatalf("finding %s has no evidence", f.Code)
	}
	return f.Evidence[0]
}

// TestIdle is T8 as amended by RFC-0004 §10.1 (2026-11-26): a profile with T = 0.5 s gives no finding from either rule.
// Both rules return the not-evaluable error with the reason of the idle profile, so Run lists them in notEvaluated.
func TestIdle(t *testing.T) {
	b := bundle(t, smp(5e8, fr("main.spin", 10)))
	fs, err := hotPath{}.Detect(context.Background(), b, detector.DefaultThresholds())
	if len(fs) != 0 {
		t.Fatalf("hot_path ocioso: findings = %+v; quer nenhum", fs)
	}
	if !errors.Is(err, detector.ErrNotEvaluable) || err.Error() != "idle: cpu total 500ms below 1s" {
		t.Fatalf("hot_path ocioso: erro = %v; quer not-evaluable com o motivo idle", err)
	}
	_, notEval, runErr := detector.Run(context.Background(), []detector.Detector{hotPath{}, busyLoop{}}, b, detector.DefaultThresholds())
	if runErr != nil || len(notEval) != 2 || notEval[0].Reason != "idle: cpu total 500ms below 1s" {
		t.Fatalf("Run: notEvaluated = %+v, err = %v; quer os dois regras com o motivo idle", notEval, runErr)
	}
}

// TestHotFires: flat = 20 % of T gives cpu.hot_path with medium severity, high confidence, user attribution and the flat evidence.
func TestHotFires(t *testing.T) {
	b := bundle(t, smp(2e9, fr("main.hot", 10)), stdJSON(8e9))
	fs := run(t, hotPath{}, b)
	if len(fs) != 1 {
		t.Fatalf("findings = %d, quer 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Severity != report.SeverityMedium || f.Confidence != report.ConfidenceHigh || f.Attribution != report.AttributionUser {
		t.Fatalf("severity %s confidence %s attribution %s; quer medium high user", f.Severity, f.Confidence, f.Attribution)
	}
	if f.Location.Function != "main.hot" {
		t.Fatalf("location = %s; quer main.hot", f.Location.Function)
	}
	ev := firstEvidence(t, f)
	want := report.Evidence{Metric: "flat_share", Value: 0.20, Unit: "ratio", Threshold: 0.15, WindowNS: 10e9}
	if ev.Metric != want.Metric || math.Abs(ev.Value-want.Value) > 1e-9 || ev.Unit != want.Unit || ev.Threshold != want.Threshold || ev.WindowNS != want.WindowNS {
		t.Fatalf("evidence = %+v; quer %+v", ev, want)
	}
}

// TestHotHigh: flat = 41 % of T gives high severity.
func TestHotHigh(t *testing.T) {
	b := bundle(t, smp(4.1e9, fr("main.hot", 10)), stdJSON(5.9e9))
	fs := run(t, hotPath{}, b)
	if len(fs) != 1 || fs[0].Severity != report.SeverityHigh {
		t.Fatalf("findings = %+v; quer 1 com severidade high", fs)
	}
}

// TestHotNotFires: flat = 14 % does not fire, and a stdlib function with 50 % and no user frame does not fire by the flat rule.
func TestHotNotFires(t *testing.T) {
	if fs := run(t, hotPath{}, bundle(t, smp(1.4e9, fr("main.hot", 10)), stdJSON(8.6e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum", fs)
	}
	if fs := run(t, hotPath{}, bundle(t, stdJSON(5e9), stdJSON(5e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum para biblioteca padrão sem quadro user", fs)
	}
}

// TestHotThresholdExact: flat = 15.0 % exactly does not fire, because the rule is "passa de" (strictly above).
func TestHotThresholdExact(t *testing.T) {
	if fs := run(t, hotPath{}, bundle(t, smp(1.5e9, fr("main.hot", 10)), stdJSON(8.5e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum no limiar exato", fs)
	}
}

// TestHotLine: the finding points to line 12, the line with the most samples of the function (R1). The function takes 4.5 s of
// the 10 s T, 0.45 of a core, so it is a hot path and not a busy loop (R6 would claim 1.3 cores of a shallow stack before R1).
func TestHotLine(t *testing.T) {
	b := bundle(t,
		smp(1e9, fr("main.hot", 10)),
		smp(3e9, fr("main.hot", 12)),
		smp(5e8, fr("main.hot", 13)),
		stdJSON(5.5e9),
	)
	fs := run(t, hotPath{}, b)
	if len(fs) != 1 || fs[0].Location.Line != 12 {
		t.Fatalf("findings = %+v; quer uma no local linha 12", fs)
	}
}

// TestHotCum is the second part of R1: a user site whose samples fall in the low-level runtime (map access) with a share above
// hot_cum_share gives the data_structure subtype, and the same share in encoding/json (not low-level) gives nothing.
func TestHotCum(t *testing.T) {
	mapAccess := analysistest.Frame{Function: "runtime.mapaccess1_faststr", File: "map.go", Line: 1}
	b := bundle(t, smp(3.5e9, mapAccess, fr("main.lookup", 20), fr("main.main", 5)), stdJSON(6.5e9))
	fs := run(t, hotPath{}, b)
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	f := fs[0]
	ev := firstEvidence(t, f)
	if f.Subtype != "data_structure" || ev.Metric != "cum_share" || ev.Threshold != 0.30 || f.Location.Function != "main.lookup" || f.Location.Line != 20 {
		t.Fatalf("finding = %+v; quer data_structure, cum_share, limiar 0.30, main.lookup:20", f)
	}
	json := bundle(t, smp(3.5e9, analysistest.Frame{Function: "encoding/json.Marshal", File: "encode.go", Line: 1}, fr("main.lookup", 20)), stdJSON(6.5e9))
	if fs := run(t, hotPath{}, json); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum para encoding/json", fs)
	}
}

// TestClaimedSkipped is R7: a sample that a rule has charged (claims) does not enter cpu.hot_path, and sampled gives only the rest.
func TestClaimedSkipped(t *testing.T) {
	b := bundle(t, smp(2e9, fr("main.hot", 10)), stdJSON(8e9))
	if fs := run(t, hotPath{}, b); len(fs) != 1 {
		t.Fatalf("sem consumo, findings = %d; quer 1", len(fs))
	}
	v, _ := b.View(report.KindCPU)
	cl := &claims{taken: map[int]bool{}}
	cl.mark(0)
	if got := sampled(v, cl); len(got) != 1 || got[0].idx != 1 {
		t.Fatalf("amostras não consumidas = %+v; quer só a de índice 1", got)
	}
}

// TestUnknownValue: a profile without the value cpu gives an error from Detect, and Run lists the rule as not evaluated.
func TestUnknownValue(t *testing.T) {
	heap := analysistest.Profile("heap", report.KindCPU, "inuse_space", "bytes", smp(10, fr("main.hot", 10)))
	b := bundleWith(t, window, heap)
	if _, err := (hotPath{}).Detect(context.Background(), b, detector.DefaultThresholds()); err == nil {
		t.Fatal("Detect sem o valor cpu não devolveu erro")
	}
	if _, err := (busyLoop{}).Detect(context.Background(), b, detector.DefaultThresholds()); err == nil {
		t.Fatal("busyLoop sem o valor cpu não devolveu erro")
	}
}

// TestHotIdleBoundary: a total of exactly cpu.min_cpu_total (1 s) is evaluated, not idle.
func TestHotIdleBoundary(t *testing.T) {
	if fs := run(t, hotPath{}, bundle(t, smp(1e9, fr("main.hot", 10)))); len(fs) != 1 {
		t.Fatalf("T = 1 s exact: findings = %+v; quer 1", fs)
	}
}

// TestHotSeverityBoundary: a flat share of exactly cpu.hot_high_share (0.40) is medium, because high is "above" that value.
func TestHotSeverityBoundary(t *testing.T) {
	fs := run(t, hotPath{}, bundle(t, smp(4e9, fr("main.hot", 10)), stdJSON(6e9)))
	if len(fs) != 1 || fs[0].Severity != report.SeverityMedium {
		t.Fatalf("flat 0.40 exact: findings = %+v; quer 1 de severidade medium", fs)
	}
}

// TestHotCumBoundary: a user caller whose cum share is exactly cpu.hot_cum_share (0.30) under a low-level runtime leaf gives nothing,
// because the rule fires when the share is "above" the threshold.
func TestHotCumBoundary(t *testing.T) {
	mapAccess := analysistest.Frame{Function: "runtime.mapaccess1_faststr", File: "map.go", Line: 1}
	if fs := run(t, hotPath{}, bundle(t, smp(3e9, mapAccess, fr("main.lookup", 5)), stdJSON(7e9))); len(fs) != 0 {
		t.Fatalf("cum 0.30 exact: findings = %+v; quer nenhum", fs)
	}
}

// TestHotEmptyStack: a sample with no frame at all is skipped by the grouping, and the rule still evaluates the rest.
func TestHotEmptyStack(t *testing.T) {
	fs := run(t, hotPath{}, bundle(t, smp(2e9), smp(8e9, fr("main.hot", 10))))
	if len(fs) != 1 || fs[0].Location.Function != "main.hot" {
		t.Fatalf("pilha vazia: findings = %+v; quer só main.hot", fs)
	}
}
