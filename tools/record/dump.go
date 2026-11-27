// File dump.go holds the filter of the goroutine dumps of the I/O samples (RFC-0007 §9; M3 of the review of PR #29). make record runs
// all the samples in one process, so a dump taken for one sample also carries the goroutines of the others; the filter keeps only the
// goroutines of the sample's own package.

package main

import (
	"bytes"
	"strings"
)

// ownDump returns the debug=2 dump text with only the goroutines whose stack has a frame of the package of prog, that is the
// module path, /internal/testprog/, the name of prog and a trailing dot. A goroutine is the header line "goroutine N [...]:" up to the
// next header; blank lines are dropped, and every kept block is written as it was, so the result still parses as a dump.
// The trailing dot keeps a sample named slowhttpx from matching slowhttp.
func ownDump(text []byte, prog string) []byte {
	pkg := "github.com/fsvxavier/gopherscope/internal/testprog/" + prog + "."
	var out bytes.Buffer
	var block []string
	flush := func() {
		if !hasOwnFrame(block, pkg) {
			block = block[:0]
			return
		}
		for _, line := range block {
			out.WriteString(line)
			out.WriteByte('\n')
		}
		out.WriteByte('\n')
		block = block[:0]
	}
	for _, line := range strings.Split(string(text), "\n") {
		if strings.HasPrefix(line, "goroutine ") {
			flush()
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		block = append(block, line)
	}
	flush()
	return out.Bytes()
}

// hasOwnFrame reports whether a function line or a created-by line of block names pkg. The file lines (they start with a tab) are not
// read, so a path that contains the name of the sample does not count.
func hasOwnFrame(block []string, pkg string) bool {
	for _, line := range block {
		if !strings.HasPrefix(line, "\t") && strings.Contains(line, pkg) {
			return true
		}
	}
	return false
}
