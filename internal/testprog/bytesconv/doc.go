// File doc.go holds the package comment of the bytesconv sample.

// Package bytesconv is the sample of the mem.alloc_churn conversion case: a []byte converted to string on every round, whose copies are
// never kept, with its corrected version, which compares the bytes in place (RFC-0005 §9 T4; PRJ-08 §3). It is internal to the module
// (ADR-0017).
package bytesconv
