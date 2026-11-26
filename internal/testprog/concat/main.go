// File main.go holds the concat sample: the defective version grows a string with += on every step, so each step allocates a copy of
// the whole string; the corrected version appends to a strings.Builder, which grows in place (PRJ-08 §3). Both restart at bound bytes,
// so the memory they use stays flat for the whole window.

package concat

import (
	"context"
	"strings"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// piece is what each step adds; bound is the size at which a version starts again, which keeps every copy below 64 KiB.
const (
	piece = "gopherscope "
	bound = 64 << 10
)

// Sink keeps the result alive, so the compiler cannot drop the work.
var Sink string

// run is the defective version: each += allocates the whole string again.
func run(ctx context.Context) {
	s := ""
	for ctx.Err() == nil {
		if len(s) > bound {
			s = ""
		}
		s += piece // gopherscope:expect mem.string_concat
	}
	Sink = s
}

// fixed is the corrected version: the builder appends in place and restarts at the same bound.
func fixed(ctx context.Context) {
	var b strings.Builder
	for ctx.Err() == nil {
		if b.Len() > bound {
			b.Reset()
		}
		b.WriteString(piece)
	}
	Sink = b.String()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "concat",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/concat/main.go",
	})
}
