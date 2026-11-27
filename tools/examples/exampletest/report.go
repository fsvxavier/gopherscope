// File report.go normalizes, records and checks the report of an example (RFC-0016 §5 R4 and R5).

package exampletest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// fixedInstant is the instant that replaces the session times of a recorded report, so that a regenerated output/ changes only when the
// measures change (RFC-0016 §5 R5).
var fixedInstant = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Normalize writes the fixed values of RFC-0016 §5 R5 into the session of r: the ID, the instants, the instance and the durations, so that
// a recorded report differs from the previous one only by its measures. The versions of Go and the CPU counts stay as measured.
func Normalize(r *report.Report) {
	s := &r.Session
	s.ID = "example"
	s.StartedAt = fixedInstant
	s.FinishedAt = fixedInstant
	s.UptimeNS = 0
	s.Instance = "example"
	for i := range s.Steps {
		s.Steps[i].DurationNS = 0
		s.Steps[i].Bytes = 0
	}
}

// Record normalizes r and writes it as report.json and report.html into dir, creating dir when it does not exist. The page is rendered
// from the JSON just written, decoded again, so the two files cannot drift apart (RFC-0016 §5 R5).
func Record(dir string, r *report.Report) error {
	Normalize(r)
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("exampletest: record: %w", err)
	}
	back, err := report.Decode(data)
	if err != nil {
		return fmt.Errorf("exampletest: record: %w", err)
	}
	page, err := RenderHTML(back)
	if err != nil {
		return fmt.Errorf("exampletest: record: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("exampletest: record: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("exampletest: record: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.html"), page, 0o644); err != nil {
		return fmt.Errorf("exampletest: record: %w", err)
	}
	return nil
}

// RenderHTML returns the report page of r as the examples record it: the page of render/html in en-US, without a base path, so that the
// page of a recorded report does not depend on the route that served it (RFC-0016 §5 R5, §10.1).
func RenderHTML(r *report.Report) ([]byte, error) {
	var buf bytes.Buffer
	if err := html.Render(&buf, r, html.Options{Lang: "en-US"}); err != nil {
		return nil, fmt.Errorf("exampletest: render html: %w", err)
	}
	return buf.Bytes(), nil
}

// CheckRecorded fails t when a recorded folder of dir (output/ and output-fixed/) has a report.json with no report.html, or a report.html
// that is not the page of its report.json. The page lists the dependencies of the binary that renders it, so the check runs in the test
// binary of the example, the one that records it (RFC-0016 §5 R5, §10.1).
func CheckRecorded(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"output", "output-fixed"} {
		folder := filepath.Join(dir, name)
		raw, err := os.ReadFile(filepath.Join(folder, "report.json"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(filepath.Join(folder, "report.html"))
		if err != nil {
			t.Errorf("%s: report.html missing: %v", folder, err)
			continue
		}
		r, err := report.Decode(raw)
		if err != nil {
			t.Errorf("%s: %v", folder, err)
			continue
		}
		want, err := RenderHTML(r)
		if err != nil {
			t.Errorf("%s: %v", folder, err)
			continue
		}
		if !bytes.Equal(page, want) {
			t.Errorf("%s: report.html differs from the page of report.json; record it again with make examples-record", folder)
		}
	}
}

// Decode reads data as a report and validates it (DER-02, RFC-0016 §9 T3 a). It fails the test when the report is not valid.
func Decode(t *testing.T, data []byte) *report.Report {
	t.Helper()
	r, err := report.Decode(data)
	if err != nil {
		t.Fatalf("report.Decode: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report.Validate: %v", err)
	}
	return r
}

// HasFinding reports whether r has a finding with the code, whose location function ends in ".<function>" and whose file ends in file
// (RFC-0016 §5 R4 b). The suffixes keep the check independent of the module path that go run or go test gives the package.
func HasFinding(r *report.Report, code, function, file string) bool {
	for _, f := range r.Findings {
		if f.Code == code && strings.HasSuffix(f.Location.Function, "."+function) && strings.HasSuffix(f.Location.File, file) {
			return true
		}
	}
	return false
}

// CountCode returns the number of findings of r with the code, whatever their location.
func CountCode(r *report.Report, code string) int {
	n := 0
	for _, f := range r.Findings {
		if f.Code == code {
			n++
		}
	}
	return n
}

// FindingsIn returns the number of findings of r with the code whose file ends in file (RFC-0016 §9 T3 b, for the corrected version).
func FindingsIn(r *report.Report, code, file string) int {
	n := 0
	for _, f := range r.Findings {
		if f.Code == code && strings.HasSuffix(f.Location.File, file) {
			n++
		}
	}
	return n
}

// Where returns the place of a finding for the output of an example: "<function> <file>:<line>". A finding with no file is process-wide
// (cpu.gc_pressure, RFC-0004 §5 R4 and §10.1), and its place is "(process)".
func Where(f report.Finding) string {
	if f.Location.File == "" {
		return "(process)"
	}
	return fmt.Sprintf("%s %s:%d", f.Location.Function, filepath.Base(f.Location.File), f.Location.Line)
}
