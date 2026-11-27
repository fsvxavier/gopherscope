// File main.go holds the problem-cpu-serialization example (ADR-0021 item 2, RFC-0016 §3): a loop that spends the CPU of the window in JSON encoding.

// Command problem-cpu-serialization plants a loop that encodes the same payload with encoding/json again on each round in package main, runs one CPU or memory session of the library on it and prints the
// findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given (RFC-0016 §5 R5).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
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

// record is one item of the payload: a few fields, so that the encoder, not the data, is the cost.
type record struct {
	ID    int
	Name  string
	Tags  []string
	Score []float64
}

// payload is the structure the defect encodes. It is built once, when the program starts, so the window measures only the encoding.
var payload = buildPayload()

// buildPayload returns 512 records of the same shape.
func buildPayload() []record {
	out := make([]record, 512)
	for i := range out {
		out[i] = record{ID: i, Name: "item", Tags: []string{"a", "b", "c"}, Score: []float64{1.5, 2.5, 3.5, 4.5}}
	}
	return out
}

// sink keeps the lengths alive, so that the compiler cannot drop the encoding.
var sink int

// defect is the version with the problem: each round encodes the whole payload again. The call to json.Marshal below is the line the
// report points to, because encoding/json is not user code and the frame above it is this function.
func defect(ctx context.Context) {
	for ctx.Err() == nil {
		b, _ := json.Marshal(payload)
		sink += len(b)
	}
	runtime.KeepAlive(sink)
}

// corrected encodes the payload once and keeps the bytes. Then it keeps the window busy with work that is not serialization: it sorts
// a slice that is already sorted, so the time goes to the sort package, which no category rule charges.
func corrected(ctx context.Context) {
	b, _ := json.Marshal(payload)
	sink += len(b)
	runtime.KeepAlive(sink)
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
	return s.Run(context.Background(), collector.Recipe{Name: "problem-cpu-serialization", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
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
