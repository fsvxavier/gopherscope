// File doc.go holds the package comment of the deadlock-ab sample.

// Package deadlockab is the sample of the conc.deadlock case: two goroutines take two mutexes in opposite orders and deadlock, and fifty
// more wait for the first mutex behind them, with its corrected version that takes the mutexes in one order (RFC-0006 §9 T4; PRJ-08 §3).
// It is internal to the module (ADR-0017).
package deadlockab
