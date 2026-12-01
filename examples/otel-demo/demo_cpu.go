// File demo_cpu.go holds the CPU loads of the demonstration (RFC-0017 §5 R9): one function per code, copied from the problem-cpu-* examples
// (RFC-0016 §3) because the planted defect must stay in package main (ADR-0021 item 4, RFC-0016 I4). Each load runs until its context ends.
// The line with the marker is the one that the finding must point to.

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"regexp"
	"runtime"
)

// demoBusyLoop keeps one core busy until ctx ends, with no wait in its loop. Copied from problem-cpu-busy-loop (Spin): the stack is shallow,
// so the busy-loop rule (RFC-0004 §5 R6) reports the line.
//
//go:noinline
func demoBusyLoop(ctx context.Context, done func()) {
	defer done()
	var n uint64
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			n = n*6364136223846793005 + 1442695040888963407 // gopherscope:expect cpu.busy_loop
		}
	}
	runtime.KeepAlive(n)
}

// demoHotDepth is the number of calls between demoHotPath and demoHot. It is more than cpu.busy_max_depth (4, RFC-0004 §5 R6), so the rule of the
// busy loop does not claim these samples and cpu.hot_path does. Copied from problem-cpu-hot-path.
const demoHotDepth = 6

// demoHot spins a multiplicative generator until ctx ends. It is the defect of cpu.hot_path: the loop takes the CPU of the window.
//
//go:noinline
func demoHot(ctx context.Context) uint64 {
	x := uint64(1)
	for ctx.Err() == nil {
		for i := 0; i < 1<<16; i++ {
			x = x*6364136223846793005 + 1442695040888963407 // gopherscope:expect cpu.hot_path
		}
	}
	return x
}

// demoHotDeep calls demoHot through n frames of its own.
//
//go:noinline
func demoHotDeep(ctx context.Context, n int) uint64 {
	if n == 0 {
		return demoHot(ctx)
	}
	return demoHotDeep(ctx, n-1)
}

// demoHotPath is the load of cpu.hot_path: it calls demoHot through demoHotDepth frames until ctx ends.
func demoHotPath(ctx context.Context, done func()) {
	defer done()
	runtime.KeepAlive(demoHotDeep(ctx, demoHotDepth))
}

// demoLogger writes to io.Discard: the handler still formats each line, which is the cost of the load (problem-cpu-logging).
var demoLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// demoLogBatch is the number of lines that demoLogging writes before it checks the window again.
const demoLogBatch = 1 << 10

// demoLogging writes one log line per item on the hot path until ctx ends (problem-cpu-logging).
func demoLogging(ctx context.Context, done func()) {
	defer done()
	for ctx.Err() == nil {
		for i := 0; i < demoLogBatch; i++ {
			demoLogger.Info("item", "i", i) // gopherscope:expect cpu.logging
		}
	}
}

// demoRecord is one item of the payload of demoSerialize: a few fields, so that the encoder, not the data, is the cost (problem-cpu-serialization).
type demoRecord struct {
	ID    int
	Name  string
	Tags  []string
	Score []float64
}

// demoPayload is built once, when the program starts, so the load measures only the encoding.
var demoPayload = func() []demoRecord {
	out := make([]demoRecord, 512)
	for i := range out {
		out[i] = demoRecord{ID: i, Name: "item", Tags: []string{"a", "b", "c"}, Score: []float64{1.5, 2.5, 3.5, 4.5}}
	}
	return out
}()

// demoSerialize encodes the whole payload again on each round until ctx ends. The call is the line the report points to, because
// encoding/json is not user code.
func demoSerialize(ctx context.Context, done func()) {
	defer done()
	var sink int
	for ctx.Err() == nil {
		b, _ := json.Marshal(demoPayload) // gopherscope:expect cpu.serialization
		sink += len(b)
	}
	runtime.KeepAlive(sink)
}

// demoGCSink keeps each allocation of demoGCPressure alive until the next one; only that load writes it.
var demoGCSink []byte

// demoGCLive returns 1<<18 pointers to 64-byte objects: a live set that each collection has to mark (problem-cpu-gc-pressure).
func demoGCLive() []*[64]byte {
	out := make([]*[64]byte, 1<<18)
	for i := range out {
		out[i] = new([64]byte)
	}
	return out
}

// demoGCPressure allocates a 256-byte slice on each step, over the live set, until ctx ends. The allocation is the line the report points to.
func demoGCPressure(ctx context.Context, done func()) {
	defer done()
	live := demoGCLive()
	for ctx.Err() == nil {
		for i := 0; i < 1<<12; i++ {
			demoGCSink = make([]byte, 256) // gopherscope:expect cpu.gc_pressure
		}
	}
	runtime.KeepAlive(demoGCSink)
	runtime.KeepAlive(live)
}

// demoPattern is the expression that demoRegexCompile compiles on each round (problem-cpu-regex-compile).
const demoPattern = `^item-[0-9]+$`

// demoRegexSink keeps the lengths alive; only demoRegexCompile writes it.
var demoRegexSink int

// demoRegexCompile compiles the same expression on each round until ctx ends, so the time goes to regexp.MustCompile.
func demoRegexCompile(ctx context.Context, done func()) {
	defer done()
	for ctx.Err() == nil {
		re := regexp.MustCompile(demoPattern) // gopherscope:expect cpu.regex_compile
		demoRegexSink += len(re.String())
	}
	runtime.KeepAlive(demoRegexSink)
}
