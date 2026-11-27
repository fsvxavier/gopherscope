// File main.go holds the problem-mem-alloc-churn example (ADR-0021 item 2, RFC-0016 §3): a slice that grows from empty on every round, so its arrays are allocated again and again.

// Command problem-mem-alloc-churn plants a loop that builds a slice from empty on each round in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// size is the number of elements built on each round; the last growth of a round is about 128 KiB.
const size = 16 << 10

// Sink keeps the last round alive, so the compiler cannot drop the work; it holds one round at most.
var Sink []int

// defect is the version with the problem: each round appends from empty, so the runtime grows the array again and again. The append is
// the line the report points to, with the growslice subtype.
func defect(ctx context.Context) {
	for ctx.Err() == nil {
		var buf []int
		for i := range size {
			buf = append(buf, i)
		}
		Sink = buf
	}
}

// corrected allocates the buffer once with make and resets its length on each round.
func corrected(ctx context.Context) {
	buf := make([]int, 0, size)
	for ctx.Err() == nil {
		buf = buf[:0]
		for i := range size {
			buf = append(buf, i)
		}
	}
	Sink = buf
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-mem-alloc-churn", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU, report.KindHeap}, Pair: []report.Kind{report.KindHeap}, PairGap: 500 * time.Millisecond})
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
