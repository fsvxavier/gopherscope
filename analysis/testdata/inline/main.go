// File main.go is the reproducible generator of analysis/testdata/inline.go1.27.pprof: caller loops over hot, which the compiler inlines into caller (RFC-0003 §9 T3). It is not built by ./... (testdata is ignored) and is run by hand with go run -trimpath.

package main

import (
	"flag"
	"log"
	"os"
	"runtime/pprof"
)

// sink keeps the result of the workload alive, so that the loop is not removed.
var sink uint64

// hot makes no calls and has a small body, so the compiler inlines it into caller (check with go build -gcflags=-m).
func hot(i uint64) uint64 {
	x := i
	for k := 0; k < 64; k++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	return x
}

// caller stays out of line, so that its frame is the one that receives the inlined hot.
//
//go:noinline
func caller(n uint64) {
	var s uint64
	for i := uint64(0); i < n; i++ {
		s += hot(i)
	}
	sink += s
}

// main writes the CPU profile of the fixed workload to -o.
func main() {
	out := flag.String("o", "", "output file")
	flag.Parse()
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := pprof.StartCPUProfile(f); err != nil {
		log.Fatal(err)
	}
	caller(60_000_000)
	pprof.StopCPUProfile()
}
