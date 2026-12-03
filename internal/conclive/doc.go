// File doc.go holds the package comment of conclive.

// Package conclive holds the live tests of the contention rules, conc.mutex_contention and conc.channel_block (RFC-0006 §9 T5 and T6).
// A live test runs a sample program of the test bench under runtime/pprof and checks the findings of the rules against its marks. The
// tests sit in their own package, beside internal/cpulive, so that they run under their own timeout of 30 s: inside detector/conc the
// live tests of the goroutine rules already take about 17 s under the race detector (BE-F1-013).
package conclive
