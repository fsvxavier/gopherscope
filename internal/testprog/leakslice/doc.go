// File doc.go holds the package comment of the leakslice sample.

// Package leakslice is the sample of the mem.leak slice case: a subslice of a large array is kept, so the whole array stays alive,
// with its corrected version, which copies the bytes it keeps (RFC-0005 §9 T2; PRJ-08 §3). It is internal to the module (ADR-0017).
package leakslice
