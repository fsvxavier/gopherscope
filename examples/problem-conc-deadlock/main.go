// File main.go holds the problem-conc-deadlock example (ADR-0021 item 2, RFC-0016 §3): two goroutines that take two mutexes in opposite
// orders and stay blocked on each other, and fifty more that wait for the first mutex behind them. The corrected version runs with -fixed.

// Command problem-conc-deadlock plants a deadlock of two mutexes in package main, runs one goroutine session of the library on it and
// prints the findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given, as
// RFC-0016 §5 R5 asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// victims is how many goroutines wait for the first mutex of the pair.
const victims = 50

// step is the time the pair waits between its two locks, so that each one holds its first mutex before the other asks for it.
const step = 20 * time.Millisecond

// wait is a victim of the defect: it waits for a, which the pair holds for good. Its Lock line is the one the report points to.
func wait(a *sync.Mutex) {
	a.Lock()
	a.Unlock()
}

// deadlock starts the defect: one goroutine takes a then b, the other b then a, so they deadlock; then the victims wait for a. It returns
// once the victims are blocked. Nothing releases the goroutines: an Unlock from outside the pair leaves the pair's own Unlock calls
// unbalanced, and an unbalanced Unlock is fatal (README, Expected output).
func deadlock() {
	var a, b sync.Mutex
	go func() {
		a.Lock()
		time.Sleep(step)
		b.Lock()
		b.Unlock()
		a.Unlock()
	}()
	go func() {
		b.Lock()
		time.Sleep(step)
		a.Lock()
		a.Unlock()
		b.Unlock()
	}()
	time.Sleep(2 * step)
	for range victims {
		go wait(&a)
	}
	time.Sleep(step) // the victims block before the snapshot is taken: a goroutine-only recipe takes it at once
}

// corrected runs the same goroutines with one lock order: each takes a, then b, and ends. It returns when they have all ended, so the
// snapshot that follows finds none of them waiting.
func corrected() {
	var a, b sync.Mutex
	var wg sync.WaitGroup
	for range victims + 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.Lock()
			b.Lock()
			b.Unlock()
			a.Unlock()
		}()
	}
	wg.Wait()
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The threshold
// conc.stuck_min_minutes is 0 here, not the default 1: a snapshot taken at once cannot show a minute of wait (README, Expected output). The test
// of the example calls it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	th := detector.DefaultThresholds()
	th["conc.stuck_min_minutes"] = 0
	s, err := gopherscope.New(gopherscope.WithLang(lang), gopherscope.WithThresholds(th))
	if err != nil {
		return nil, err
	}
	if fixed {
		corrected()
	} else {
		deadlock()
	}
	return s.Run(context.Background(), collector.Recipe{Name: "problem-conc-deadlock", Window: 2 * time.Second, Kinds: []report.Kind{report.KindGoroutine}})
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
