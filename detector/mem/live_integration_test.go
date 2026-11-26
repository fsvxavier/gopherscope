//go:build integration

// File live_integration_test.go runs mem.leak on the live sample programs (PRJ-08 §3, third layer): the defective version gives a
// finding on its marked line, the corrected one gives none. Run it with -tags=integration.

package mem

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakmap"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakslice"
	"github.com/fsvxavier/gopherscope/report"
)

// liveThresholds lowers the bytes limit to 1 MiB, so that a sample which grows for one second is seen. The ratio and the critical
// rate keep their defaults.
func liveThresholds() detector.Thresholds {
	th := detector.DefaultThresholds()
	th["mem.leak_min_growth_bytes"] = 1 << 20
	return th
}

// runLive collects the sample name (its defective version, or the corrected one when fixed is true) and runs mem.leak on it.
func runLive(t *testing.T, name string, fixed bool) []report.Finding {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", name)
	}
	in := testprog.Collect(t, p, fixed, liveCapture)
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	fs, _, err := detector.Run(context.Background(), []detector.Detector{leak}, b, liveThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs
}

// TestLeakMapLive is T1 of RFC-0005 §9: the map that only grows gives mem.leak on the insertion line with medium confidence, and the
// version that bounds the map gives none. The subtype is not asserted: on go1.27.4 the heap stack of the insertion has only the user
// frame, so map_growth cannot be read from the profile (RFC-0005 §10.1, 2026-11-26).
func TestLeakMapLive(t *testing.T) {
	fs := runLive(t, "leakmap", false)
	e := onlyExpect(t, leakMapSrc)
	testprog.AssertFinding(t, fs, e, testprog.WithConfidence(report.ConfidenceMedium))
	testprog.AssertNoFinding(t, runLive(t, "leakmap", true), "mem.leak")
}

// TestLeakSliceLive is T2 of RFC-0005 §9: the subslice that keeps a large array gives mem.leak on the marked line, and the version
// that copies the bytes gives none.
func TestLeakSliceLive(t *testing.T) {
	fs := runLive(t, "leakslice", false)
	testprog.AssertFinding(t, fs, onlyExpect(t, leakSliceSrc))
	testprog.AssertNoFinding(t, runLive(t, "leakslice", true), "mem.leak")
}
