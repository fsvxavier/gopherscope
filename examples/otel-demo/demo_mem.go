// File demo_mem.go holds the memory loads of the demonstration (RFC-0017 §5 R9): one function per code, copied from the problem-mem-* examples
// (RFC-0016 §3) because the planted defect must stay in package main (ADR-0021 item 4, RFC-0016 I4). Each load runs until its context ends,
// releases what it kept before it returns, and carries the marker on the line that the finding must point to.

package main

import (
	"context"
	"os"
	"runtime"
	"time"
)

// demoChurnSize is the number of elements that demoAllocChurn builds from empty on each round.
const demoChurnSize = 16 << 10

// demoChurnSink keeps the last round alive; only demoAllocChurn writes it.
var demoChurnSink []int

// demoAllocChurn builds a slice from empty on each round until ctx ends, so the runtime grows its array again and again. The append is the
// line the report points to (problem-mem-alloc-churn).
func demoAllocChurn(ctx context.Context, done func()) {
	defer done()
	for ctx.Err() == nil {
		var buf []int
		for i := range demoChurnSize {
			buf = append(buf, i) // gopherscope:expect mem.alloc_churn
		}
		demoChurnSink = buf
	}
	runtime.KeepAlive(demoChurnSink)
}

// demoItem is a small struct of two ints, 16 bytes (problem-mem-heap-escape).
type demoItem struct{ ID, N int }

// demoNewItem returns a pointer to a new item, so every call allocates it on the heap. The noinline keeps the allocation in this function.
//
//go:noinline
func demoNewItem(id int) *demoItem {
	return &demoItem{ID: id} // gopherscope:expect mem.heap_escape
}

// demoHeapEscape calls demoNewItem on each round until ctx ends.
func demoHeapEscape(ctx context.Context, done func()) {
	defer done()
	var last *demoItem
	for i := 0; ctx.Err() == nil; i++ {
		last = demoNewItem(i)
	}
	runtime.KeepAlive(last)
}

// demoBlock is the value of each entry of demoCache: a 256 KiB array, copied in on each step (problem-mem-leak).
var demoBlock [256 << 10]byte

// demoCache is the state that demoLeak retains: its entries are never removed while the load runs. Only that load uses it, and the load
// drops it when it ends.
var demoCache = map[int][256 << 10]byte{}

// demoLeak adds one entry to demoCache every 10 ms and never removes one, until ctx ends. The assignment is the line the report points to.
// Then it drops the map, so the session leaves no memory behind (RFC-0017 §5 R9, item 1).
func demoLeak(ctx context.Context, done func()) {
	defer done()
	for i := 0; ctx.Err() == nil; i++ {
		demoCache[i] = demoBlock // gopherscope:expect mem.leak
		time.Sleep(10 * time.Millisecond)
	}
	demoCache = map[int][256 << 10]byte{}
}

// demoReadSize is the length of the file that demoReadAll reads whole on each round.
const demoReadSize = 16 << 20

// demoReadSink keeps the last count alive; only demoReadAll writes it.
var demoReadSink int

// demoReadAll reads a 16 MiB file whole on each round until ctx ends, and removes the file when it ends (problem-mem-read-all). The
// os.ReadFile call is the line the report points to.
func demoReadAll(ctx context.Context, done func()) {
	defer done()
	f, err := os.CreateTemp("", "gopherscope-demo-*")
	if err != nil {
		return
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	_, werr := f.Write(make([]byte, demoReadSize))
	_ = f.Close()
	if werr != nil {
		return
	}
	for ctx.Err() == nil {
		b, err := os.ReadFile(name) // gopherscope:expect mem.read_all
		if err != nil {
			return
		}
		demoReadSink = len(b)
	}
	runtime.KeepAlive(demoReadSink)
}

// demoPiece is what each step of demoStringConcat adds, and demoBound the size at which the string starts again (problem-mem-string-concat).
const (
	demoPiece = "gopherscope "
	demoBound = 64 << 10
)

// demoStringConcat grows a string with += on each step until ctx ends, so each step copies the whole string.
func demoStringConcat(ctx context.Context, done func()) {
	defer done()
	s := ""
	for ctx.Err() == nil {
		if len(s) > demoBound {
			s = ""
		}
		s += demoPiece // gopherscope:expect mem.string_concat
	}
	runtime.KeepAlive(s)
}
