// File doc.go holds the package comment of the goleak-http sample.

// Package goleakhttp is the sample of the conc.goroutine_leak I/O case: each step starts a request to a server that never answers and
// has no deadline, with its corrected version that sets a timeout on the request (RFC-0006 §9 T2; PRJ-08 §3). It is internal to the
// module (ADR-0017).
package goleakhttp
