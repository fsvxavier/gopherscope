// File doc.go holds the package comment of the churn sample.

// Package churn is the sample of the mem.alloc_churn growslice case: a slice built from empty on every round, which allocates the arrays
// of each growth and keeps none of them, with its corrected version, which allocates the buffer once (RFC-0005 §9 T3; PRJ-08 §3). It is
// internal to the module (ADR-0017).
package churn
