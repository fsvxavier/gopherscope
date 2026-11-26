// File main.go holds the regexloop sample: a planted regex compilation in a loop that the harness profiles live, and its corrected
// version (RFC-0004 §9 T3; PRJ-08 §3).

package regexloop

import (
	"context"
	"regexp"
	"runtime"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// pattern is the expression of the sample; the defect is to compile it again on every round. It is anchored, so that matching takes the
// one-pass path: an unanchored match under -race allocated about 12 KB a call, and the collector took a fifth of the CPU (BE-F1-007).
const pattern = `^item-[0-9]+$`

// sink keeps the lengths alive, so that the compiler cannot drop the compilation.
var sink int

// run is the defective version: each round compiles the pattern. The marked line is the call that the analysis must point to.
func run(ctx context.Context) {
	for ctx.Err() == nil {
		re := regexp.MustCompile(pattern) // gopherscope:expect cpu.regex_compile
		sink += len(re.String())
	}
	runtime.KeepAlive(sink)
}

// compiled is the expression of the corrected version, compiled once when the package loads.
var compiled = regexp.MustCompile(pattern)

// fixed is the corrected version: it matches with the package variable, so the window has no compilation. MatchString returns no
// substring, which FindString would build.
func fixed(ctx context.Context) {
	for ctx.Err() == nil {
		if compiled.MatchString("item-42") {
			sink++
		}
	}
	runtime.KeepAlive(sink)
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "regexloop",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/regexloop/main.go",
	})
}
