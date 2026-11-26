// File samples_test.go names the sample programs of mem.leak and the capture they are recorded and collected with (PRJ-08 §3). It
// has no build tag, so the recorded and the live tests share it.

package mem

import (
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// Repository paths of the sample programs, as Expectations reads their markers (PRJ-08 §3).
const (
	leakMapSrc   = "internal/testprog/leakmap/main.go"
	leakSliceSrc = "internal/testprog/leakslice/main.go"
)

// liveCapture is the capture of the live samples: two heap portraits, the first 0,5 s in and the second at the end of a 1,5 s window.
// The window is well under the 2 s cap of the harness, so a test stays under its -timeout 30s (PRJ-08 §2).
var liveCapture = testprog.Capture{
	Kinds:   []report.Kind{report.KindHeap},
	Window:  1500 * time.Millisecond,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

// onlyExpect returns the single mem.leak marker of the sample file src.
func onlyExpect(t *testing.T, src string) testprog.Expect {
	t.Helper()
	exps, err := testprog.Expectations(src)
	if err != nil {
		t.Fatalf("Expectations(%s): %v", src, err)
	}
	if len(exps) != 1 || exps[0].Code != "mem.leak" {
		t.Fatalf("%s: quer um marcador mem.leak, veio %+v", src, exps)
	}
	return exps[0]
}
