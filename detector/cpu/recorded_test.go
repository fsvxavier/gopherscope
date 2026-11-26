// File recorded_test.go runs the cpu rules on the profiles recorded by make record for each Go version (RFC-0004 §9 T9;
// PRJ-08 §3). The recorded window is the one of tools/record, two seconds.

package cpu

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// recordedWindow is the window of the recorded profiles of hotpath and of the category samples, as tools/record writes them (its
// plan is in tools/record/main.go).
const recordedWindow = 2 * time.Second

// recordedHotPath loads the recorded cpu profile of hotpath for goVersion and returns the cpu.hot_path findings of its session.
func recordedHotPath(t *testing.T, goVersion string) []report.Finding {
	t.Helper()
	return run(t, hotPath{}, recordedBundle(t, "hotpath", goVersion, recordedWindow))
}

// recordedBundle loads the recorded cpu profile of prog for goVersion as a session of the given window.
func recordedBundle(t *testing.T, prog, goVersion string, window time.Duration) *analysis.Bundle {
	t.Helper()
	in := testprog.LoadRecorded(t, prog, report.KindCPU, goVersion)
	meta := analysis.Meta{GoVersion: goVersion, Uptime: time.Hour, Window: window}
	b, err := analysis.Load([]analysis.Input{in}, meta, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("analysis.Load %s: %v", goVersion, err)
	}
	return b
}

// TestRecorded is T9 for hotpath: the Go 1.26 and the Go 1.27 profiles give the same finding, at the same function and line.
func TestRecorded(t *testing.T) {
	v126 := recordedHotPath(t, "go1.26")
	v127 := recordedHotPath(t, "go1.27")
	if len(v126) != 1 || len(v127) != 1 {
		t.Fatalf("findings go1.26 = %d, go1.27 = %d; quer 1 em cada", len(v126), len(v127))
	}
	// Each sample proves one code only: the hotpath profile gives no cpu.busy_loop (RFC-0004 §5 R7).
	for _, goVersion := range []string{"go1.26", "go1.27"} {
		if fs := run(t, busyLoop{}, recordedBundle(t, "hotpath", goVersion, recordedWindow)); len(fs) != 0 {
			t.Fatalf("%s: cpu.busy_loop em hotpath = %+v; quer nenhum", goVersion, fs)
		}
	}
	a, b := v126[0].Location, v127[0].Location
	if a.Function != b.Function || a.Line != b.Line || a.File != b.File {
		t.Fatalf("go1.26 em %s:%d, go1.27 em %s:%d", a.File, a.Line, b.File, b.Line)
	}
}

// TestRecordedBusyLoop is T9 for busyloop: the recorded profile of Go 1.26 and of Go 1.27 give the same cpu.busy_loop finding,
// at the same function and line, over the two-second window of tools/record.
func TestRecordedBusyLoop(t *testing.T) {
	var got [][]report.Finding
	for _, goVersion := range []string{"go1.26", "go1.27"} {
		b := recordedBundle(t, "busyloop", goVersion, 2*time.Second)
		got = append(got, run(t, busyLoop{}, b))
	}
	if len(got[0]) != 1 || len(got[1]) != 1 {
		t.Fatalf("findings go1.26 = %d, go1.27 = %d; quer 1 em cada", len(got[0]), len(got[1]))
	}
	a, b := got[0][0].Location, got[1][0].Location
	if a.Function != b.Function || a.Line != b.Line || a.File != b.File {
		t.Fatalf("go1.26 em %s:%d, go1.27 em %s:%d", a.File, a.Line, b.File, b.Line)
	}
}

// TestRecordedCategories is T9 for the category samples: the Go 1.26 and the Go 1.27 profiles of jsonheavy, regexloop and logspam give
// the same finding, of the category they plant, at the same function and line, and no other code (RFC-0004 §5 R7).
func TestRecordedCategories(t *testing.T) {
	cases := []struct{ prog, code string }{
		{"jsonheavy", "cpu.serialization"},
		{"regexloop", "cpu.regex_compile"},
		{"logspam", "cpu.logging"},
	}
	for _, c := range cases {
		var got [][]report.Finding
		for _, goVersion := range []string{"go1.26", "go1.27"} {
			b := recordedBundle(t, c.prog, goVersion, recordedWindow)
			fs, _, err := detector.Run(context.Background(), recordedRules(), b, detector.DefaultThresholds())
			if err != nil {
				t.Fatalf("%s %s: Run: %v", c.prog, goVersion, err)
			}
			got = append(got, fs)
		}
		if len(got[0]) != 1 || len(got[1]) != 1 {
			t.Fatalf("%s: findings go1.26 = %+v, go1.27 = %+v; quer 1 em cada", c.prog, got[0], got[1])
		}
		a, b := got[0][0], got[1][0]
		if a.Code != c.code || b.Code != c.code || a.Location.Function != b.Location.Function || a.Location.Line != b.Location.Line {
			t.Fatalf("%s: go1.26 %s em %s:%d, go1.27 %s em %s:%d; quer %s nos dois", c.prog,
				a.Code, a.Location.Function, a.Location.Line, b.Code, b.Location.Function, b.Location.Line, c.code)
		}
	}
}

// recordedRules are the rules of one session, as Run gives them to the live tests.
func recordedRules() []detector.Detector {
	return []detector.Detector{hotPath{}, busyLoop{}, categoryRule{serialization}, categoryRule{regexCompile}, categoryRule{logging}}
}
