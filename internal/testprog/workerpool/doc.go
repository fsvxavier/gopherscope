// File doc.go holds the package comment of the workerpool sample.

// Package workerpool is the sample of the conc.goroutine_leak negative case: a pool of idle workers parked on a receive, which is not a
// leak and must never give the rule above low (RFC-0006 §9 T3; PRJ-08 §3). It is internal to the module (ADR-0017).
package workerpool
