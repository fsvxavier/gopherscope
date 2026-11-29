//go:build integration

// File reference_integration_test.go runs the healthy reference service live under the default thresholds (BE-F4-006;
// PRJ-01 §6). It runs with -tags=integration, one window of 2 s at a time, so that it stays under -timeout 30s.

package reference

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	_ "github.com/fsvxavier/gopherscope/detector/conc"
	_ "github.com/fsvxavier/gopherscope/detector/cpu"
	_ "github.com/fsvxavier/gopherscope/detector/ioint"
	_ "github.com/fsvxavier/gopherscope/detector/mem"
	_ "github.com/fsvxavier/gopherscope/detector/rt"
	"github.com/fsvxavier/gopherscope/internal/cpulive"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// window is the length of each live session (PRJ-08 §2).
const window = 2 * time.Second

// session runs the reference service once and returns the findings of the default detectors on it, with the rules that were not
// evaluated.
func session(t *testing.T) ([]report.Finding, []report.NotEvaluated) {
	t.Helper()
	p, ok := testprog.Get("reference")
	if !ok {
		t.Fatal("serviço de referência não registrado")
	}
	in := testprog.Collect(t, p, false, testprog.Capture{Kinds: []report.Kind{report.KindCPU, report.KindHeap, report.KindGoroutine}, Window: window})
	b := cpulive.Bundle(t, in)
	fs, ne, err := detector.Run(context.Background(), detector.Default(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs, ne
}

// TestReferenceHealthy: the reference service under a fixed load gives no problem of high or critical severity. The problems of
// medium, low and info severity are logged, so that the calibration report can list them.
func TestReferenceHealthy(t *testing.T) {
	fs, ne := session(t)
	for _, f := range fs {
		t.Logf("achado %s %s em %s:%d", f.Code, f.Severity, f.Location.File, f.Location.Line)
		if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
			t.Errorf("serviço saudável gerou %s de severidade %s", f.Code, f.Severity)
		}
	}
	for _, n := range ne {
		t.Logf("não avaliado: %s (%s)", n.Code, n.Reason)
	}
}

// TestReferenceStable: three sessions in a row give the same set of codes, so a finding that comes and goes does not pass the
// healthy check by luck (BE-F4-006 Passo 1).
func TestReferenceStable(t *testing.T) {
	var sets []map[string]bool
	for i := 0; i < 3; i++ {
		fs, _ := session(t)
		set := map[string]bool{}
		for _, f := range fs {
			set[f.Code] = true
		}
		sets = append(sets, set)
	}
	for i := 1; i < len(sets); i++ {
		if len(sets[i]) != len(sets[0]) {
			t.Fatalf("sessões diferentes: %v e %v", sets[0], sets[i])
		}
		for code := range sets[0] {
			if !sets[i][code] {
				t.Fatalf("o código %s sumiu na sessão %d", code, i+1)
			}
		}
	}
}
