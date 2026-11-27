// File main.go is the library example (ADR-0020, RFC-0001 §4.1, RFC-0016 §4.1): it plants a busy loop in package main, runs one session
// of the library on it and prints the findings. The library excludes the frames of its own module, not those of this program, so the
// loop shows.

// Command library runs one session of the GopherScope library on a busy loop planted in this package and prints the findings. With
// -record it writes output/report.json (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// spin is the defect: it keeps one core busy until ctx ends, without waiting.
func spin(ctx context.Context) uint64 {
	var n uint64
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			n = n*6364136223846793005 + 1442695040888963407
		}
	}
	return n
}

// scenario runs one session of two seconds on spin and returns its report. The test of the example calls it too.
func scenario(lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go spin(ctx)
	return s.Run(context.Background(), collector.Recipe{Name: "library", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
}

func main() {
	record := flag.String("record", "", "write report.json into this directory and exit")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	flag.Parse()
	r, err := scenario(*lang)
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
