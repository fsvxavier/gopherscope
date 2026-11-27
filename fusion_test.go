// File fusion_test.go checks the overlap rule of the pipeline (RFC-0003 §5 R9 fusion, decision of BE-F1-015 on the PR #29 finding B1):
// a goroutine growth in an external call is io.slow_external_call; when conc.goroutine_leak sits on the same location it is dropped.

package gopherscope

import (
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

func TestFuseDropsGoroutineLeakOnIOLocation(t *testing.T) {
	loc := report.Location{Function: "main.call", Package: "main", File: "main.go", Line: 10}
	other := report.Location{Function: "main.other", Package: "main", File: "main.go", Line: 20}
	in := []report.Finding{
		{Code: "conc.goroutine_leak", Location: loc},
		{Code: "io.slow_external_call", Location: loc},
		{Code: "conc.goroutine_leak", Location: other},
		{Code: "cpu.hot_path", Location: loc},
	}
	got := fuse(in)
	if len(got) != 3 {
		t.Fatalf("fuse kept %d findings, want 3: %+v", len(got), got)
	}
	for _, f := range got {
		if f.Code == "conc.goroutine_leak" && f.Location == loc {
			t.Fatalf("conc.goroutine_leak on the io location was kept: %+v", f)
		}
	}
}

func TestFuseKeepsLeakWithoutIO(t *testing.T) {
	loc := report.Location{Function: "main.f", File: "main.go", Line: 1}
	in := []report.Finding{{Code: "conc.goroutine_leak", Location: loc}}
	if got := fuse(in); len(got) != 1 {
		t.Fatalf("fuse dropped a lone leak: %+v", got)
	}
}

func TestFuseNilAndEmpty(t *testing.T) {
	if got := fuse(nil); len(got) != 0 {
		t.Fatalf("fuse(nil) = %+v", got)
	}
}
