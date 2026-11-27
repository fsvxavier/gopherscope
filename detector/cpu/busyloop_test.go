// File busyloop_test.go checks the rule cpu.busy_loop (RFC-0004 §5 R6) on synthetic profiles: the three cases of PRJ-08 §3,
// the wait exclusion, the window guard and the confidence, which is always medium.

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

// spinOn is a sample of the user loop main.spin, called from main.worker, of value ns.
func spinOn(value int64) analysistest.Sample {
	return smp(value, fr("main.spin", 10), fr("main.worker", 4))
}

// TestBusyFires: a user leaf with 0.95 of a core in a shallow, constant stack gives cpu.busy_loop with medium confidence and
// the core_fraction evidence.
func TestBusyFires(t *testing.T) {
	fs := run(t, busyLoop{}, bundle(t, spinOn(9.5e9)))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	f := fs[0]
	if f.Code != "cpu.busy_loop" || f.Confidence != report.ConfidenceMedium || f.Location.Function != "main.spin" || f.Location.Line != 10 {
		t.Fatalf("finding = %+v; quer cpu.busy_loop, confidence medium, main.spin:10", f)
	}
	ev := firstEvidence(t, f)
	if ev.Metric != "core_fraction" || math.Abs(ev.Value-0.95) > 1e-9 || ev.Threshold != 0.9 {
		t.Fatalf("evidence = %+v; quer core_fraction 0.95 com limiar 0.9", ev)
	}
}

// TestBusyNotFires covers the shape rule: five frames under the loop (depth above 4), and four distinct stacks (above 3),
// each with 0.95 of a core, give nothing.
func TestBusyNotFires(t *testing.T) {
	deep := smp(9.5e9, fr("main.spin", 10), fr("main.a", 1), fr("main.b", 2), fr("main.c", 3), fr("main.d", 4), fr("main.e", 5))
	if fs := run(t, busyLoop{}, bundle(t, deep)); len(fs) != 0 {
		t.Fatalf("profundidade 5: findings = %+v; quer nenhum", fs)
	}
	var varied []analysistest.Sample
	for _, caller := range []string{"main.a", "main.b", "main.c", "main.d"} {
		varied = append(varied, smp(2.375e9, fr("main.spin", 10), fr(caller, 1)))
	}
	if fs := run(t, busyLoop{}, bundle(t, varied...)); len(fs) != 0 {
		t.Fatalf("4 pilhas distintas: findings = %+v; quer nenhum", fs)
	}
}

// TestBusyThresholdExact: exactly 0.90 of a core fires, because busy_core_fraction is "pelo menos" (at least) in R6.
func TestBusyThresholdExact(t *testing.T) {
	fs := run(t, busyLoop{}, bundle(t, spinOn(9e9)))
	if len(fs) != 1 {
		t.Fatalf("0,90 exatos: findings = %+v; quer 1 (R6 usa 'pelo menos')", fs)
	}
}

// TestBusyConfidence: the confidence of cpu.busy_loop is medium, whatever the share.
func TestBusyConfidence(t *testing.T) {
	fs := run(t, busyLoop{}, bundle(t, spinOn(9.9e9)))
	if len(fs) != 1 || fs[0].Confidence != report.ConfidenceMedium {
		t.Fatalf("findings = %+v; quer confidence medium", fs)
	}
}

// TestBusyWait: a sample of the loop that passes through a wait function (time.Sleep) is not a busy loop.
func TestBusyWait(t *testing.T) {
	waiting := smp(9.5e9, fr("main.spin", 10), analysistest.Frame{Function: "time.Sleep", File: "time.go", Line: 1}, fr("main.worker", 4))
	if fs := run(t, busyLoop{}, bundle(t, waiting)); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com espera na pilha", fs)
	}
}

// TestBusyIdle: an idle profile is not evaluated by this rule either, with the same reason as cpu.hot_path (RFC-0004 §10.1).
func TestBusyIdle(t *testing.T) {
	_, err := busyLoop{}.Detect(context.Background(), bundle(t, spinOn(5e8)), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) || err.Error() != "idle: cpu total 500ms below 1s" {
		t.Fatalf("erro = %v; quer not-evaluable com o motivo idle", err)
	}
}

// TestBusyWindow: a session with no window cannot give a fraction of a core, so Detect returns an error.
func TestBusyWindow(t *testing.T) {
	b := bundleWith(t, 0, analysistest.CPU("test", spinOn(9.5e9)))
	if _, err := (busyLoop{}).Detect(context.Background(), b, detector.DefaultThresholds()); err == nil {
		t.Fatal("janela zero: Detect não devolveu erro")
	}
}

// TestBusyConsumesHotPath is R7 (RFC-0004 §5 R7): a loop that cpu.busy_loop reports is charged to it, so cpu.hot_path, which
// runs after it in the order of Run, does not report the same samples. The set of codes is exactly cpu.busy_loop.
func TestBusyConsumesHotPath(t *testing.T) {
	b := bundle(t, spinOn(9.5e9), stdJSON(5e8))
	fs, notEval, err := detector.Run(context.Background(), []detector.Detector{hotPath{}, busyLoop{}}, b, detector.DefaultThresholds())
	if err != nil || len(notEval) != 0 {
		t.Fatalf("Run: err = %v, notEvaluated = %+v", err, notEval)
	}
	codes := map[string]int{}
	for _, f := range fs {
		codes[f.Code]++
	}
	if len(fs) != 1 || codes["cpu.busy_loop"] != 1 {
		t.Fatalf("códigos = %v (achados %d); quer só cpu.busy_loop", codes, len(fs))
	}
}

// TestBusyIdleBoundary is the boundary of the idle test: a total of exactly cpu.min_cpu_total (1 s) is evaluated and gives no
// not-evaluable error, because idle means "below" that value. The window is 10 s, so 1 s of CPU is 0.1 of a core: nothing fires.
func TestBusyIdleBoundary(t *testing.T) {
	run(t, busyLoop{}, bundle(t, spinOn(1e9)))
}

// TestBusyDepthExact is the boundary of the depth: four frames under the loop (cpu.busy_max_depth) are still shallow; TestBusyNotFires
// covers five.
func TestBusyDepthExact(t *testing.T) {
	s := smp(9.5e9, fr("main.spin", 10), fr("main.a", 1), fr("main.b", 2), fr("main.c", 3), fr("main.d", 4))
	if fs := run(t, busyLoop{}, bundle(t, s)); len(fs) != 1 {
		t.Fatalf("profundidade 4: findings = %+v; quer 1", fs)
	}
}

// TestBusyStacksExact is the boundary of the distinct stacks: exactly cpu.busy_max_stacks (3) is still constant.
func TestBusyStacksExact(t *testing.T) {
	var varied []analysistest.Sample
	for _, caller := range []string{"main.a", "main.b", "main.c"} {
		varied = append(varied, smp(3.2e9, fr("main.spin", 10), fr(caller, 1)))
	}
	if fs := run(t, busyLoop{}, bundle(t, varied...)); len(fs) != 1 {
		t.Fatalf("3 pilhas distintas: findings = %+v; quer 1", fs)
	}
}

// Mutantes equivalentes de cpu/busyloop.go (ADR-0019 item 7), registrados aqui com o motivo:
//   - 110:44 (make([]string, 0, len(x.s.Stack)-1) vira +1 ou -1 trocado): altera só a capacidade inicial da fatia; append cresce
//     sem mudar o conteúdo, então o resultado é o mesmo. O grupo tem Stack não vazia, pois entra por folha de usuário.
