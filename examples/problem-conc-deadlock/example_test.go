// File example_test.go holds the invariants of problem-conc-deadlock (RFC-0016 §5 R4, §9 T3) and runs the commands of its README (R6).

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestFixedClean checks the corrected version in this process. The defect does not run here (TestProblemFound runs it in a child), so the
// goroutine dump of the library has no blocked goroutine of the defect in any order of the tests. The corrected version gives no
// conc.deadlock in this file, and no finding of high or critical severity (RFC-0016 §9 T3, §10.1 2026-11-27 item 3).
func TestFixedClean(t *testing.T) {
	r, err := scenario(true, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	// The test binary has one goroutine of its own, main.main, blocked on a channel for the whole test. The rule counts it as the only
	// stuck goroutine, so a finding of the test harness (_testmain.go) appears here and not in the program, where main.main runs. The
	// check reads the findings of this file (main.go) only; the report of -fixed (output-fixed/) is the program's, and it has none.
	for _, f := range got.Findings {
		if f.Location.File != "main.go" {
			continue
		}
		if f.Code == "conc.deadlock" {
			t.Fatalf("conc.deadlock in main.go with -fixed: %+v", f)
		}
		if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
			t.Fatalf("high or critical finding in main.go with -fixed: %s", f.Code)
		}
	}
}

// TestProblemFound proves that the defect gives conc.deadlock in wait, in this file. The defect runs in a child process (TestDefectChild,
// the test binary itself), because its goroutines stay blocked until the process ends: in this process they would show in
// TestFixedClean under any other order (-count, -shuffle).
func TestProblemFound(t *testing.T) {
	out := filepath.Join(t.TempDir(), "report.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestDefectChild$")
	cmd.Env = append(os.Environ(), "GS_DEFECT_CHILD="+out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("defect child: %v\n%s", err, b)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if !exampletest.HasFinding(got, "conc.deadlock", "wait", "main.go") {
		t.Fatalf("conc.deadlock in wait not found; findings = %d", len(got.Findings))
	}
}

// TestDefectChild runs the defect and writes its report to the file named by GS_DEFECT_CHILD. It only runs as the child of
// TestProblemFound, and the child exits with its goroutines blocked.
func TestDefectChild(t *testing.T) {
	out := os.Getenv("GS_DEFECT_CHILD")
	if out == "" {
		t.Skip("runs only as the child of TestProblemFound")
	}
	r, err := scenario(false, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
