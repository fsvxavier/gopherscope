// File doc.go holds the package comment of tracex.

// Package tracex reads the runtime execution trace in a stream and keeps only a summary (tracex.Summary) for detector/rt. It is the only package that imports golang.org/x/exp/trace. PRJ-05 §2 does not list it as a pipeline stage; the source is ADR-0007 §2-§3 and §6, governed by ADR-0017 and specified in RFC-0008.
package tracex
