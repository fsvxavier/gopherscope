// File doc.go holds the package comment of exampletest.

// Package exampletest holds the helpers that every example of examples/ shares: the normalization and recording of its report, the
// checks of its invariants, and the run of the commands of its README (ADR-0020 items 4 and 5, RFC-0016 §3, §5 R4 to R6). It lives in
// the root module, so the examples import it and do not copy it; the examples keep their defect in their own package main (ADR-0021 item 4).
package exampletest
