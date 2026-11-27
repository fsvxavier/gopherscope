// File report_test.go checks the normalization, the recording and the finding lookup of exampletest.

package exampletest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// TestNormalizeFixesSessionFields proves that the ID, the instants, the instance and the durations take the fixed values, and that the
// measured Go version stays.
func TestNormalizeFixesSessionFields(t *testing.T) {
	r := &report.Report{Session: report.Session{ID: "abc", Instance: "host pid 1", GoVersion: "go1.27", UptimeNS: 9,
		Steps: []report.Step{{DurationNS: 5, Bytes: 6}}}}
	Normalize(r)
	s := r.Session
	if s.ID != "example" || s.Instance != "example" || s.UptimeNS != 0 || s.GoVersion != "go1.27" {
		t.Fatalf("session = %+v", s)
	}
	if !s.StartedAt.Equal(fixedInstant) || !s.FinishedAt.Equal(fixedInstant) || s.Steps[0].DurationNS != 0 || s.Steps[0].Bytes != 0 {
		t.Fatalf("instants or steps not fixed: %+v", s)
	}
}

// TestRecordWritesReportJSON proves that Record creates the directory and writes a report.json that decodes back.
func TestRecordWritesReportJSON(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "output")
	if err := Record(dir, &report.Report{SchemaVersion: report.SchemaVersion, Session: report.Session{State: report.StateDone, Trigger: report.TriggerManual}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var back report.Report
	if err := json.Unmarshal(data, &back); err != nil || back.Session.ID != "example" {
		t.Fatalf("report.json = %s (err %v)", data, err)
	}
}

// TestRecordFailsOnFileDirectory proves that Record fails when dir cannot be created because a file is in its place.
func TestRecordFailsOnFileDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Record(filepath.Join(file, "output"), &report.Report{}); err == nil {
		t.Fatal("Record accepted a path under a file")
	}
}

// TestHasFindingSuffixes proves the lookup: the code, the function suffix and the file suffix must all match, and the function suffix
// must be dot-bounded.
func TestHasFindingSuffixes(t *testing.T) {
	r := &report.Report{Findings: []report.Finding{{Code: "cpu.hot_path", Location: report.Location{Function: "example.com/x/p.Hot", File: "/a/x/main.go"}}}}
	if !HasFinding(r, "cpu.hot_path", "Hot", "x/main.go") {
		t.Error("HasFinding missed a matching finding")
	}
	if HasFinding(r, "cpu.hot_path", "ot", "x/main.go") {
		t.Error("HasFinding matched a function suffix that is not dot-bounded")
	}
	if HasFinding(r, "mem.leak", "Hot", "x/main.go") || CountCode(r, "cpu.hot_path") != 1 || CountCode(r, "mem.leak") != 0 {
		t.Error("HasFinding or CountCode counted a finding of another code")
	}
}

// TestWhere proves the place text of a finding: function, base name of the file and line, or "(process)" when there is no file.
func TestWhere(t *testing.T) {
	f := report.Finding{Location: report.Location{Function: "main.f", File: "/a/b/main.go", Line: 7}}
	if got := Where(f); got != "main.f main.go:7" {
		t.Fatalf("Where = %q", got)
	}
	if got := Where(report.Finding{}); got != "(process)" {
		t.Fatalf("Where of a finding with no file = %q", got)
	}
}
