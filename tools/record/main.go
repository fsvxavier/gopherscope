// File main.go is the recorder of the test bench: it runs each sample with its planted defect, collects the profiles of the kinds it
// declares, and writes them as <prog>.<kind>.<goX.Y>.pprof in the testdata directory of its package (PRJ-08 §3, ADR-0012 §4).
// It is a development tool, not part of the analysis: the library itself never runs go tool pprof (ADR-0003).

package main

import (
	"bytes"
	"context"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"runtime/trace"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/bytesconv"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/chanunbuffered"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/churn"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/concat"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/deadlockab"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/escape"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcpressure"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/goleakchan"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/goleakhttp"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/httppool"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/jsonheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakmap"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/leakslice"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/logspam"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/mutexhot"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/nplus"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/oversub"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/readall"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/reference"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/regexloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/serial"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/slowhttp"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/sqlpool"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/workerpool"
	"github.com/fsvxavier/gopherscope/report"
)

// recording is one sample to record: its name, the capture that makes its profiles, and the directory that receives the files.
// shortcut: Program has no list of kinds, so the kinds and directories are kept here; add a sample here when it is registered.
type recording struct {
	prog    string
	capture testprog.Capture
	dir     string
	// ownDump keeps in the goroutine dump only the goroutines of this sample (ownDump, dump.go), so that the other samples of the same
	// run do not reach the recording (M3 of the review of PR #29).
	ownDump bool
	// fixed records the corrected version of the sample, under the name <prog>.fixed (the negative proof of RFC-0007 §10.1, M1).
	fixed bool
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
		// goleak-chan, goleak-http and workerpool run for the window of the live test (liveCapture in detector/conc): a goroutine pair
		// and, where the Go build has it, the goroutineleak profile (RFC-0006 §9 T1 to T3).
		prog:    "goleak-chan",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindGoroutine, report.KindGoroutineLeak}, Window: 2 * time.Second, Pair: true, PairGap: 500 * time.Millisecond},
		dir:     "detector/conc/testdata",
	},
	{
		prog:    "goleak-http",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindGoroutine, report.KindGoroutineLeak}, Window: 2 * time.Second, Pair: true, PairGap: 500 * time.Millisecond},
		dir:     "detector/conc/testdata",
	},
	{
		// slowhttp and httppool run for the window of the live test (internal/iolive): the goroutine dump of each, which the I/O rules
		// read (RFC-0007 §9 T1, T3). The dump goes beside the profile, as the other samples do.
		prog:    "slowhttp",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindGoroutine}, Window: 2 * time.Second},
		dir:     "detector/ioint/testdata",
		ownDump: true,
	},
	{
		// sqlpool runs for the window of the live test (internal/iolive): the goroutine dump, which R2 reads (RFC-0007 §9 T2).
		prog:    "sqlpool",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindGoroutine}, Window: 2 * time.Second},
		dir:     "detector/ioint/testdata",
		ownDump: true,
	},
	{
		// nplus runs for the window of the live test: the CPU profile, which R3 reads (RFC-0007 §9 T4).
		prog:    "nplus",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "detector/ioint/testdata",
	},
	{
		// nplus, corrected: the CPU profile of the corrected version, which gives no io.n_plus_one (RFC-0007 §10.1, M1).
		prog:    "nplus",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second},
		dir:     "detector/ioint/testdata",
		fixed:   true,
	},
	{
		prog:    "httppool",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindGoroutine}, Window: 2 * time.Second},
		dir:     "detector/ioint/testdata",
		ownDump: true,
	},
	{
		prog:    "workerpool",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindGoroutine, report.KindGoroutineLeak}, Window: 2 * time.Second, Pair: true, PairGap: 500 * time.Millisecond},
		dir:     "detector/conc/testdata",
	},
	{
		// mutex-hot and chan-unbuffered run for the window of the live test (contentionLiveCapture in detector/conc): a block and a mutex
		// pair for mutex-hot (the waiters of R5 are read from block), and a block pair for chan-unbuffered (RFC-0006 §9 T5, T6).
		prog:    "mutex-hot",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindBlock, report.KindMutex}, Window: 2 * time.Second, Pair: true, PairGap: 500 * time.Millisecond},
		dir:     "detector/conc/testdata",
	},
	{
		prog:    "chan-unbuffered",
		capture: testprog.Capture{Kinds: []report.Kind{report.KindBlock}, Window: 2 * time.Second, Pair: true, PairGap: 500 * time.Millisecond},
		dir:     "detector/conc/testdata",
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
	// The corrected versions of the samples with a calibration pair (BE-F4-006, PRJ-08 §3): the same captures as the defective
	// ones, recorded with fixed set, so that TestFixedStaysQuiet reads them without a live run.
	{prog: "hotpath", capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second}, dir: "analysis/testdata", fixed: true},
	{prog: "jsonheavy", capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second}, dir: "detector/cpu/testdata", fixed: true},
	{prog: "regexloop", capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second}, dir: "detector/cpu/testdata", fixed: true},
	{prog: "logspam", capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second}, dir: "detector/cpu/testdata", fixed: true},
	{prog: "gcpressure", capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU, report.KindAllocs}, Window: 2 * time.Second}, dir: "detector/cpu/testdata", fixed: true},
	{prog: "churn", capture: allocCapture, dir: "detector/mem/testdata", fixed: true},
	// The reference service (BE-F4-006): one version, recorded as the healthy case. Its cpu and allocs go to detector/cpu/testdata,
	// its heap pair to detector/mem/testdata, so that each name is unique in the module.
	{prog: "reference", capture: testprog.Capture{Kinds: []report.Kind{report.KindCPU, report.KindAllocs}, Window: 2 * time.Second}, dir: "detector/cpu/testdata"},
	{prog: "reference", capture: testprog.Capture{Kinds: []report.Kind{report.KindHeap}, Window: 1500 * time.Millisecond, Pair: true, PairGap: 500 * time.Millisecond}, dir: "detector/mem/testdata"},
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

// deadlockWait is how long the recorder waits before it takes the dump of deadlock-ab. A wait shows its minutes in the dump only when a GC
// has run during it: a probe on Go 1.27.4 showed no minutes with one GC at 0,1 s and a dump at 65 s, and one minute with a second GC at 62 s
// and a dump at 65 s (RFC-0006 §10.1). The recorder runs a GC at 0,2 s, another at deadlockWait-3 s, and dumps 3 s after the second.
const deadlockWait = 70 * time.Second

// recordDeadlock records the goroutine profile and its dump of deadlock-ab, deadlockWait after the start, for ver, in detector/conc/testdata.
// Collect cannot wait that long (its window is at most 2 s), so the recorder runs the defective version itself. It runs before the plan:
// the goroutines it leaves parked stay until the process ends, so they must not reach the dumps of the other samples' pairs in the
// middle of the plan. shortcut: they do reach them when the plan runs after; the checks of those samples read only their own file.
func recordDeadlock(ver string) {
	p, ok := testprog.Get("deadlock-ab")
	if !ok {
		log.Fatal("cobaia deadlock-ab não registrado")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	time.Sleep(200 * time.Millisecond)
	runtime.GC()
	time.Sleep(deadlockWait - 3*time.Second)
	runtime.GC()
	time.Sleep(3 * time.Second)
	var prof, dump bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&prof, 0); err != nil {
		log.Fatal(err)
	}
	if err := pprof.Lookup("goroutine").WriteTo(&dump, 2); err != nil {
		log.Fatal(err)
	}
	base := filepath.Join("detector/conc/testdata", "deadlock-ab.goroutine."+ver)
	kinds := map[string]string{base + ".pprof": "goroutine", base + ".dump.txt": "goroutine.dump"}
	for path, data := range map[string][]byte{base + ".pprof": prof.Bytes(), base + ".dump.txt": dump.Bytes()} {
		if err := putRecorded(path, data, "deadlock-ab", kinds[path]); err != nil {
			log.Fatal(err)
		}
		log.Printf("gravado %s", path)
	}
}

// traceProcs is the GOMAXPROCS that recordTraces pins before each window, so the fixtures have a known Procs (RFC-0008 §10.1).
const traceProcs = 4

// traceWindow is how long each trace fixture records: shorter than the 5 s window of RFC-0008 §5, to keep the fixtures small.
const traceWindow = 2 * time.Second

// traceSamples are the samples recorded as execution traces: hotpath (CPU) and mutex-hot (contention), the ones the tracex tests read.
var traceSamples = []string{"hotpath", "mutex-hot"}

// recordTrace runs the sample name for traceWindow under runtime/trace, with GOMAXPROCS pinned to traceProcs, and returns the trace.
// It forces one GC inside the window, so that the trace holds GC ranges (RFC-0008 §10.1).
func recordTrace(name string) []byte {
	return recordTraceVersion(name, false)
}

// recordTraceVersion is recordTrace for the defective version of the sample, or for its corrected version when fixed is set.
func recordTraceVersion(name string, fixed bool) []byte {
	p, ok := testprog.Get(name)
	if !ok {
		log.Fatalf("cobaia %s não registrado", name)
	}
	run := p.Run
	if fixed {
		run = p.Fixed
	}
	procs := traceProcs
	if p.Procs > 0 {
		procs = p.Procs
	}
	prev := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(prev)
	var buf bytes.Buffer
	if err := trace.Start(&buf); err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), traceWindow)
	defer cancel()
	done := make(chan struct{})
	go func() {
		run(ctx)
		close(done)
	}()
	runtime.GC()
	<-done
	trace.Stop()
	return buf.Bytes()
}

// recordTraces writes the trace fixtures of ver under tracex/testdata/<ver>: one trace per traceSamples entry, plus truncated.trace
// (the first 60% of hotpath, a damaged stream) and garbage.trace (4 KiB from a fixed seed, not a trace). None is edited by hand.
func recordTraces(ver string) {
	dir := filepath.Join("tracex", "testdata", ver)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Fatal(err)
	}
	write := func(name string, data []byte) {
		path := filepath.Join(dir, name)
		if err := putRecorded(path, data, strings.TrimSuffix(name, ".trace"), "trace"); err != nil {
			log.Fatal(err)
		}
		log.Printf("gravado %s (%d bytes)", path, len(data))
	}
	var hot []byte
	for _, name := range traceSamples {
		data := recordTrace(name)
		if name == "hotpath" {
			hot = data
		}
		write(name+".trace", data)
	}
	write("truncated.trace", hot[:len(hot)*60/100])
	rnd := rand.New(rand.NewPCG(1, 2))
	garbage := make([]byte, 4096)
	for i := range garbage {
		garbage[i] = byte(rnd.UintN(256))
	}
	write("garbage.trace", garbage)
}

// rtTraceSamples are the samples of the rules of detector/rt (RFC-0008 §9 T3 to T5): their traces are recorded under
// detector/rt/testdata/recorded/<ver>, not under tracex.
var rtTraceSamples = []string{"serial", "gcheavy", "oversub"}

// recordRTTraces writes the traces of rtTraceSamples of ver under detector/rt/testdata/recorded/<ver>, one per sample, with the
// corrected version too (<name>-fixed.trace) so that a test can check that the rule does not fire on it.
func recordRTTraces(ver string) {
	dir := filepath.Join("detector", "rt", "testdata", "recorded", ver)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, name := range rtTraceSamples {
		for _, fixed := range []bool{false, true} {
			file := name + ".trace"
			if fixed {
				file = name + "-fixed.trace"
			}
			data := recordTraceVersion(name, fixed)
			path := filepath.Join(dir, file)
			kind := "trace"
			if fixed {
				kind = "trace.fixed"
			}
			if err := putRecorded(path, data, name, kind); err != nil {
				log.Fatal(err)
			}
			log.Printf("gravado %s (%d bytes)", path, len(data))
		}
	}
}

// main records every profile of plan, one run per sample, and prints the path of each file it writes. A heap pair is written as
// <prog>.heap.first.<go>.pprof and <prog>.heap.<go>.pprof; the other kinds as <prog>.<kind>.<go>.pprof. With the argument "traces" it
// writes only the trace fixtures of recordTraces, and leaves the pprof fixtures as they are.
func main() {
	tb := recorderTB{}
	ver := goVersion()
	if len(os.Args) > 1 && os.Args[1] == "check" {
		if err := check(os.Stdout); err != nil { //nolint:forbidigo // the check is a command: its report goes to the terminal (make record-check)
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "traces" {
		recordTraces(ver)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "rt" {
		recordRTTraces(ver)
		return
	}
	// "only <prog>" records the entries of one sample and nothing else, so that the other recorded files keep their bytes (BE-F4-006).
	only := ""
	if len(os.Args) > 2 && os.Args[1] == "only" {
		only = os.Args[2]
	} else {
		recordDeadlock(ver)
	}
	for _, r := range plan {
		if only != "" && r.prog != only {
			continue
		}
		p, ok := testprog.Get(r.prog)
		if !ok {
			log.Fatalf("cobaia %s não registrado", r.prog)
		}
		// One run per sample: with Pair, each instant kind comes twice (first portraits, then last ones), and cpu once.
		in := testprog.Collect(tb, p, r.fixed, r.capture)
		want := map[report.Kind]int{}
		for _, k := range r.capture.Kinds {
			want[k] = 1
			if r.capture.Pair && k != report.KindCPU {
				want[k] = 2
			}
		}
		got := map[report.Kind]int{}
		for _, x := range in {
			got[x.Kind]++
		}
		for k, n := range want {
			// goroutineleak has no snapshot on a Go build without the experiment (ADR-0008 §5): nothing is recorded for it there.
			if k == report.KindGoroutineLeak && got[k] == 0 {
				log.Printf("%s %s: sem perfil neste Go (sem o experimento); nada gravado", r.prog, k)
				unavail := filepath.Join(r.dir, r.prog+"."+string(k)+"."+ver+".pprof")
				if err := putUnavailable(unavail, r.prog, string(k), "sem o experimento goroutineleak neste Go (ADR-0008 §5)"); err != nil {
					log.Fatal(err)
				}
				if want[k] == 2 {
					first := filepath.Join(r.dir, r.prog+"."+string(k)+".first."+ver+".pprof")
					if err := putUnavailable(first, r.prog, string(k)+".first", "sem o experimento goroutineleak neste Go (ADR-0008 §5)"); err != nil {
						log.Fatal(err)
					}
				}
				continue
			}
			if got[k] != n {
				log.Fatalf("%s %s: %d perfis; quer %d", r.prog, k, got[k], n)
			}
		}
		seen := map[report.Kind]int{}
		stem := r.prog
		if r.fixed {
			stem += ".fixed"
		}
		for _, x := range in {
			name := stem + "." + string(x.Kind) + "." + ver + ".pprof"
			if want[x.Kind] == 2 && seen[x.Kind] == 0 {
				name = stem + "." + string(x.Kind) + ".first." + ver + ".pprof"
			}
			seen[x.Kind]++
			path := filepath.Join(r.dir, name)
			manKind := strings.TrimSuffix(strings.TrimPrefix(name, r.prog+"."), "."+ver+".pprof")
			if err := putRecorded(path, x.Data, r.prog, manKind); err != nil {
				log.Fatal(err)
			}
			log.Printf("gravado %s", path)
			// The goroutine dump of the same portrait goes beside it, as <name without .pprof>.dump.txt (RFC-0006 §3).
			text := x.Text
			if r.ownDump {
				text = ownDump(text, r.prog)
			}
			if len(text) > 0 {
				dump := filepath.Join(r.dir, strings.TrimSuffix(name, ".pprof")+".dump.txt")
				if err := putRecorded(dump, text, r.prog, manKind+".dump"); err != nil {
					log.Fatal(err)
				}
				log.Printf("gravado %s", dump)
			}
		}
	}
}
