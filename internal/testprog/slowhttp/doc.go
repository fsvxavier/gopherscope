// File doc.go holds the package comment of the slow-http sample.

// Package slowhttp is the sample of io.slow_external_call (RFC-0007 §9 T1; PRJ-08 §3): 80 goroutines wait for an HTTP response from a
// server that takes 5 s to answer, with no deadline, and the corrected version gives each request 100 ms. It is internal to the module
// (ADR-0017).
package slowhttp
