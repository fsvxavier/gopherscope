// File summary_test.go checks the summary of the report: the counts are keyed by severity, and MaxSeverity is the highest one
// (DER-02 §1, Summary).

package gopherscope

import (
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

func TestSummarizeBySeverity(t *testing.T) {
	fs := []report.Finding{
		{Code: "cpu.hot_path", Severity: report.SeverityHigh},
		{Code: "mem.leak", Severity: report.SeverityCritical},
		{Code: "io.n_plus_one", Severity: report.SeverityHigh},
	}
	sum := summarize(fs)
	if sum.Counts[string(report.SeverityHigh)] != 2 || sum.Counts[string(report.SeverityCritical)] != 1 || len(sum.Counts) != 2 {
		t.Fatalf("counts = %v, want high 2 and critical 1", sum.Counts)
	}
	if sum.MaxSeverity != report.SeverityCritical {
		t.Fatalf("max severity = %q, want critical", sum.MaxSeverity)
	}
	if empty := summarize(nil); empty.MaxSeverity != "" || len(empty.Counts) != 0 {
		t.Fatalf("summary of nothing = %+v", empty)
	}
}
