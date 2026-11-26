// File doc.go holds the package comment of detector/conc.

// Package conc is the detection stage (stage 3) for the concurrency area of the problem catalog (PRJ-04 §3). Rules are specified in RFC-0006, thresholds follow ADR-0013, and the package layout follows ADR-0017 §6.
//
// The package holds conc.goroutine_leak (RFC-0006 §5 R1 and R2, ADR-0008; runbook Arch/Runbooks/Backend/conc-goroutine-leak.md). Its two sources are fused by place: the goroutineleak profile of the runtime, which proves the leak with confidence high when the Go build has it, and the growth of each goroutine group between two goroutine portraits, with confidence medium. The thresholds are conc.leak_high_count, conc.leak_min_growth, conc.leak_min_count and conc.leak_single_count. A single portrait never says growth (PRJ-04 §6 rule 2): it gives at most a low-confidence, info-severity finding when a group is above conc.leak_single_count.
package conc
