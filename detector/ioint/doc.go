// File doc.go holds the package comment of detector/ioint.

// Package ioint is the detection stage (stage 3) for the I/O area of the problem catalog (PRJ-04 §3.4). Rules are specified in RFC-0007, thresholds follow ADR-0013, and the package layout follows ADR-0017 §6.
//
// The package holds io.slow_external_call (RFC-0007 §5 R1; runbook Arch/Runbooks/Backend/io-slow-external-call.md), read from the goroutine dump: a group waiting in the poller or in the response wait of persistConn.roundTrip, under an HTTP or database/sql call, fires when it is above io.extcall_min_goroutines or has waited at least io.extcall_min_minutes. The server waiting for a request is not counted. The confidence is medium: the profile shows the wait, not the latency of the dependency.
//
// The package holds io.conn_pool_starvation (RFC-0007 §5 R2; runbook Arch/Runbooks/Backend/io-conn-pool.md), read from the goroutine dump: a group waiting in database/sql.(*DB).conn or in the HTTP transport fires when it is above io.pool_min_waiters, with confidence high, because waiting for a connection means none was free.
//
// The package holds io.n_plus_one (RFC-0007 §5 R3; runbook Arch/Runbooks/Backend/io-n-plus-one.md), read from the CPU profile: a caller of the database/sql samples that is not the entry point of the data-access package fires when its share of those samples is above io.nplus_share, and those samples are above io.nplus_min_share of the profile. The confidence is always low.
//
// The thresholds are io.extcall_min_goroutines (50), io.extcall_min_minutes (1), io.pool_min_waiters (10), io.nplus_share (0.60) and io.nplus_min_share (0.10).
package ioint
