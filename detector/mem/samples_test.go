// File samples_test.go names the sample programs of mem.leak and the capture they are recorded and collected with (PRJ-08 §3). It
// has no build tag, so the recorded and the live tests share it.

package mem

import (
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// Repository paths of the sample programs, as Expectations reads their markers (PRJ-08 §3).
const (
	leakMapSrc   = "internal/testprog/leakmap/main.go"
	leakSliceSrc = "internal/testprog/leakslice/main.go"
	churnSrc     = "internal/testprog/churn/main.go"
	bytesConvSrc = "internal/testprog/bytesconv/main.go"
	readAllSrc   = "internal/testprog/readall/main.go"
	concatSrc    = "internal/testprog/concat/main.go"
	escapeSrc    = "internal/testprog/escape/main.go"
)

// liveCapture is the capture of the live samples: two heap portraits, the first 0,5 s in and the second at the end of a 1,5 s window.
// The window is well under the 2 s cap of the harness, so a test stays under its -timeout 30s (PRJ-08 §2).
var liveCapture = testprog.Capture{
	Kinds:   []report.Kind{report.KindHeap},
	Window:  1500 * time.Millisecond,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

// allocCapture is the capture of the allocation samples: a CPU profile and two heap portraits, the first 0,5 s in and the second at the
// end of a 1,5 s window. The rules of R2 to R5 read the delta of the pair, so the allocation of an earlier run in the same process is not
// counted, and the CPU profile gives the kind of each allocation (RFC-0005 §10.1, 2026-11-26).
var allocCapture = testprog.Capture{
	Kinds:   []report.Kind{report.KindCPU, report.KindHeap},
	Window:  1500 * time.Millisecond,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

// expectOf returns the single marker of code in the sample file src.
func expectOf(t *testing.T, src, code string) testprog.Expect {
	t.Helper()
	exps, err := testprog.Expectations(src)
	if err != nil {
		t.Fatalf("Expectations(%s): %v", src, err)
	}
	if len(exps) != 1 || exps[0].Code != code {
		t.Fatalf("%s: quer um marcador %s, veio %+v", src, code, exps)
	}
	return exps[0]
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

// allocThresholds lowers the limits of the allocation rules to the volume of a 1 s window: readall_min_bytes to 8 MiB, escape_min_objects
// to 1e5 and concat_min_objects to 1e4. The other limits keep their defaults.
func allocThresholds() detector.Thresholds {
	th := detector.DefaultThresholds()
	th["mem.readall_min_bytes"] = 8 << 20
	th["mem.escape_min_objects"] = 1e5
	th["mem.concat_min_objects"] = 1e4
	return th
}

// subtypeAt returns the subtype of the finding of code on line, and false when there is none.
func subtypeAt(fs []report.Finding, code string, line int) (string, bool) {
	for _, f := range fs {
		if f.Code == code && f.Location.Line == line {
			return f.Subtype, true
		}
	}
	return "", false
}
