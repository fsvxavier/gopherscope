// File main.go is the example of a detector of the user (BE-F4-002, RFC-0003 §4.1): it plants a busy function in package main, runs one
// session with the detector acme.big_response registered by WithDetectors, and prints its findings.

// Command custom-detector runs one session of the library with a detector of the user on a busy function planted in this package, and
// prints the findings. With -record it writes output/report.json and output/report.html (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// render is the defect: it keeps one core busy until ctx ends, so its flat cpu time passes the threshold of the rule.
func render(ctx context.Context) uint64 {
	var n uint64
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			n = n*6364136223846793005 + 1442695040888963407
		}
	}
	return n
}

// scenario runs one session of two seconds with the detector of the user, one renderer per core, and returns its report. The test of the
// example calls it too.
func scenario(lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang), gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for range runtime.GOMAXPROCS(0) {
		go render(ctx)
	}
	return s.Run(context.Background(), collector.Recipe{Name: "custom-detector", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
}

func main() {
	record := flag.String("record", "", "write report.json and report.html into this directory and exit")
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
		fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
	}
}
