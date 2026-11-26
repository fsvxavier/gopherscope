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
	_ "github.com/fsvxavier/gopherscope/internal/testprog/bytesconv"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/churn"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/concat"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/escape"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakmap"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakslice"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/readall"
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

// runAllLive collects the sample name (its corrected version when fixed is true) and runs the four allocation rules on it, so that a
// finding of another of these codes would show up.
func runAllLive(t *testing.T, name string, fixed bool) []report.Finding {
	t.Helper()
	p, ok := testprog.Get(name)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", name)
	}
	in := testprog.Collect(t, p, fixed, allocCapture)
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	rules := []detector.Detector{churn, concat, readall, escape}
	fs, _, err := detector.Run(context.Background(), rules, b, allocThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs
}

// assertOnlyCode fails the test for each finding whose code is not code: the sample of one defect must not show another (PRJ-08 §3).
func assertOnlyCode(t *testing.T, fs []report.Finding, code string) {
	t.Helper()
	for _, f := range fs {
		if f.Code != code {
			t.Errorf("código %s não esperado em %s:%d", f.Code, f.Location.File, f.Location.Line)
		}
	}
}

// TestChurnLive is T3 of RFC-0005 §9: the growslice of the defective version gives mem.alloc_churn with the growslice subtype on the
// marked line, and the buffer allocated once gives none.
func TestChurnLive(t *testing.T) {
	fs := runAllLive(t, "churn", false)
	e := expectOf(t, churnSrc, "mem.alloc_churn")
	testprog.AssertFinding(t, fs, e)
	if sub, _ := subtypeAt(fs, e.Code, e.Line); sub != "growslice" {
		t.Errorf("subtipo = %q, quer growslice", sub)
	}
	assertOnlyCode(t, fs, "mem.alloc_churn")
	testprog.AssertNoFinding(t, runAllLive(t, "churn", true), "mem.alloc_churn")
}

// TestBytesConvLive is T4 of RFC-0005 §9: the conversion of the defective version gives mem.alloc_churn with the bytes_string_conv
// subtype, and the comparison in place gives none.
func TestBytesConvLive(t *testing.T) {
	fs := runAllLive(t, "bytesconv", false)
	e := expectOf(t, bytesConvSrc, "mem.alloc_churn")
	testprog.AssertFinding(t, fs, e)
	if sub, _ := subtypeAt(fs, e.Code, e.Line); sub != "bytes_string_conv" {
		t.Errorf("subtipo = %q, quer bytes_string_conv", sub)
	}
	assertOnlyCode(t, fs, "mem.alloc_churn")
	testprog.AssertNoFinding(t, runAllLive(t, "bytesconv", true), "mem.alloc_churn")
}

// TestReadAllLive is T5 of RFC-0005 §9: the io.ReadAll of the defective version gives mem.read_all on the marked line, and the streamed
// copy gives none.
func TestReadAllLive(t *testing.T) {
	fs := runAllLive(t, "readall", false)
	testprog.AssertFinding(t, fs, expectOf(t, readAllSrc, "mem.read_all"))
	assertOnlyCode(t, fs, "mem.read_all")
	testprog.AssertNoFinding(t, runAllLive(t, "readall", true), "mem.read_all")
}

// TestConcatLive is T6 of RFC-0005 §9: the += of the defective version gives mem.string_concat on the marked line, and the
// strings.Builder gives none.
func TestConcatLive(t *testing.T) {
	fs := runAllLive(t, "concat", false)
	testprog.AssertFinding(t, fs, expectOf(t, concatSrc, "mem.string_concat"))
	assertOnlyCode(t, fs, "mem.string_concat")
	testprog.AssertNoFinding(t, runAllLive(t, "concat", true), "mem.string_concat")
}

// TestEscapeLive is T7 of RFC-0005 §9: the pointer of the defective version gives mem.heap_escape on the marked line with confidence low,
// and its evidence names the build command of the package; the value version gives none.
func TestEscapeLive(t *testing.T) {
	fs := runAllLive(t, "escape", false)
	e := expectOf(t, escapeSrc, "mem.heap_escape")
	testprog.AssertFinding(t, fs, e, testprog.WithConfidence(report.ConfidenceLow))
	assertOnlyCode(t, fs, "mem.heap_escape")
	var note string
	for _, f := range fs {
		if f.Code == e.Code && f.Location.Line == e.Line {
			for _, ev := range f.Evidence {
				if ev.Note != "" {
					note = ev.Note
				}
			}
		}
	}
	if want := "go build -gcflags='-m' ./internal/testprog/escape"; note != want {
		t.Errorf("comando da evidência = %q, quer %q", note, want)
	}
	testprog.AssertNoFinding(t, runAllLive(t, "escape", true), "mem.heap_escape")
}
