// File main.go holds the problem-cpu-logging example (ADR-0021 item 2, RFC-0016 §3): a loop that writes one structured log line per item, on a path that runs all the time.

// Command problem-cpu-logging plants a loop that writes one log line per item on the hot path in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// logger writes to io.Discard: the handler still formats each line, which is the cost the example plants.
var logger = slog.New(slog.NewTextHandler(io.Discard, nil))

// batch is the number of lines that defect writes before it checks the window again.
const batch = 1 << 10

// defect is the version with the problem: each round writes a batch of lines, one per item. The call to logger.Info is the line the
// report points to.
func defect(ctx context.Context) {
	for ctx.Err() == nil {
		for i := 0; i < batch; i++ {
			logger.Info("item", "i", i)
		}
	}
	runtime.KeepAlive(logger)
}

// corrected writes one line and keeps the same CPU work as the defect, without the logging.
func corrected(ctx context.Context) {
	logger.Info("start")
	data := make([]int, 1<<14)
	for ctx.Err() == nil {
		sort.Ints(data)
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-cpu-logging", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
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
