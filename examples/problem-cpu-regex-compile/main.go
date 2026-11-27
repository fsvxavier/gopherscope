// File main.go holds the problem-cpu-regex-compile example (ADR-0021 item 2, RFC-0016 §3): a loop that compiles the same regular expression on every round.

// Command problem-cpu-regex-compile plants a loop that compiles a regular expression on each round in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// pattern is the expression of the example; the defect is to compile it again on every round.
const pattern = `^item-[0-9]+$`

// sink keeps the lengths alive, so that the compiler cannot drop the compilation.
var sink int

// defect is the version with the problem: each round compiles the pattern, so the time goes to regexp.MustCompile, called from this function.
func defect(ctx context.Context) {
	for ctx.Err() == nil {
		re := regexp.MustCompile(pattern)
		sink += len(re.String())
	}
	runtime.KeepAlive(sink)
}

// compiled is the expression of the corrected version, compiled once when the program starts.
var compiled = regexp.MustCompile(pattern)

// corrected matches with the package variable, so the window has no compilation. MatchString returns no substring, which FindString
// would build.
func corrected(ctx context.Context) {
	for ctx.Err() == nil {
		if compiled.MatchString("item-42") {
			sink++
		}
	}
	runtime.KeepAlive(sink)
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-cpu-regex-compile", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU, report.KindAllocs}})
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
