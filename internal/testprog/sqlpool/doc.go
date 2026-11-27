// File doc.go holds the package comment of the sql-pool sample.

// Package sqlpool is the sample of io.conn_pool_starvation for database/sql (RFC-0007 §9 T2; PRJ-08 §3): 30 goroutines share a pool of
// one connection to a slow in-memory database, and the corrected version sizes the pool to the goroutines. It is internal to the module
// (ADR-0017).
package sqlpool
