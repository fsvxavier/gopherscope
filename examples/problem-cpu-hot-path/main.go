// File main.go holds the problem-cpu-hot-path example (ADR-0021 item 2, RFC-0016 §3): a loop that takes the CPU of the window in one
// function of this package, and its corrected version run with -fixed.

// Command problem-cpu-hot-path plants a hot loop in package main, runs one CPU session of the library on it and prints the findings.
// With -fixed it runs the corrected version. With -record it writes report.json into the directory given, as RFC-0016 §5 R5 asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// Hot spins a multiplicative generator until ctx ends, and returns its state. It is the defect: the loop takes nearly all the CPU of the
// window, so the report points to its line. The loop checks ctx once every 65536 rounds, so a window ends within microseconds of its deadline.
//
//go:noinline
func Hot(ctx context.Context) uint64 {
	x := uint64(1)
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			x = x*6364136223846793005 + 1442695040888963407
		}
	}
	return x
}

// hotDepth is the number of calls between run and Hot. It is more than cpu.busy_max_depth (4, RFC-0004 §5 R6), so the stack below the
// loop is too deep for cpu.busy_loop, and cpu.hot_path is the rule that reports the samples.
const hotDepth = 6

// deep calls Hot through n frames of its own, so that the stack below Hot is hotDepth deep.
//
//go:noinline
func deep(ctx context.Context, n int) uint64 {
	if n == 0 {
		return Hot(ctx)
	}
	return deep(ctx, n-1)
}

// defect is the version with the problem: all its CPU time goes to Hot, through hotDepth frames, until the window ends.
func defect(ctx context.Context) {
	runtime.KeepAlive(deep(ctx, hotDepth))
}

// corrected does the same arithmetic once, in a bounded loop outside any hot path, and then waits for the window to end.
func corrected(ctx context.Context) {
	x := uint64(1)
	for i := 0; i < 1<<16; i++ {
		x = x*6364136223846793005 + 1442695040888963407
	}
	runtime.KeepAlive(x)
	<-ctx.Done()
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-cpu-hot-path", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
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
