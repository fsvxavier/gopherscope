// File doc.go holds the package comment of the escape sample.

// Package escape is the sample of the mem.heap_escape case: a small struct returned by pointer on every round, with its corrected version,
// which returns it by value (RFC-0005 §9 T7; PRJ-08 §3). It is internal to the module (ADR-0017).
package escape
