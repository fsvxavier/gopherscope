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
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	"github.com/fsvxavier/gopherscope/report"
)

// recording is one sample to record: its name, the capture that makes its profiles, and the directory that receives the files.
// shortcut: Program has no list of kinds, so the kinds and directories are kept here; add a sample here when it is registered.
type recording struct {
	prog    string
	capture testprog.Capture
	dir     string
}

// plan lists the samples to record. hotpath has its cpu profile recorded in analysis/testdata, and busyloop in detector/cpu/testdata (PRJ-08 §3).
var plan = []recording{
	{
		// hotpath runs for 2 s, so that its total is well above cpu.min_cpu_total (B1 of the review of PR #13).
		prog:    "hotpath",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "analysis/testdata",
	},
	{
		// busyloop runs for 2 s so that its flat time is at least 0.9 of a core over the window (RFC-0004 §5 R6).
		prog:    "busyloop",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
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

// main records every profile of plan, one kind per run, and prints the path of each file it writes.
func main() {
	tb := recorderTB{}
	ver := goVersion()
	for _, r := range plan {
		p, ok := testprog.Get(r.prog)
		if !ok {
			log.Fatalf("cobaia %s não registrado", r.prog)
		}
		for _, k := range r.capture.Kinds {
			one := testprog.Capture{Kinds: []report.Kind{k}, Window: r.capture.Window}
			in := testprog.Collect(tb, p, false, one)
			if len(in) != 1 {
				log.Fatalf("%s %s: %d perfis; quer 1", r.prog, k, len(in))
			}
			path := filepath.Join(r.dir, r.prog+"."+string(k)+"."+ver+".pprof")
			if err := os.WriteFile(path, in[0].Data, 0o644); err != nil {
				log.Fatal(err)
			}
			log.Printf("gravado %s", path)
		}
	}
}
