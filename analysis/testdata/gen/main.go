// File main.go is the reproducible generator of the recorded fixtures in analysis/testdata: it runs a fixed workload under runtime/pprof and writes one profile. It is not built by ./... (testdata is ignored) and is run by hand with go run.
// Regenerate from the repository root, one profile per command: go run ./analysis/testdata/gen -kind cpu -o analysis/testdata/cpu.go1.27.pprof,
// and go run ./analysis/testdata/gen -kind heap -o analysis/testdata/heap.go1.27.pprof. The heap profile is the same on every run; the CPU
// values vary per run and only their order is stable. Then rewrite the matching .top.txt by hand, with the commands on its first lines.

package main

import (
	"flag"
	"log"
	"os"
	"runtime"
	"runtime/pprof"
)

// sink keeps the CPU workload from being optimized away.
var sink uint64

// keep holds the heap workload alive so that the heap profile sees it in use.
var keep [][]byte

// Each CPU function runs its own xorshift loop, so the samples are attributed to it as flat time.
// The five run 5, 4, 3, 2 and 1 units of work, so their flat shares differ and no two tie.
// unit is the number of rounds per unit of work; it sets the run to a few seconds.
const unit = 60_000_000

//go:noinline
func workA() {
	x := uint64(1)
	for i := 0; i < 5*unit; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	sink += x
}

//go:noinline
func workB() {
	x := uint64(1)
	for i := 0; i < 4*unit; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	sink += x
}

//go:noinline
func workC() {
	x := uint64(1)
	for i := 0; i < 3*unit; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	sink += x
}

//go:noinline
func workD() {
	x := uint64(1)
	for i := 0; i < 2*unit; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	sink += x
}

//go:noinline
func workE() {
	x := uint64(1)
	for i := 0; i < 1*unit; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	sink += x
}

// The five heap functions keep 6, 5, 4, 3 and 2 blocks of 4 MiB, so their inuse_space differs.

//go:noinline
func allocA() {
	for i := 0; i < 6; i++ {
		keep = append(keep, make([]byte, 4<<20))
	}
}

//go:noinline
func allocB() {
	for i := 0; i < 5; i++ {
		keep = append(keep, make([]byte, 4<<20))
	}
}

//go:noinline
func allocC() {
	for i := 0; i < 4; i++ {
		keep = append(keep, make([]byte, 4<<20))
	}
}

//go:noinline
func allocD() {
	for i := 0; i < 3; i++ {
		keep = append(keep, make([]byte, 4<<20))
	}
}

//go:noinline
func allocE() {
	for i := 0; i < 2; i++ {
		keep = append(keep, make([]byte, 4<<20))
	}
}

// main writes the CPU or the heap profile of the fixed workload to -o.
func main() {
	kind := flag.String("kind", "cpu", "cpu or heap")
	out := flag.String("o", "", "output file")
	flag.Parse()
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	switch *kind {
	case "cpu":
		if err := pprof.StartCPUProfile(f); err != nil {
			log.Fatal(err)
		}
		for _, w := range []func(){workA, workB, workC, workD, workE} {
			w()
		}
		pprof.StopCPUProfile()
	case "heap":
		allocA()
		allocB()
		allocC()
		allocD()
		allocE()
		runtime.GC()
		if err := pprof.WriteHeapProfile(f); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("kind desconhecido: %q", *kind)
	}
	// A failed close can leave a truncated profile behind, so it is checked, not deferred.
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	runtime.KeepAlive(sink)
}
