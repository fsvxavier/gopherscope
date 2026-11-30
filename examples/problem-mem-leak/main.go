// File main.go holds the problem-mem-leak example (ADR-0021 item 2, RFC-0016 §3): a map that only grows, with one 256 KiB value added on each step and never removed.

// Command problem-mem-leak plants a package map that gains one entry on each step and never loses one in package main, runs one CPU or memory session of the library on it and prints the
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

// block is the value stored in the map: a 256 KiB array, copied in on each step.
var block [256 << 10]byte

// cache is the retained state of the defect. It is never trimmed, so its in-use space grows for the whole window.
var cache = map[int][256 << 10]byte{}

// step is the period between two entries: 10 ms gives about 100 entries in a 1.5 s window.
const step = 10 * time.Millisecond

// defect is the version with the problem: each step adds an entry that nothing removes. The assignment below is the line the report
// points to, with the map_growth subtype.
func defect(ctx context.Context) {
	for i := 0; ctx.Err() == nil; i++ {
		cache[i] = block
		time.Sleep(step)
	}
}

// bounded is the state of the corrected version: four keys filled at start, overwritten in turn. Filling them here, before any session,
// keeps the first inserts (1 MiB, the growth threshold) out of the window.
var bounded = func() map[int][256 << 10]byte {
	m := map[int][256 << 10]byte{}
	for k := range 4 {
		m[k] = block
	}
	return m
}()

// corrected writes to four keys only, so the map does not grow.
func corrected(ctx context.Context) {
	for i := 0; ctx.Err() == nil; i++ {
		bounded[i%4] = block
		time.Sleep(step)
	}
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The test of the example
// calls it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang), gopherscope.WithThresholds(detector.Thresholds{"mem.leak_min_growth_bytes": 1 << 20}))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	work := defect
	if fixed {
		work = corrected
	}
	// done closes when the worker returns: a worker left running would write into the map of the next session (data race in the test).
	done := make(chan struct{})
	go func() {
		defer close(done)
		work(ctx)
	}()
	// ForceGC: the heap profile is current as of the last GC, so without it the work of an earlier session shows as growth here (RFC-0002 §5 R2).
	r, err := s.Run(context.Background(), collector.Recipe{Name: "problem-mem-leak", Window: 2 * time.Second, Kinds: []report.Kind{report.KindHeap}, Pair: []report.Kind{report.KindHeap}, PairGap: time.Second, ForceGC: true})
	cancel()
	<-done
	return r, err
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
