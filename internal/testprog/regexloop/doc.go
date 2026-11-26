// File doc.go holds the package comment of the regexloop sample.

// Package regexloop is a sample program of the test bench: a request loop that compiles a regular expression on every round, with its
// corrected version that compiles it once into a package variable. It registers itself under the name regexloop (RFC-0004 §9 T3;
// PRJ-08 §3), and the harness and tools/record reach it through testprog.Get.
package regexloop
