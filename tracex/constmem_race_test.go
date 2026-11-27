//go:build integration && race

// File constmem_race_test.go sets the size of the constant-memory trace under the race detector: the reader is an order of magnitude
// slower with -race, and a 50 MiB trace would not fit the 30 s limit of go test. The deviation is recorded in RFC-0008 §10.1.

package tracex

// constMemTraceBytes is the size of the trace that TestConstantMemory reads under -race.
const constMemTraceBytes = 4 << 20
