// File main.go holds the problem-cpu-busy-loop example (ADR-0021 item 2, RFC-0016 §3): a loop without any wait that keeps one core busy, called from a shallow stack.

// Command problem-cpu-busy-loop plants a loop that never waits and keeps one core busy in a shallow stack in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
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

// Spin keeps one core busy until ctx ends, and returns its counter. It is the defect: nothing in the loop waits, so the goroutine never
// parks, and the stack is shallow enough for the rule of the busy loop (RFC-0004 §5 R6).
//
//go:noinline
func Spin(ctx context.Context) uint64 {
	var n uint64
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			n = n*6364136223846793005 + 1442695040888963407
		}
	}
	return n
}

// defect is the version with the problem: all its CPU time goes to Spin until the window ends.
func defect(ctx context.Context) {
	runtime.KeepAlive(Spin(ctx))
}

// corrected does the same arithmetic in bounded bursts, one per millisecond tick, and waits for the ticker in between, so the goroutine
// is idle most of the window.
func corrected(ctx context.Context) {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	var n uint64
	for {
		select {
		case <-ctx.Done():
			runtime.KeepAlive(n)
			return
		case <-ticker.C:
			for i := 0; i < 1<<16; i++ {
				n = n*6364136223846793005 + 1442695040888963407
			}
		}
	}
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-cpu-busy-loop", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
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
