// File doc.go holds the package comment of the gcheavy sample.

// Package gcheavy is the sample of rt.gc_latency (RFC-0008 §9 T4): a loop that allocates short-lived buffers over a large live set with
// GOGC=10, so the collector runs back to back. Its corrected version reuses one buffer.
package gcheavy
