// File main.go is the library example (ADR-0020, RFC-0001 §4.1): it plants a busy loop in package main, runs one session of the
// library on it and prints the findings. The library excludes the frames of its own module, not those of this program, so the
// loop shows.

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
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

func main() {
	s, err := gopherscope.New(gopherscope.WithLang("en-US"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go spin(ctx)
	r, err := s.Run(ctx, collector.Recipe{Name: "library", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, f := range r.Findings {
		fmt.Printf("%s %s:%d\n", f.Code, f.Location.File, f.Location.Line)
	}
}
