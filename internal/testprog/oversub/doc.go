// File doc.go holds the package comment of the oversub sample.

// Package oversub is the sample of rt.sched_latency (RFC-0008 §9 T5): 64 goroutines of CPU work on two processors, so the runnable
// goroutines wait long for a processor. Its corrected version runs a pool of two workers.
package oversub
