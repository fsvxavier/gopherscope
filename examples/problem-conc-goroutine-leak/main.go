// File main.go holds the problem-conc-goroutine-leak example (ADR-0021 item 2, RFC-0016 §3): a goroutine for each step, blocked on a send
// that nothing receives, so the count of goroutines grows with the window. The corrected version runs with -fixed.

// Command problem-conc-goroutine-leak starts a goroutine for each step, each blocked on a send nothing receives, runs one goroutine
// session of the library on it and prints the findings. With -fixed it runs the corrected version. With -record it writes report.json
// into the directory given, as RFC-0016 §5 R5 asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// step is the period between two goroutines. At 5 ms there are about 200 of them in the second that the pair of snapshots takes.
const step = 5 * time.Millisecond

// send is the defect: it sends on a channel that nothing receives, so the goroutine stays blocked after the window ends.
func send(ch chan<- int) {
	ch <- 1
}

// leak is the version with the problem: one goroutine per step, each blocked in send on its own unbuffered channel, until ctx ends. It
// returns the channels, so that scenario can release the goroutines after the window.
func leak(ctx context.Context) []chan int {
	var chans []chan int
	for ctx.Err() == nil {
		ch := make(chan int)
		chans = append(chans, ch)
		go send(ch)
		time.Sleep(step)
	}
	return chans
}

// corrected is the version without the problem: the channel has room for the one value, so send returns at once and the goroutine ends
// before the next step. It returns no channel to release, because no goroutine is left blocked.
func corrected(ctx context.Context) []chan int {
	for ctx.Err() == nil {
		go send(make(chan int, 1))
		time.Sleep(step)
	}
	return nil
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The goroutines of the
// defect are released after the window, so that the test and the program end with none of them left. The test of the example calls it
// too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	work := leak
	if fixed {
		work = corrected
	}
	chans := make(chan []chan int, 1)
	go func() { chans <- work(ctx) }()
	r, err := s.Run(context.Background(), collector.Recipe{
		Name:    "problem-conc-goroutine-leak",
		Window:  2 * time.Second,
		Kinds:   []report.Kind{report.KindGoroutine},
		Pair:    []report.Kind{report.KindGoroutine},
		PairGap: time.Second,
	})
	cancel()
	for _, ch := range <-chans {
		<-ch // releases the goroutine blocked in send
	}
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
