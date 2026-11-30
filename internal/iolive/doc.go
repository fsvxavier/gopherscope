// File doc.go holds the package comment of iolive.

// Package iolive holds the live tests of the I/O rules, io.slow_external_call and io.conn_pool_starvation (RFC-0007 §9 T1 and T3). A live
// test runs a sample program of the test bench under runtime/pprof and checks the findings of the rules against its marks. The tests
// sit in their own package, beside internal/conclive, so that detector/ioint stays fast and each run keeps its own timeout of 30 s.
package iolive
