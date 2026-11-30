// File doc.go holds the package comment of the gcpressure sample.

// Package gcpressure is a sample program of the test bench: a loop that allocates a small slice on every round and drops it at
// once, so that the allocator and the collector take most of the CPU, with its corrected version that allocates nothing in its loop. It registers
// itself under the name gcpressure (RFC-0004 §9 T4; PRJ-08 §3), and the harness and tools/record reach it through testprog.Get.
package gcpressure
