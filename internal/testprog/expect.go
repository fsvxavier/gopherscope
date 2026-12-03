// File expect.go reads the // gopherscope:expect markers of a sample file and checks the findings of a run against them (PRJ-08 §3).

package testprog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// marker is the comment that tags the line a finding must point to: the code follows it on the same line.
const marker = "// gopherscope:expect "

// Expect is one marked line of a sample: the finding code it must produce, and the file and line of the marker (PRJ-08 §3).
type Expect struct {
	Code string
	File string
	Line int
}

// Expectations reads the markers of the sample file at path, relative to the module root, and returns one Expect per marker in line
// order. A marker without a code is an error. Example: a marker on line 27 of internal/testprog/hotpath/main.go gives Line 27.
func Expectations(path string) ([]Expect, error) {
	root, err := moduleRoot()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return nil, err
	}
	return parseExpectations(path, string(data))
}

// parseExpectations returns the markers of text, which is the content of file. The file name is only copied into each Expect,
// so the parser can run on text alone.
func parseExpectations(file, text string) ([]Expect, error) {
	var out []Expect
	for i, line := range strings.Split(text, "\n") {
		_, code, found := strings.Cut(line, marker)
		if !found {
			continue
		}
		code = strings.TrimSpace(code)
		if code == "" {
			return nil, fmt.Errorf("%s: marcação sem código na linha %d", file, i+1)
		}
		out = append(out, Expect{Code: code, File: file, Line: i + 1})
	}
	return out, nil
}

// FindingOption narrows the finding that AssertFinding looks for. Build one with WithSeverity or WithConfidence.
type FindingOption func(*findingWant)

// findingWant holds the severity and confidence that a finding must have. An empty field is not checked.
type findingWant struct {
	severity   report.Severity
	confidence report.Confidence
}

// WithSeverity makes AssertFinding also require the finding to have severity s (BE-F1-011 checks the severity of each rule).
func WithSeverity(s report.Severity) FindingOption {
	return func(w *findingWant) { w.severity = s }
}

// WithConfidence makes AssertFinding also require the finding to have confidence c.
func WithConfidence(c report.Confidence) FindingOption {
	return func(w *findingWant) { w.confidence = c }
}

// matches reports whether f has the code, file and line of e, and the severity and confidence that w asks for.
func (w findingWant) matches(f report.Finding, e Expect) bool {
	return f.Code == e.Code && f.Location.File == e.File && f.Location.Line == e.Line &&
		(w.severity == "" || f.Severity == w.severity) &&
		(w.confidence == "" || f.Confidence == w.confidence)
}

// describe names the severity and confidence that w asks for, for the failure message.
func (w findingWant) describe() string {
	var parts []string
	if w.severity != "" {
		parts = append(parts, "severidade "+string(w.severity))
	}
	if w.confidence != "" {
		parts = append(parts, "confiança "+string(w.confidence))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// AssertFinding fails the test with t.Errorf when no finding matches e and the options. Without options the code, file and line
// must match; WithSeverity and WithConfidence add the other two checks. The message shows the expected location and the findings
// found for that code, with their severity and confidence.
func AssertFinding(t testing.TB, fs []report.Finding, e Expect, opts ...FindingOption) {
	t.Helper()
	var want findingWant
	for _, o := range opts {
		o(&want)
	}
	for _, f := range fs {
		if want.matches(f, e) {
			return
		}
	}
	t.Errorf("esperado %s em %s:%d%s; obtido %s", e.Code, e.File, e.Line, want.describe(), locations(fs, e.Code))
}

// AssertNoFinding fails the test with t.Errorf for each finding that has the code. It is the check of the corrected version (PRJ-08 §3).
func AssertNoFinding(t testing.TB, fs []report.Finding, code string) {
	t.Helper()
	for _, f := range fs {
		if f.Code == code {
			t.Errorf("não esperado %s em %s:%d", code, f.Location.File, f.Location.Line)
		}
	}
}

// locations lists the file and line of each finding with the code, or says that there is none.
func locations(fs []report.Finding, code string) string {
	var parts []string
	for _, f := range fs {
		if f.Code == code {
			parts = append(parts, fmt.Sprintf("%s:%d [%s, %s]", f.Location.File, f.Location.Line, f.Severity, f.Confidence))
		}
	}
	if len(parts) == 0 {
		return "nenhum achado com esse código"
	}
	return strings.Join(parts, ", ")
}
