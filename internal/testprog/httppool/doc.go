// File doc.go holds the package comment of the http-pool sample.

// Package httppool is the sample of io.conn_pool_starvation for the HTTP transport (RFC-0007 §9 T3; PRJ-08 §3): 30 goroutines share a
// transport with MaxConnsPerHost 1, and the corrected version raises the limit to 30. It is internal to the module (ADR-0017).
package httppool
