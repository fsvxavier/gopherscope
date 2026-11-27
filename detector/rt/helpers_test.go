// File helpers_test.go holds the helpers that the recorded and the live tests of detector/rt share: the findings of one code and the
// marked line of a sample. It has no build tag, so both kinds of test see it.

package rt

import (
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/oversub"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/serial"
	"github.com/fsvxavier/gopherscope/report"
)

// codeFindings returns the findings of code among fs.
func codeFindings(fs []report.Finding, code string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

// markLine returns the line of the marker for code in the sample file, which the test expects the finding to name.
func markLine(t *testing.T, name, code string) (string, int) {
	t.Helper()
	p, _ := testprog.Get(name)
	marks, err := testprog.Expectations(p.Source)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range marks {
		if m.Code == code {
			return m.File, m.Line
		}
	}
	t.Fatalf("sem marcação %s em %s", code, p.Source)
	return "", 0
}

// emptyBundle returns a Bundle with no profile at all, so that a rule finds no trace in it.
func emptyBundle(t *testing.T) *analysis.Bundle {
	t.Helper()
	b, err := analysis.Load(nil, analysis.Meta{}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}
