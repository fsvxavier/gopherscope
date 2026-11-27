// File main.go holds the problem-mem-heap-escape example (ADR-0021 item 2, RFC-0016 §3): a constructor that returns a pointer to a small struct, which the compiler moves to the heap on each call.

// Command problem-mem-heap-escape plants a constructor that returns a pointer to a small struct in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// item is a small struct: two ints, 16 bytes.
type item struct{ ID, N int }

// SinkP and SinkV keep the last result alive, so the compiler cannot drop the work.
var (
	SinkP *item
	SinkV item
)

// newItem is the defect: it returns a pointer to a new item, so every call allocates it on the heap. The noinline keeps the
// allocation in this function, as a frame of its own.
//
//go:noinline
func newItem(id int) *item {
	return &item{ID: id}
}

// defect calls newItem on each round.
func defect(ctx context.Context) {
	for i := 0; ctx.Err() == nil; i++ {
		SinkP = newItem(i)
	}
}

// newValue returns the item by value, so it stays in the caller's frame.
//
//go:noinline
func newValue(id int) item {
	return item{ID: id}
}

// corrected calls newValue in a bounded loop, with no allocation, and then waits for the window to end, so the loop is not a hot path.
func corrected(ctx context.Context) {
	for i := 0; i < 1<<20; i++ {
		SinkV = newValue(i)
	}
	<-ctx.Done()
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The test of the example
// calls it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang), gopherscope.WithThresholds(detector.Thresholds{"mem.escape_min_objects": 1e5}))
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-mem-heap-escape", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU, report.KindHeap}, Pair: []report.Kind{report.KindHeap}, PairGap: 500 * time.Millisecond})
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
		fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
	}
}
