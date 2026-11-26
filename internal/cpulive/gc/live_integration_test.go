//go:build integration

// File live_integration_test.go runs the gcpressure sample live with cpu and allocs (RFC-0004 §9 T4; PRJ-08 §3). It runs with
// -tags=integration.

package gc

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/cpulive"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcpressure"
	"github.com/fsvxavier/gopherscope/report"
)

// TestGCPressureLive is T4: the allocation loop of the gcpressure sample gives cpu.gc_pressure, and its first allocator names the marked
// line; the corrected sample gives no cpu.gc_pressure. The finding has no primary location (RFC-0004 §5 R4), so the mark is checked in the
// allocator evidence, not in Location.
func TestGCPressureLive(t *testing.T) {
	p, ok := testprog.Get("gcpressure")
	if !ok {
		t.Fatal("cobaia gcpressure não registrado")
	}
	marks, err := testprog.Expectations(p.Source)
	if err != nil {
		t.Fatal(err)
	}
	capture := testprog.Capture{Kinds: []report.Kind{report.KindCPU, report.KindAllocs}, Window: cpulive.Window}

	defective, _, err := detector.Run(context.Background(), detector.Default(), cpulive.Bundle(t, testprog.Collect(t, p, false, capture)), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var gc []report.Finding
	for _, f := range defective {
		if f.Code == "cpu.gc_pressure" {
			gc = append(gc, f)
		}
	}
	if len(gc) != 1 {
		t.Fatalf("cpu.gc_pressure = %d achados; quer 1", len(gc))
	}
	var want testprog.Expect
	for _, e := range marks {
		if e.Code == "cpu.gc_pressure" {
			want = e
		}
	}
	first := evidenceFirst(gc[0], "allocator")
	if first == nil {
		t.Fatal("sem evidência allocator")
	}
	file, line := splitNote(first.Note)
	inFile := file == want.File || strings.HasSuffix(file, "/"+want.File)
	if !inFile || line != strconv.Itoa(want.Line) {
		t.Fatalf("primeiro alocador em %s:%s; quer %s:%d", file, line, want.File, want.Line)
	}

	fixed, _, err := detector.Run(context.Background(), detector.Default(), cpulive.Bundle(t, testprog.Collect(t, p, true, capture)), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	testprog.AssertNoFinding(t, fixed, "cpu.gc_pressure")
}

// evidenceFirst returns the first evidence of f with the metric, or nil.
func evidenceFirst(f report.Finding, metric string) *report.Evidence {
	for i := range f.Evidence {
		if f.Evidence[i].Metric == metric {
			return &f.Evidence[i]
		}
	}
	return nil
}

// splitNote returns the file and the line at the end of an allocator note, which reads "function file:line".
func splitNote(note string) (file, line string) {
	last := note[strings.LastIndex(note, " ")+1:]
	i := strings.LastIndex(last, ":")
	return filepath.ToSlash(last[:i]), last[i+1:]
}
