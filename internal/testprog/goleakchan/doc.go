// File doc.go holds the package comment of the goleak-chan sample.

// Package goleakchan is the sample of the conc.goroutine_leak channel case: each step starts a goroutine that sends on its own
// unbuffered channel, which no receiver reads, with its corrected version that selects on the context (RFC-0006 §9 T1; PRJ-08 §3).
// It is internal to the module (ADR-0017).
package goleakchan
