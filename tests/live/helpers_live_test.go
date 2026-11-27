//go:build live

// File helpers_live_test.go holds the helpers of the live cases: the collection of a sample with a database or a server, the two I/O
// rules on its inputs, and the marker of the defective line. They follow internal/iolive, which the live module cannot import without the
// integration tag (ADR-0022 item 11).

package live

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	_ "github.com/fsvxavier/gopherscope/detector/ioint"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// window is the window of each live collection (PRJ-08 §2: at most 2 s).
const window = 2 * time.Second

// goroutineCapture takes the goroutine profile and its dump over window, which the two I/O rules over threads read.
var goroutineCapture = testprog.Capture{Kinds: []report.Kind{report.KindGoroutine}, Window: window}

// cpuCapture takes the CPU profile over window, which io.n_plus_one reads.
var cpuCapture = testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: window}

// ioCodes are the codes of the rules that the live cases check.
var ioCodes = map[string]bool{"io.slow_external_call": true, "io.conn_pool_starvation": true, "io.n_plus_one": true}

// collect runs the sample p (its defective version, or the corrected one when fixed is true) for c, and returns the findings of the
// I/O rules on that collection.
func collect(t *testing.T, p testprog.Program, fixed bool, c testprog.Capture) []report.Finding {
	t.Helper()
	var rules []detector.Detector
	for _, d := range detector.Default() {
		if ioCodes[d.Code()] {
			rules = append(rules, d)
		}
	}
	in := testprog.Collect(t, p, fixed, c)
	meta := analysis.Meta{GoVersion: runtime.Version(), Uptime: time.Hour, Window: window}
	b, err := analysis.Load(in, meta, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	fs, _, err := detector.Run(context.Background(), rules, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("detector.Run: %v", err)
	}
	return fs
}

// mark returns the single marker of code in the source of p, read from the repository root: the live module sits under it, so
// Expectations, which starts at the nearest go.mod, is given the relative path and the file name is set to the repository path.
func mark(t *testing.T, p testprog.Program, code string) testprog.Expect {
	t.Helper()
	exps, err := testprog.Expectations(filepath.Join("..", "..", p.Source))
	if err != nil {
		t.Fatalf("Expectations(%s): %v", p.Source, err)
	}
	if len(exps) != 1 || exps[0].Code != code {
		t.Fatalf("%s: quer um marcador %s, veio %+v", p.Source, code, exps)
	}
	exps[0].File = p.Source
	return exps[0]
}

// inFunc returns the findings of fs whose function name contains name, such as "slowhttp.fixed".
func inFunc(fs []report.Finding, name string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if strings.Contains(f.Location.Function, name) {
			out = append(out, f)
		}
	}
	return out
}

// inFile returns the findings of fs whose file starts with dir, such as "internal/testprog/sqlpool/".
func inFile(fs []report.Finding, dir string) []report.Finding {
	var out []report.Finding
	for _, f := range fs {
		if strings.HasPrefix(f.Location.File, dir) {
			out = append(out, f)
		}
	}
	return out
}
