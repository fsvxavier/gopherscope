// File doc.go holds the package comment of the jsonheavy sample.

// Package jsonheavy is a sample program of the test bench: a request loop that encodes the same large structure with encoding/json on
// every round, with its corrected version that encodes it once. It registers itself under the name jsonheavy (RFC-0004 §9 T2;
// PRJ-08 §3), and the harness and tools/record reach it through testprog.Get.
package jsonheavy
