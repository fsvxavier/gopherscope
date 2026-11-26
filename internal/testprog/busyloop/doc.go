// File doc.go holds the package comment of the busyloop sample.

// Package busyloop is the sample program of cpu.busy_loop: a user loop that spins on one core with no wait, planted in Spin,
// with its corrected version in fixed. It registers itself under the name busyloop, and the harness and tools/record reach it
// through testprog.Get (PRJ-08 §3, ADR-0017).
package busyloop
