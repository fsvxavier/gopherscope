// File recorded_test.go runs the three rules over the traces recorded by tools/record (make record) for Go 1.26 and Go 1.27: each sample
// gives its finding, and its corrected version gives none (RFC-0008 §9 T3 to T5; PRJ-08 §3). The fixtures hold no absolute path, because
// the recorder is built with -trimpath.

package rt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// recordedVersions are the directories of the fixtures, one per Go version the traces were recorded with.
var recordedVersions = []string{"go1.26", "go1.27"}

// recordedBundle loads the recorded trace file of version ver, named name, as a session with this module as its main module.
func recordedBundle(t *testing.T, ver, name string) *analysis.Bundle {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "recorded", ver, name))
	if err != nil {
		t.Fatal(err)
	}
	b, err := analysis.Load([]analysis.Input{{Kind: report.KindTrace, Name: "trace", Data: data}}, analysis.Meta{GOMAXPROCS: 8},
		analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestRecorded checks each rule over the recorded traces of both versions: the sample fires its rule, located on its marked line
// when the rule names one, and the corrected sample does not.
func TestRecorded(t *testing.T) {
	cases := []struct {
		prog, code string
		locate     bool
	}{
		{"serial", "conc.low_parallelism", true},
		{"gcheavy", "rt.gc_latency", false},
		{"oversub", "rt.sched_latency", false},
	}
	for _, ver := range recordedVersions {
		for _, c := range cases {
			t.Run(ver+"/"+c.prog, func(t *testing.T) {
				defective, _, err := detector.Run(t.Context(), detector.Default(), recordedBundle(t, ver, c.prog+".trace"), detector.DefaultThresholds())
				if err != nil {
					t.Fatal(err)
				}
				got := codeFindings(defective, c.code)
				if len(got) != 1 {
					t.Fatalf("%s = %d achados; quer 1", c.code, len(got))
				}
				if c.locate {
					file, line := markLine(t, c.prog, c.code)
					if !strings.HasSuffix(got[0].Location.File, file) || got[0].Location.Line != line {
						t.Fatalf("location %s:%d; quer %s:%d", got[0].Location.File, got[0].Location.Line, file, line)
					}
				}
				fixed, notEval, err := detector.Run(t.Context(), detector.Default(), recordedBundle(t, ver, c.prog+"-fixed.trace"), detector.DefaultThresholds())
				if err != nil {
					t.Fatal(err)
				}
				// The corrected sample must be judged, not skipped: a rule left out of the findings by not_evaluated proves nothing (BE-F5-014).
				for _, n := range notEval {
					if n.Code == c.code {
						t.Fatalf("%s not evaluated on the corrected sample: %s", c.code, n.Reason)
					}
				}
				testprog.AssertNoFinding(t, fixed, c.code)
			})
		}
	}
}
