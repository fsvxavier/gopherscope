// File main.go holds the problem-rt-gc-latency example (ADR-0021 item 2, RFC-0008 §5 R1, RFC-0016 §3): a loop of short-lived allocations over
// a large live set with GOGC at 10, so the collector runs for most of the time. The corrected version reuses one buffer and runs with -fixed.

// Command problem-rt-gc-latency allocates a new 512-byte buffer on each step, with GOGC at 10 and a large live set, runs one session of the
// library on it (allocs and trace in the same window, so the location can point to the allocator) and prints the findings. With -fixed it
// runs the corrected version. With -record it writes report.json and report.html into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// gcPercent is the GOGC of the example: a collection each time the heap grows by a tenth of the live set.
const gcPercent = 10

// keep holds the last buffer, so that the allocation is not dropped by the compiler. Only one goroutine writes it.
var keep []byte

// build returns 1<<16 pointers to 64-byte objects: a live set that each collection has to mark.
func build() []*[64]byte {
	out := make([]*[64]byte, 1<<16)
	for i := range out {
		out[i] = new([64]byte)
	}
	return out
}

// defect is the version with the problem: each step allocates a new 512-byte buffer, so the collector runs for most of the time. The
// marked line is the allocation that the report must name. GOGC is put back when the load ends.
func defect(ctx context.Context) {
	prev := debug.SetGCPercent(gcPercent)
	defer debug.SetGCPercent(prev)
	live := build()
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			keep = make([]byte, 512) // gopherscope:expect rt.gc_latency
		}
	}
	runtime.KeepAlive(keep)
	runtime.KeepAlive(live)
}

// corrected is the version without the problem: the buffer is allocated once and reused by every step, so the loop allocates nothing.
// It does not use a sync.Pool: under the race detector a Pool drops a part of its Puts on purpose, and the corrected version would allocate
// again (RFC-0008 §10.1, 2026-11-27).
func corrected(ctx context.Context) {
	prev := debug.SetGCPercent(gcPercent)
	defer debug.SetGCPercent(prev)
	live := build()
	buf := make([]byte, 512)
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			buf[0]++
		}
	}
	keep = buf
	runtime.KeepAlive(live)
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The load ends with the
// window, and the session waits for it, so the test and the program end with no goroutine of the load left. The test of the example calls
// it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	work := defect
	if fixed {
		work = corrected
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		work(ctx)
	}()
	r, err := s.Run(context.Background(), collector.Recipe{
		Name:        "problem-rt-gc-latency",
		TraceWindow: 2 * time.Second,
		Kinds:       []report.Kind{report.KindTrace, report.KindAllocs},
	})
	cancel()
	<-done
	return r, err
}

func main() {
	fixed := flag.Bool("fixed", false, "run the corrected version")
	record := flag.String("record", "", "write report.json and report.html into this directory and exit")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	flag.Parse()
	r, err := scenario(*fixed, *lang)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *record != "" {
		if err := exampletest.Record(*record, r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	for _, f := range r.Findings {
		fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
	}
}
