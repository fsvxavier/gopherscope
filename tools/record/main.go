// File main.go is the recorder of the test bench: it runs each sample with its planted defect, collects the profiles of the kinds it
// declares, and writes them as <prog>.<kind>.<goX.Y>.pprof in the testdata directory of its package (PRJ-08 §3, ADR-0012 §4).
// It is a development tool, not part of the analysis: the library itself never runs go tool pprof (ADR-0003).

package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/bytesconv"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/churn"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/concat"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/escape"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcpressure"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/jsonheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakmap"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakslice"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/logspam"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/readall"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/regexloop"
	"github.com/fsvxavier/gopherscope/report"
)

// recording is one sample to record: its name, the capture that makes its profiles, and the directory that receives the files.
// shortcut: Program has no list of kinds, so the kinds and directories are kept here; add a sample here when it is registered.
type recording struct {
	prog    string
	capture testprog.Capture
	dir     string
}

// allocCapture is the capture of the allocation samples: a CPU profile and a heap pair of 1,5 s, the same as detector/mem/samples_test.go.
var allocCapture = testprog.Capture{
	Kinds:   []report.Kind{report.KindCPU, report.KindHeap},
	Window:  1500 * time.Millisecond,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

// plan lists the samples to record. hotpath has its cpu profile recorded in analysis/testdata; busyloop and the category samples
// (jsonheavy, regexloop, logspam) are recorded in detector/cpu/testdata
// (PRJ-08 §3). The memory samples record a heap pair: the first portrait is written as <prog>.heap.first.<go>.pprof, the second as
// <prog>.heap.<go>.pprof (RFC-0005 §9 T1, T2). The capture is the one of detector/mem/samples_test.go.
var plan = []recording{
	{
		// hotpath runs for 2 s, so that its total is well above cpu.min_cpu_total (B1 of the review of PR #13).
		prog:    "hotpath",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "analysis/testdata",
	},
	{
		prog:    "leakmap",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindHeap}, Window: 1500 * time.Millisecond, Pair: true, PairGap: 500 * time.Millisecond},
		dir:     "detector/mem/testdata",
	},
	{
		prog:    "leakslice",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindHeap}, Window: 1500 * time.Millisecond, Pair: true, PairGap: 500 * time.Millisecond},
		dir:     "detector/mem/testdata",
	},
	// The allocation samples record a CPU profile with the heap pair, in one run: the CPU profile gives the kind of each allocation
	// (RFC-0005 §10.1, 2026-11-26), and the heap pair gives the window (RFC-0005 §5 R2).
	{
		prog:    "churn",
		capture: allocCapture,
		dir:     "detector/mem/testdata",
	},
	{
		prog:    "bytesconv",
		capture: allocCapture,
		dir:     "detector/mem/testdata",
	},
	{
		prog:    "readall",
		capture: allocCapture,
		dir:     "detector/mem/testdata",
	},
	{
		prog:    "concat",
		capture: allocCapture,
		dir:     "detector/mem/testdata",
	},
	{
		prog:    "escape",
		capture: allocCapture,
		dir:     "detector/mem/testdata",
	},
	{
		// busyloop runs for 2 s so that its flat time is at least 0.9 of a core over the window (RFC-0004 §5 R6).
		prog:    "busyloop",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "detector/cpu/testdata",
	},
	{
		// The three category samples run for 2 s, well above cpu.min_cpu_total (RFC-0004 §5 R2, R3, R5, T9).
		prog:    "jsonheavy",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "detector/cpu/testdata",
	},
	{
		prog:    "regexloop",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "detector/cpu/testdata",
	},
	{
		prog:    "logspam",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "detector/cpu/testdata",
	},
	{
		// gcpressure records cpu and allocs over 2 s: cpu.gc_pressure reads the share of the collector and cites the allocators of
		// allocs (RFC-0004 §5 R4, RFC-0005 §5 R2; T4, T9).
		prog:    "gcpressure",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU, report.KindAllocs}, Window: 2 * time.Second},
		dir:     "detector/cpu/testdata",
	},
}

// recorderTB is the testing.TB that Collect gets when it runs outside a test. Fatalf stops the program with a log line, and
// the other methods are no-ops.
type recorderTB struct {
	testing.TB
}

// Helper does nothing: there is no test to point at.
func (recorderTB) Helper() {}

// Fatalf stops the recorder with the message, because a failed collection leaves nothing to record.
func (recorderTB) Fatalf(format string, args ...any) {
	log.Fatalf(format, args...)
}

// goVersion returns the go1.X form of runtime.Version, without the patch number, so that the recorded file name does not change
// with each patch release (ADR-0012 §4).
func goVersion() string {
	v := runtime.Version()
	parts := strings.Split(v, ".")
	if len(parts) < 2 || !strings.HasPrefix(v, "go") {
		log.Fatalf("versão do Go não reconhecida: %s", v)
	}
	return parts[0] + "." + parts[1]
}

// main records every profile of plan, one run per sample, and prints the path of each file it writes. A heap pair is written as
// <prog>.heap.first.<go>.pprof and <prog>.heap.<go>.pprof; the other kinds as <prog>.<kind>.<go>.pprof.
func main() {
	tb := recorderTB{}
	ver := goVersion()
	for _, r := range plan {
		p, ok := testprog.Get(r.prog)
		if !ok {
			log.Fatalf("cobaia %s não registrado", r.prog)
		}
		in := testprog.Collect(tb, p, false, r.capture)
		heapKinds, want := 0, 0
		for _, k := range r.capture.Kinds {
			if k == report.KindHeap {
				heapKinds++
				want += 1
				if r.capture.Pair {
					want++
				}
			} else {
				want++
			}
		}
		if len(in) != want {
			log.Fatalf("%s: %d perfis; quer %d", r.prog, len(in), want)
		}
		heapSeen := 0
		for _, x := range in {
			name := r.prog + "." + string(x.Kind) + "." + ver + ".pprof"
			if x.Kind == report.KindHeap {
				if r.capture.Pair && heapSeen < heapKinds {
					name = r.prog + "." + string(x.Kind) + ".first." + ver + ".pprof"
				}
				heapSeen++
			}
			path := filepath.Join(r.dir, name)
			if err := os.WriteFile(path, x.Data, 0o644); err != nil {
				log.Fatal(err)
			}
			log.Printf("gravado %s", path)
		}
	}
}
