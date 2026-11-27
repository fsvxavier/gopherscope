// File main.go holds the problem-mem-read-all example (ADR-0021 item 2, RFC-0016 §3): a file of 16 MiB read whole into memory on each round, where streaming would do.

// Command problem-mem-read-all plants a call to os.ReadFile on a 16 MiB file, on each round in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// size is the length of the file of each round.
const size = 16 << 20

// Sink keeps the last count alive, so the compiler cannot drop the read.
var Sink int

// prepare writes the file that the rounds read and returns its name; defect removes it.
func prepare() (string, error) {
	f, err := os.CreateTemp("", "gopherscope-example-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(make([]byte, size)); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// defect is the version with the problem: each round holds the whole file in memory. The os.ReadFile call is the line the report points to.
func defect(ctx context.Context) {
	name, err := prepare()
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(name) }()
	for ctx.Err() == nil {
		b, err := os.ReadFile(name)
		if err != nil {
			return
		}
		Sink = len(b)
	}
}

// corrected streams the same file with io.Copy to io.Discard, so only a small buffer is in use at a time.
func corrected(ctx context.Context) {
	name, err := prepare()
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(name) }()
	for ctx.Err() == nil {
		f, err := os.Open(name)
		if err != nil {
			return
		}
		n, err := io.Copy(io.Discard, f)
		_ = f.Close()
		if err != nil {
			return
		}
		Sink = int(n)
	}
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The test of the example
// calls it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang), gopherscope.WithThresholds(detector.Thresholds{"mem.readall_min_bytes": 8 << 20, "mem.leak_min_growth_bytes": 64 << 20}))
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-mem-read-all", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU, report.KindHeap}, Pair: []report.Kind{report.KindHeap}, PairGap: 500 * time.Millisecond, ForceGC: true})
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
