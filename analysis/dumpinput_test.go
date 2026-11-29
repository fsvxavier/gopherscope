// Tests of how Load treats goroutine dumps that come without profile bytes, as the CLI collect gives them.

package analysis

import (
	"os"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// TestDumpWithoutProfileNoWarning: a text dump next to a valid profile yields the dump and no "ignored" warning; with no TakenAt
// the later dump wins (the second portrait of collect).
func TestDumpWithoutProfileNoWarning(t *testing.T) {
	cpu, err := os.ReadFile("testdata/hotpath.cpu.go1.27.pprof")
	if err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile("testdata/dump-go1.26.txt")
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile("testdata/dump-go1.27.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Load([]Input{
		{Name: "cpu.pprof", Data: cpu},
		{Name: "goroutine.txt", Kind: report.KindGoroutine, Text: first},
		{Name: "goroutine-2.txt", Kind: report.KindGoroutine, Text: second},
	}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range b.Warnings() {
		if strings.Contains(w, "goroutine") {
			t.Errorf("spurious warning for a text dump: %q", w)
		}
	}
	got, ok := b.Dump()
	if !ok {
		t.Fatal("no dump kept")
	}
	want := parseGoroutineDump(second)
	if len(got.Groups()) != len(want.Groups()) {
		t.Errorf("dump kept has %d groups, want the later dump's %d", len(got.Groups()), len(want.Groups()))
	}
}
