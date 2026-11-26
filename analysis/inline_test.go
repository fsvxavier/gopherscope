// File inline_test.go tests T3 of RFC-0003 §9 on a recorded profile: a function inlined into its caller keeps its own line
// as the site of the sample (R4), and the caller is the next frame, not inlined.

package analysis

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// expectedLines reads testdata/inline.expect.txt: one line number of hot per line of the file, and # starts a comment.
func expectedLines(t *testing.T) map[int]bool {
	t.Helper()
	data, err := os.ReadFile("testdata/inline.expect.txt")
	if err != nil {
		t.Fatalf("ler o gabarito: %v", err)
	}
	lines := make(map[int]bool)
	for _, l := range strings.Split(string(data), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(l))
		if err != nil {
			t.Fatalf("linha do gabarito inválida %q: %v", l, err)
		}
		lines[n] = true
	}
	return lines
}

// TestInlinedLine checks that the samples in the inlined function hot have the site hot at a line of its loop, and that the
// frame after hot is caller, not inlined.
func TestInlinedLine(t *testing.T) {
	data, err := os.ReadFile("testdata/inline.go1.27.pprof")
	if err != nil {
		t.Fatalf("ler o perfil gravado: %v", err)
	}
	v, err := parse(Input{Kind: report.KindCPU, Data: data})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	v.attribute(Options{MainModule: "github.com/fsvxavier/gopherscope"})
	allowed := expectedLines(t)

	hot := 0
	for _, s := range v.samples {
		if len(s.Stack) == 0 || s.Stack[0].Function != "main.hot" {
			continue
		}
		hot++
		if !s.Stack[0].Inlined {
			t.Errorf("main.hot na amostra %d: Inlined = false, quer true (a função foi inlinada)", hot)
		}
		if len(s.Stack) < 2 || s.Stack[1].Function != "main.caller" || s.Stack[1].Inlined {
			t.Errorf("amostra %d: o quadro seguinte não é main.caller sem inlining", hot)
		}
		loc, _, ok := s.Site()
		if !ok || loc.Function != "main.hot" {
			t.Errorf("amostra %d: Site() = %+v, quer main.hot", hot, loc)
			continue
		}
		if !allowed[loc.Line] {
			t.Errorf("amostra %d: linha %d de main.hot fora do gabarito %v", hot, loc.Line, allowed)
		}
	}
	if hot == 0 {
		t.Fatal("nenhuma amostra com main.hot no topo da pilha")
	}
}
