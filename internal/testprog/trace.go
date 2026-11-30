// File trace.go collects the execution trace of a sample for the rules of trace (RFC-0008 §5 R1 to R3; PRJ-08 §3). It is the trace
// counterpart of Collect, which takes no trace: the window is at most maxWindow, as for the other kinds.

package testprog

import (
	"bytes"
	"context"
	"runtime"
	"runtime/trace"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// CollectTrace runs the defective version of p, or the corrected one when fixed is true, for window under runtime/trace, and returns
// the trace as one analysis.Input of kind trace. It fails the test when the window is out of range, when a trace is already running
// in the process, or when the program is still running collectGrace after its window (it ignored its context).
// Example: a window of 2 s gives a trace of about 2 s whose Data tracex.Summarize reads.
func CollectTrace(t testing.TB, p Program, fixed bool, window time.Duration) analysis.Input {
	t.Helper()
	if window <= 0 || window > maxWindow {
		t.Fatalf("janela de %v fora do limite de 0 a %v (PRJ-08 §2)", window, maxWindow)
	}
	run := p.Run
	if fixed {
		run = p.Fixed
	}
	if run == nil {
		t.Fatalf("programa %s sem a versão pedida", p.Name)
	}
	if p.Procs > 0 {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(p.Procs))
	}
	var buf bytes.Buffer
	if err := trace.Start(&buf); err != nil {
		t.Fatalf("trace: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), window)
	defer cancel()
	done := make(chan struct{})
	go func() {
		run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(window + collectGrace):
		trace.Stop()
		t.Fatalf("programa %s ainda roda %v depois da janela (ignorou o contexto)", p.Name, collectGrace)
	}
	trace.Stop()
	return analysis.Input{Kind: report.KindTrace, Name: string(report.KindTrace), Data: buf.Bytes(), TakenAt: time.Now(), Duration: window}
}
