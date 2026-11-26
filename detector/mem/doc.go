// File doc.go holds the package comment of detector/mem.

// Package mem is the detection stage (stage 3) for the memory area of the problem catalog (PRJ-04 §3). Rules are specified in RFC-0005, thresholds follow ADR-0013, and the package layout follows ADR-0017 §6.
//
// The package holds mem.leak (RFC-0005 §5 R1, runbook Arch/Runbooks/Backend/mem-leak.md): the memory each allocation site still holds
// between two heap portraits, judged with the thresholds mem.leak_min_growth_bytes, mem.leak_min_growth_ratio and
// mem.leak_critical_bytes_per_hour. A single portrait gives at most an info finding (PRJ-04 §6 rule 2).
package mem
