// File main.go holds the analyze-offline example (ADR-0020 item 8, RFC-0016 §3): the library analyzes a CPU profile that was taken
// before, from a file, with Scope.Analyze, and does not collect anything itself.

// Command analyze-offline analyzes a CPU profile already taken, from input/cpu.pb.gz, and prints the findings. With -collect DIR it
// takes that profile first, from a program with a planted hot loop, and writes it into DIR; the example commits the result under
// input/, so the analysis does not need the collection to run. With -record it writes report.json into the directory given.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// window is how long the profile was taken. Scope.Analyze gives the cpu rules the longest duration of its inputs (RFC-0004 §5 R6), so it is
// stated here, as the profile file does not carry it.
const window = 2 * time.Second

// profileFile is the name of the profile inside the input directory.
const profileFile = "cpu.pb.gz"

// Hot spins a multiplicative generator until ctx ends. It is the defect that the collection takes: the loop is in package main, so the
// profile names this file.
//
//go:noinline
func Hot(ctx context.Context) uint64 {
	x := uint64(1)
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			x = x*6364136223846793005 + 1442695040888963407
		}
	}
	return x
}

// hotDepth is the number of calls between collect and Hot: more than cpu.busy_max_depth (RFC-0004 §5 R6), so the rule of the hot path
// gives the finding and not the rule of the busy loop.
const hotDepth = 6

// deep calls Hot through n frames of its own, so that the stack below Hot is hotDepth deep.
//
//go:noinline
func deep(ctx context.Context, n int) uint64 {
	if n == 0 {
		return Hot(ctx)
	}
	return deep(ctx, n-1)
}

// collect runs the defect for the window with the Go CPU profiler and writes the profile into dir.
func collect(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("collect: %w", err)
	}
	f, err := os.Create(filepath.Join(dir, profileFile))
	if err != nil {
		return fmt.Errorf("collect: %w", err)
	}
	defer func() { _ = f.Close() }()
	if err := pprof.StartCPUProfile(f); err != nil {
		return fmt.Errorf("collect: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), window)
	defer cancel()
	_ = deep(ctx, hotDepth)
	pprof.StopCPUProfile()
	return nil
}

// analyzeFile reads the committed profile from dir and analyzes it with the library, without taking a profile.
func analyzeFile(dir string) (*report.Report, error) {
	data, err := os.ReadFile(filepath.Join(dir, profileFile))
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	s, err := gopherscope.New(gopherscope.WithLang("en-US"))
	if err != nil {
		return nil, err
	}
	return s.Analyze(context.Background(), []analysis.Input{{Kind: report.KindCPU, Name: "cpu", Data: data, Duration: window}})
}

func main() {
	collectDir := flag.String("collect", "", "take the profile of the defect into this directory, then exit")
	record := flag.String("record", "", "write report.json into this directory and exit")
	flag.Parse()
	if *collectDir != "" {
		if err := collect(*collectDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	r, err := analyzeFile("input")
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
