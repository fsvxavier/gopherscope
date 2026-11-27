// File main.go holds the problem-mem-string-concat example (ADR-0021 item 2, RFC-0016 §3): a string grown with += on each step, so each step copies the whole string.

// Command problem-mem-string-concat plants a string grown with += on each step in package main, runs one CPU or memory session of the library on it and prints the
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

// piece is what each step adds; bound is the size at which the defect starts again, which keeps every copy below 64 KiB.
const (
	piece = "gopherscope "
	bound = 64 << 10
)

// Sink keeps the result alive, so the compiler cannot drop the work.
var Sink string

// defect is the version with the problem: each += allocates a copy of the whole string. The += is the line the report points to.
func defect(ctx context.Context) {
	s := ""
	for ctx.Err() == nil {
		if len(s) > bound {
			s = ""
		}
		s += piece
	}
	Sink = s
}

// corrected appends to a byte slice allocated once, with room for the bound, and restarts its length at the same bound. The loop
// allocates nothing, runs a bounded number of times, and then waits for the window to end.
func corrected(ctx context.Context) {
	buf := make([]byte, 0, bound+len(piece))
	for i := 0; i < 1<<20; i++ {
		if len(buf) > bound {
			buf = buf[:0]
		}
		buf = append(buf, piece...)
	}
	Sink = string(buf)
	<-ctx.Done()
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The test of the example
// calls it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang), gopherscope.WithThresholds(detector.Thresholds{"mem.concat_min_objects": 1e4}))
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-mem-string-concat", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU, report.KindHeap}, Pair: []report.Kind{report.KindHeap}, PairGap: 500 * time.Millisecond})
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
