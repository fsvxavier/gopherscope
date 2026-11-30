// File doc.go holds the package comment of the leakmap sample.

// Package leakmap is the sample of the mem.leak map case: a package-level map that gets one entry per step and never drops one, with
// its corrected version, which keeps the map bounded (RFC-0005 §9 T1; PRJ-08 §3). It is internal to the module (ADR-0017).
package leakmap
