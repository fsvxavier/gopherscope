// File main.go holds the problem-conc-mutex-contention example (ADR-0021 item 2, RFC-0016 §3): sixteen workers that sleep while they hold
// one mutex, so each waits for the others. The corrected version sleeps outside the lock and runs with -fixed.

// Command problem-conc-mutex-contention runs sixteen workers on one mutex in package main, runs one session of the library on them and
// prints the findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given, as
// RFC-0016 §5 R5 asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// workers is how many goroutines contend for the mutex; hold is how long the defect sleeps while it holds the lock. Sixteen workers on a
// 2 ms hold keep the lock busy for the whole window, so each worker waits for about fifteen others.
const (
	workers = 16
	hold    = 2 * time.Millisecond
)

// critical is the defect: it sleeps while it holds mu, so the other workers queue behind it. Its Unlock line is the one the report points to.
func critical(ctx context.Context, mu *sync.Mutex) {
	for ctx.Err() == nil {
		mu.Lock()
		time.Sleep(hold)
		mu.Unlock()
	}
}

// update is the corrected version: the sleep is outside the lock, and the lock covers only the update, so the contention is rare.
func update(ctx context.Context, mu *sync.Mutex, n *atomic.Int64) {
	for ctx.Err() == nil {
		time.Sleep(hold)
		mu.Lock()
		n.Add(1)
		mu.Unlock()
	}
}

// scenario runs one session of two seconds with the sixteen workers, the defect or the corrected version, and returns its report. The
// workers stop when the window ends and are waited for, so the test and the program end with none of them left. The test of the example
// calls it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The mutex profile is on before the workers start. A window that turns it on after they are contending records almost no
	// contention, and whether it records any depends on the scheduler, so the example sets it first. The library keeps a fraction
	// that the application has set (ADR-0006 §3). It is put back to 0 when the scenario ends.
	runtime.SetMutexProfileFraction(1)
	defer runtime.SetMutexProfileFraction(0)
	var mu sync.Mutex
	var n atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if fixed {
				update(ctx, &mu, &n)
			} else {
				critical(ctx, &mu)
			}
		}()
	}
	r, err := s.Run(context.Background(), collector.Recipe{
		Name:    "problem-conc-mutex-contention",
		Window:  2 * time.Second,
		Kinds:   []report.Kind{report.KindMutex},
		Pair:    []report.Kind{report.KindMutex},
		PairGap: time.Second,
	})
	cancel()
	wg.Wait()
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
