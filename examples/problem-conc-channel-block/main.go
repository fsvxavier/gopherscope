// File main.go holds the problem-conc-channel-block example (ADR-0021 item 2, RFC-0016 §3): producers that send on an unbuffered channel to a
// slow consumer, so they wait on every send. The corrected version buffers the channel and paces the producers, and runs with -fixed.

// Command problem-conc-channel-block runs producers on a channel in package main, runs one session of the library on them and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given, as RFC-0016 §5 R5 asks.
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
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// producers is how many goroutines send; slow and fast are the time the consumer takes per item in each version; pace is the pause of a
// paced producer between two sends. With four producers and a consumer at 5 ms an item, the producers wait for most of the window.
const (
	producers = 4
	slow      = 5 * time.Millisecond
	fast      = time.Millisecond
	pace      = 10 * time.Millisecond
)

// produce is the defect: it sends as fast as it can on an unbuffered channel, so each send waits for the consumer. Its send line is the
// one the report points to.
func produce(ctx context.Context, ch chan<- int) {
	for i := 0; ctx.Err() == nil; i++ {
		ch <- i
	}
}

// consume is the defect's consumer: it takes one item in slow, so the producers wait on it.
func consume(ch <-chan int) {
	for range ch {
		time.Sleep(slow)
	}
}

// produceFixed is the corrected producer: it sends, then waits pace before the next send, so the buffer is never full.
func produceFixed(ctx context.Context, ch chan<- int) {
	for i := 0; ctx.Err() == nil; i++ {
		ch <- i
		time.Sleep(pace)
	}
}

// consumeFast is the corrected consumer: it takes one item in fast.
func consumeFast(ch <-chan int) {
	for range ch {
		time.Sleep(fast)
	}
}

// scenario runs one session of two seconds, with the defect or the corrected version, and returns its report. The producers stop when the
// window ends; the consumer ends when the channel is closed after they have all returned. The test of the example calls it too, so the
// test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := make(chan int)
	if fixed {
		ch = make(chan int, 64)
	}
	var wg sync.WaitGroup
	for range producers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if fixed {
				produceFixed(ctx, ch)
			} else {
				produce(ctx, ch)
			}
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	consumed := make(chan struct{})
	go func() {
		defer close(consumed)
		if fixed {
			consumeFast(ch)
		} else {
			consume(ch)
		}
	}()
	r, err := s.Run(context.Background(), collector.Recipe{
		Name:    "problem-conc-channel-block",
		Window:  2 * time.Second,
		Kinds:   []report.Kind{report.KindBlock},
		Pair:    []report.Kind{report.KindBlock},
		PairGap: time.Second,
	})
	cancel()
	<-consumed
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
