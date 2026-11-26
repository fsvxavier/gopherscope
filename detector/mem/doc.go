// File doc.go holds the package comment of detector/mem.

// Package mem is the detection stage (stage 3) for the memory area of the problem catalog (PRJ-04 §3). Rules are specified in RFC-0005, thresholds follow ADR-0013, and the package layout follows ADR-0017 §6.
//
// The package holds the five memory rules, each with its guide in Arch/Runbooks/Backend. mem.leak (RFC-0005 §5 R1, mem-leak.md) reads the
// growth of each allocation site between two heap portraits. mem.alloc_churn (R2, mem-alloc-churn.md), mem.read_all (R3, mem-read-all.md),
// mem.heap_escape (R4, mem-heap-escape.md) and mem.string_concat (R5, mem-string-concat.md) read the allocation values of the window. R6
// orders the last four so that a sample is charged once, in the order given by Order.
package mem
