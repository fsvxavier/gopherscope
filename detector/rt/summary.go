// File summary.go holds what the three rules of detector/rt share: the note of a trace read in part (RFC-0008 §5 R4) and the
// place of a user frame of the trace (RFC-0008 §5 R3). Both are read from the summary only, never from the events.

package rt

import (
	"fmt"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// partialNote says that the trace was read only in part, so the evidence is a lower bound (RFC-0008 §5 R4). It is empty when the
// read was whole.
func partialNote(s *tracex.Summary) string {
	if !s.Partial {
		return ""
	}
	return fmt.Sprintf("trace lido em parte: %s", s.Warning)
}

// userFrame returns the first frame of stack whose function is user code under user, and false when there is none. The stack is
// innermost first, as tracex copies it.
func userFrame(stack []tracex.Frame, user func(string) bool) (tracex.Frame, bool) {
	for _, f := range stack {
		if user(f.Function) {
			return f, true
		}
	}
	return tracex.Frame{}, false
}

// location turns a frame of the trace into the Location of the report (DER-02 §4).
func location(f tracex.Frame) report.Location {
	return report.Location{Function: f.Function, Package: analysis.PackageOf(f.Function), File: f.File, Line: f.Line}
}

// anyFrame reports whether some frame of stack is code of the program under program (not the runtime's own goroutines).
func anyFrame(stack []tracex.Frame, program func(string) bool) bool {
	for _, f := range stack {
		if program(f.Function) {
			return true
		}
	}
	return false
}

// originProgram returns the test that a function is code of the program and not of the runtime (RFC-0003 §5 R2).
func originProgram(b *analysis.Bundle) func(string) bool {
	return func(fn string) bool { return b.Origin(fn) != report.OriginRuntime }
}

// originUser returns the test that a function belongs to the user code of b: the origin of RFC-0003 §5 R2.
func originUser(b *analysis.Bundle) func(string) bool {
	return func(fn string) bool { return b.Origin(fn) == report.OriginUser }
}
