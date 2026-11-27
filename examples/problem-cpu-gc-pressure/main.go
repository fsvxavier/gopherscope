// File main.go holds the problem-cpu-gc-pressure example (ADR-0021 item 2, RFC-0016 §3): a loop that allocates on every step while a large set stays reachable, so the collector has to mark it again and again.

// Command problem-cpu-gc-pressure plants a loop that allocates a new 256-byte slice on each step, with a large live set in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// sink keeps each allocation alive until the next one, so that the compiler cannot drop it.
var sink []byte

// build returns 1<<18 pointers to 64-byte objects: a set that stays reachable while defect runs, so each collection has to mark it.
func build() []*[64]byte {
	out := make([]*[64]byte, 1<<18)
	for i := range out {
		out[i] = new([64]byte)
	}
	return out
}

// defect is the version with the problem: each round allocates a new slice of 256 bytes and drops it, so the time goes to mallocgc and
// to the collector that runs behind it.
func defect(ctx context.Context) {
	live := build()
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			sink = make([]byte, 256)
		}
	}
	runtime.KeepAlive(sink)
	runtime.KeepAlive(live)
}

// corrected allocates nothing in its loop: it sorts a buffer that is allocated once, before the loop, so the collector has nothing to do.
func corrected(ctx context.Context) {
	data := make([]int, 1<<14)
	for ctx.Err() == nil {
		sort.Ints(data)
	}
	runtime.KeepAlive(data)
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The test of the example
// calls it too, so the test and the program run the same code.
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
	go work(ctx)
	return s.Run(context.Background(), collector.Recipe{Name: "problem-cpu-gc-pressure", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU, report.KindAllocs}})
}

func main() {
	fixed := flag.Bool("fixed", false, "run the corrected version")
	record := flag.String("record", "", "write report.json into this directory and exit")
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
		fmt.Printf("%s %s %s:%d\n", f.Code, f.Location.Function, filepath.Base(f.Location.File), f.Location.Line)
	}
}
