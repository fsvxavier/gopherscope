// File doc.go holds the package comment of the logspam sample.

// Package logspam is a sample program of the test bench: a loop that writes one structured log line per item, with its corrected
// version that writes one line per tick. It registers itself under the name logspam (RFC-0004 §9 T5; PRJ-08 §3), and the harness and
// tools/record reach it through testprog.Get.
package logspam
