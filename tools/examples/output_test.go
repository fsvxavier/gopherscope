// File output_test.go checks that no recorded folder of an example (output/ and output-fixed/, RFC-0016 §5 R5, ADR-0024) names the
// machine that recorded it. The page of each report is checked in the test of its example (exampletest.CheckRecorded).

package examples

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// TestOutputNamesNoMachine fails when a file of an output folder contains the host name of the machine that recorded it (ADR-0011,
// RFC-0016 §7). The examples of servers used to write it into the Instance of the page.
func TestOutputNamesNoMachine(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if host == "" {
		t.Skip("the machine has no host name")
	}
	for _, name := range []string{"output", "output-fixed"} {
		dirs, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range dirs {
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				data, err := os.ReadFile(filepath.Join(dir, e.Name()))
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(strings.ToLower(string(data)), strings.ToLower(host)) {
					t.Errorf("%s names the host of the machine that recorded it", filepath.Join(dir, e.Name()))
				}
			}
		}
	}
}

// TestRecordedRunSessionFilled fails when a recorded report of a live session (a Run, so with a recipe) has no main module or no steps:
// the sessions of the examples were recorded before Run filled them, and this keeps that drift from coming back silently (RFC-0016 §5 R5,
// DER-02 §2). An offline analysis has no recipe and is not checked.
func TestRecordedRunSessionFilled(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", "output*", "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no recorded report.json under examples/")
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		r, err := report.Decode(raw)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if r.Session.Recipe == "" {
			continue
		}
		if r.Session.MainModule == "" {
			t.Errorf("%s: the recorded session of a Run has no main_module", f)
		}
		if len(r.Session.Steps) == 0 {
			t.Errorf("%s: the recorded session of a Run has no steps", f)
		}
	}
}
