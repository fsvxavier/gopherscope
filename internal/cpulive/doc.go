// File doc.go holds the package comment of cpulive.

// Package cpulive holds the helpers of the live tests of the cpu rules. A live test runs a sample program of the test bench under
// runtime/pprof and checks the findings of the cpu rules against its marks (RFC-0004 §9; PRJ-08 §3). The tests sit in one package per
// group of samples, beside this one, so that each package runs under its own timeout of 30 s (BE-F1-007, review M1 of PR #19).
package cpulive
