//go:build integration

// File summary_integration_test.go holds the test of constant memory (RFC-0008 §3): Summarize keeps the summary, not the events.
// It generates a 50 MiB trace, so it runs under the integration tag only (make integration).

package tracex

import (
	"bytes"
	"context"
	"runtime"
	"testing"
)

// TestConstantMemory: the heap retained after Summarize of a 50 MiB trace (4 MiB under -race, see constMemTraceBytes) stays below 8 MiB,
// with the input held in memory.
func TestConstantMemory(t *testing.T) {
	data := genTrace(t, constMemTraceBytes)
	r := bytes.NewReader(data)
	before := heapInUse()
	s, err := Summarize(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	after := heapInUse()
	const budget = 8 << 20
	if retained := int64(after) - int64(before); retained > budget {
		t.Errorf("retained %d bytes after Summarize of %d bytes; want < %d (summary of %d events)", retained, len(data), budget, s.EventsRead)
	}
	runtime.KeepAlive(data)
}

// heapInUse returns the bytes of live heap after a collection, so the difference between two readings is what is retained.
func heapInUse() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
