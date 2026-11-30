// File doc.go holds the package comment of the live tests of the hot-path rules.

// Package hotpath holds the live tests of cpu.hot_path and cpu.busy_loop: the hotpath and busyloop samples, each in its defective and its
// corrected version, run under runtime/pprof for Window (RFC-0004 §9 T1, T6). It is a test-only package (BE-F1-007, review M1 of PR #19).
package hotpath
