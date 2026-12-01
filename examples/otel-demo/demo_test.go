// File demo_test.go holds the invariants of the demonstration of examples/otel-demo (RFC-0017 §5 R9, §9, §10.1): each of the 22 codes of the catalogue is
// found on the line that its marker names, and no goroutine of the demonstration outlives its session. The sessions run once and the
// tests read their result, so the package stays within the budget of go test with -race.

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// demoMarker is the comment that names the code of a load on the line that the finding must point to (RFC-0017 §5 R9). It is split here so
// that this file does not carry a marker of its own.
const demoMarker = "// gopherscope:" + "expect "

// demoExpectation is one marker of a demo_<área>.go file: the code, and the file and the line where its finding must point.
type demoExpectation struct {
	code string
	file string
	line int
}

// demoResult is what the demonstration produced in one run: the reports of its sessions, the first error, and the sessions whose goroutines
// ended above their count before the session.
type demoResult struct {
	reports  []*report.Report
	sessions int
	leaks    []string
	err      error
	// before and after are the runtime rates read around the whole run (RFC-0017 §5 R9, item 1; ADR-0006).
	before, after demoRates
}

// demoRates is what the sessions change and must put back: GOMAXPROCS, the mutex profile fraction, the GC percent and runtime.MemProfileRate (ADR-0006).
type demoRates struct{ procs, mutexFraction, gcPercent, memRate int }

// demoReadRates reads the rates without leaving them changed: a negative argument only reports the current value of the mutex fraction, and the GC percent is
// set back at once.
func demoReadRates() demoRates {
	gc := debug.SetGCPercent(-1)
	debug.SetGCPercent(gc)
	return demoRates{runtime.GOMAXPROCS(0), runtime.SetMutexProfileFraction(-1), gc, runtime.MemProfileRate}
}

var (
	demoOnce sync.Once
	demoRes  demoResult
)

// demoRunOnce runs runDemo the first time it is called and returns the same result afterwards. The tests that read it do not call
// t.Parallel: the sessions profile the whole process, and a test running beside them would enter their profiles.
func demoRunOnce() demoResult {
	demoOnce.Do(func() {
		demoRes.before = demoReadRates()
		defer func() { demoRes.after = demoReadRates() }()
		demoRes.reports, demoRes.err = runDemo("en-US", "", io.Discard, func(session string, before, after int) {
			demoRes.sessions++
			// A goroutine that existed before the session and ended during it lowers the count; that is not a leak.
			if after > before {
				demoRes.leaks = append(demoRes.leaks, fmt.Sprintf("%s: %d goroutines before the session, %d after", session, before, after))
			}
		})
	})
	return demoRes
}

// demoCatalogCodes returns the codes of report/catalog/en-US.json that are not subcodes, the 22 codes of the demonstration (RFC-0017 §5 R9).
func demoCatalogCodes(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "report", "catalog", "en-US.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cat map[string]json.RawMessage
	if err := json.Unmarshal(data, &cat); err != nil {
		t.Fatal(err)
	}
	var codes []string
	for k := range cat {
		if k != "messages" && !strings.Contains(k, "/") {
			codes = append(codes, k)
		}
	}
	return codes
}

// demoExpectations reads the markers of the demo_<área>.go files, the sources of the demonstration and not this test.
func demoExpectations(t *testing.T) []demoExpectation {
	t.Helper()
	files, err := filepath.Glob("demo_*.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []demoExpectation
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		for line := 1; sc.Scan(); line++ {
			text := sc.Text()
			if i := strings.Index(text, demoMarker); i >= 0 {
				out = append(out, demoExpectation{code: strings.TrimSpace(text[i+len(demoMarker):]), file: name, line: line})
			}
		}
		_ = f.Close()
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// demoProcessWide lists the codes whose finding is process-wide: it has no file and no line, because the rule reads the whole process
// (RFC-0004 §5 R4 for cpu.gc_pressure, and RFC-0016 §9 T3 for the problem examples, which count these codes too). For them the test checks
// that the finding exists with no file, and the line of the marker is not compared.
var demoProcessWide = map[string]bool{"conc.thread_creation": true, "cpu.gc_pressure": true, "rt.gc_latency": true}

// demoFound reports whether one of the reports has a finding with the code of e on the line of e in its file, or, for a process-wide code,
// a finding with that code and no file.
func demoFound(reports []*report.Report, e demoExpectation) bool {
	for _, r := range reports {
		for _, f := range r.Findings {
			if f.Code != e.code {
				continue
			}
			if demoProcessWide[e.code] && f.Location.File == "" {
				return true
			}
			// rt.sched_latency names the user function with the most runnable wait (detector/rt/sched.go, RFC-0008 §10.1 of 2026-12-01):
			// the finding names a frame of this package in a demo*.go file, and the test does not compare its line, a preemption point.
			if e.code == "rt.sched_latency" && strings.HasPrefix(filepath.Base(f.Location.File), "demo") && strings.Contains(f.Location.Function, "demo") {
				return true
			}
			if f.Location.Line == e.line && strings.HasSuffix(f.Location.File, e.file) {
				return true
			}
		}
	}
	return false
}

// TestDemoCodes runs the demonstration with the standard output and checks that each of the 22 codes of the catalogue has its marker in
// a demo_<área>.go file, and that its finding points to that line (RFC-0017 §5 R9, item 3).
func TestDemoCodes(t *testing.T) {
	res := demoRunOnce()
	if res.err != nil {
		t.Fatal(res.err)
	}
	codes := demoCatalogCodes(t)
	if len(codes) != 22 {
		t.Fatalf("the catalogue has %d codes outside the subcodes, want 22", len(codes))
	}
	exps := demoExpectations(t)
	marked := map[string]bool{}
	for _, e := range exps {
		marked[e.code] = true
	}
	for _, c := range codes {
		if !marked[c] {
			t.Errorf("%s has no marker in a demo_<área>.go file", c)
		}
	}
	for _, e := range exps {
		if !demoFound(res.reports, e) {
			t.Errorf("%s: no finding on %s:%d", e.code, e.file, e.line)
		}
	}
}

// TestDemoNoGoroutineAfterSession checks that the goroutines of every session of the demonstration are gone when the session ends (RFC-0017
// §5 R9, item 1): the count of goroutines after each session is not above the count before it, with no exception.
func TestDemoNoGoroutineAfterSession(t *testing.T) {
	res := demoRunOnce()
	if res.err != nil {
		t.Fatal(res.err)
	}
	if res.sessions == 0 {
		t.Fatal("no session was checked")
	}
	for _, l := range res.leaks {
		t.Error(l)
	}
}

// TestDemoRatesRestored checks that the demonstration leaves GOMAXPROCS, the mutex profile fraction and the GC percent as it found them
// (RFC-0017 §5 R9, item 1; ADR-0006).
func TestDemoRatesRestored(t *testing.T) {
	res := demoRunOnce()
	if res.err != nil {
		t.Fatal(res.err)
	}
	if res.before != res.after {
		t.Errorf("runtime rates before the demonstration %+v, after %+v", res.before, res.after)
	}
}

// TestDemoLoadsEndInsideWindow guards the fix of RFC-0017 §10.1 (2026-12-01): a session that ends its loads early must end them
// before its window does, or a slice allocated during the GC of the second heap snapshot counts as in use again.
func TestDemoLoadsEndInsideWindow(t *testing.T) {
	for _, s := range demoSessions() {
		if s.loadsFor == 0 {
			continue
		}
		if s.warmup+s.loadsFor >= s.recipe.Window {
			t.Errorf("%s: warmup %v + loadsFor %v must end before the window %v", s.recipe.Name, s.warmup, s.loadsFor, s.recipe.Window)
		}
	}
}
