//go:build integration && !race

// File constmem_norace_test.go sets the size of the constant-memory trace without the race detector, as RFC-0008 §9 asks: 50 MiB.

package tracex

// constMemTraceBytes is the size of the trace that TestConstantMemory reads without -race.
const constMemTraceBytes = 50 << 20
