//go:build integration

// File summary_integration_test.go holds the tests of constant memory (RFC-0008 §3): Summarize keeps the summary, not the events, and
// the tables it keeps do not grow with the number of goroutines. They generate large traces, so they run under the integration tag
// only (make integration). The measure is the peak of the live heap while Summarize runs, sampled, and not the heap after it returns.

package tracex

import (
	"bytes"
	"context"
	"runtime"
	"runtime/trace"
	"sync"
	"testing"
	"time"

	exptrace "golang.org/x/exp/trace"
)

// memBudget is the growth of the live heap that a summary may cause, whatever the size of the trace (RFC-0008 §3).
const memBudget = 8 << 20

// sampleEvery is how often the peak sampler reads the live heap while Summarize runs.
const sampleEvery = 20 * time.Millisecond

// TestConstantMemory: the peak growth of the live heap during Summarize of a trace of constMemTraceBytes (50 MiB without -race,
// 4 MiB with it) stays below memBudget, with the input held in memory.
func TestConstantMemory(t *testing.T) {
	data := genTrace(t, constMemTraceBytes)
	checkAccumulator(t, data)
	runtime.KeepAlive(data)
}

// TestConstantMemoryManyGoroutines: 100 000 goroutines block on a channel inside the window, so the trace holds an open wait for each.
// The growth of the live heap during Summarize must stay below memBudget: a per-goroutine table would grow with the goroutines
// (RFC-0008 §3, ADR-0007 §3). The test fails on the old code, which kept one stack per blocked goroutine.
func TestConstantMemoryManyGoroutines(t *testing.T) {
	data := genBlockedTrace(t, 100_000)
	checkAccumulator(t, data)
	runtime.KeepAlive(data)
}

// genBlockedTrace starts n goroutines that block on a channel inside a trace window, waits until they are all blocked, and returns
// the trace. The goroutines are released after the window.
func genBlockedTrace(t *testing.T, n int) []byte {
	t.Helper()
	var buf syncBuf
	stop := make(chan struct{})
	var wg sync.WaitGroup
	if err := trace.Start(&buf); err != nil {
		t.Fatal(err)
	}
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-stop
		}()
	}
	time.Sleep(300 * time.Millisecond)
	trace.Stop()
	close(stop)
	wg.Wait()
	return buf.b.Bytes()
}

// checkAccumulator measures the peak growth of the live heap in two runs over data: one that only reads the events with the
// experimental reader, and one that runs Summarize. The difference is what the accumulator keeps: the reader buffers a generation of
// the trace by itself (its growth is logged, not asserted), and the summary must add less than memBudget on top of it.
func checkAccumulator(t *testing.T, data []byte) {
	t.Helper()
	var s *Summary
	var err error
	readerGrowth := peakGrowth(t, func() { drain(t, data) })
	summaryGrowth := peakGrowth(t, func() { s, err = Summarize(context.Background(), bytes.NewReader(data)) })
	if err != nil {
		t.Fatal(err)
	}
	acc := uint64(0)
	if summaryGrowth > readerGrowth {
		acc = summaryGrowth - readerGrowth
	}
	t.Logf("%d bytes, %d events: reader grew the live heap by %d KiB, Summarize by %d KiB, the accumulator by %d KiB",
		len(data), s.EventsRead, readerGrowth>>10, summaryGrowth>>10, acc>>10)
	if acc > memBudget {
		t.Errorf("the accumulator grew the live heap by %d bytes over %d bytes of trace; want < %d", acc, len(data), memBudget)
	}
}

// drain reads every event of data with the experimental reader and drops them.
func drain(t *testing.T, data []byte) {
	t.Helper()
	r, err := exptrace.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := r.ReadEvent(); err != nil {
			return
		}
	}
}

// peakGrowth runs fn while a sampler reads the live heap every sampleEvery, and returns the largest growth of the live heap over
// the reading taken before fn.
func peakGrowth(t *testing.T, fn func()) uint64 {
	t.Helper()
	base := heapInUse()
	stop := make(chan struct{})
	peakCh := make(chan uint64)
	go func() {
		var peak uint64
		tick := time.NewTicker(sampleEvery)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				peakCh <- peak
				return
			case <-tick.C:
				if h := heapInUse(); h > peak {
					peak = h
				}
			}
		}
	}()
	fn()
	close(stop)
	peak := <-peakCh
	if peak <= base {
		return 0
	}
	return peak - base
}

// heapInUse returns the bytes of live heap after a collection, so that the readings compare what is retained, not garbage.
func heapInUse() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
