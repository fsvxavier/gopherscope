// File self_test.go checks the self-exclusion of RFC-0003 §5 R7: a sample of the session itself, marked by the pprof label or
// running a frame of the module, leaves the analysis, and a cobaia of internal/testprog stays.

package analysis_test

import (
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

const selfModule = "github.com/fsvxavier/gopherscope"

func selfFrames(fns ...string) []analysistest.Frame {
	var out []analysistest.Frame
	for _, fn := range fns {
		out = append(out, analysistest.Frame{Function: fn, File: "x.go", Line: 1})
	}
	return out
}

// TestSelfExemptKeepsSqltest proves that the in-memory driver of pkg/sqltest is not a session frame. A stack that runs through it
// (main, database/sql, sqltest.spin) is the work of the program, as the stack of a database call is; the exemption that keeps the
// cobaias of internal/testprog keeps this one too (RFC-0003 §10.1, 2026-11-27, BE-F1-018). Before the exemption it was excluded.
func TestSelfExemptKeepsSqltest(t *testing.T) {
	m := analysis.SelfMatcher(selfModule, analysis.SelfExempt(selfModule)...)
	s := analysis.StackSample{Stack: []analysis.Frame{
		{Function: "main.listOrders"},
		{Function: "database/sql.(*DB).QueryContext"},
		{Function: selfModule + "/pkg/sqltest.spin"},
	}}
	if m(s) {
		t.Fatal("a sample through pkg/sqltest was excluded as a session sample")
	}
}

// TestSelfExemptDoesNotLeakSessionFrame proves that the exemption of pkg/sqltest does not rescue a stack that also has a session frame:
// one frame of the session is enough to exclude the sample (RFC-0003 §5 R7).
func TestSelfExemptDoesNotLeakSessionFrame(t *testing.T) {
	m := analysis.SelfMatcher(selfModule, analysis.SelfExempt(selfModule)...)
	s := analysis.StackSample{Stack: []analysis.Frame{
		{Function: selfModule + "/pkg/sqltest.spin"},
		{Function: selfModule + "/collector.(*Runner).Collect"},
	}}
	if !m(s) {
		t.Fatal("a sample with a session frame next to a pkg/sqltest frame was kept")
	}
}

// TestSelfMatcher proves the rule of R7 on each kind of sample: the label, the frames of the module, and the exemption.
func TestSelfMatcher(t *testing.T) {
	m := analysis.SelfMatcher(selfModule, selfModule+"/internal/testprog")
	cases := []struct {
		name string
		s    analysis.StackSample
		want bool
	}{
		{"label gopherscope=1", analysis.StackSample{Labels: map[string][]string{analysis.SelfLabel: {"1"}}}, true},
		{"root package frame", analysis.StackSample{Stack: []analysis.Frame{{Function: selfModule + ".(*Scope).Run"}}}, true},
		{"subpackage frame", analysis.StackSample{Stack: []analysis.Frame{{Function: selfModule + "/collector.(*Runner).Collect"}}}, true},
		{"cobaia is exempt", analysis.StackSample{Stack: []analysis.Frame{{Function: selfModule + "/internal/testprog/busyloop.run"}}}, false},
		{"cobaia package function is exempt", analysis.StackSample{Stack: []analysis.Frame{{Function: selfModule + "/internal/testprog.Collect.func5"}}}, false},
		{"other package with the exempt prefix", analysis.StackSample{Stack: []analysis.Frame{{Function: selfModule + "/internal/testprogx.Run"}}}, true},
		{"other module with the same prefix", analysis.StackSample{Stack: []analysis.Frame{{Function: "github.com/fsvxavier/gopherscopefake.Run"}}}, false},
		{"user frame", analysis.StackSample{Stack: []analysis.Frame{{Function: "example.com/app.main"}}}, false},
		{"label with other value", analysis.StackSample{Labels: map[string][]string{analysis.SelfLabel: {"0"}}}, false},
		{"empty stack", analysis.StackSample{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := m(c.s); got != c.want {
				t.Fatalf("SelfMatcher = %v, want %v", got, c.want)
			}
		})
	}
}

// TestLoadDropsSelfSamples proves that Load takes the samples of the session out of the view when Options.Exclude is set, and
// keeps them when it is not.
func TestLoadDropsSelfSamples(t *testing.T) {
	in := analysistest.CPU("svc",
		analysistest.Sample{Stack: selfFrames(selfModule+".(*Scope).Run", "runtime.goexit"), Value: 5e9},
		analysistest.Sample{Stack: selfFrames("main.spin", "runtime.goexit"), Value: 2e9},
	)
	all := func(b *analysis.Bundle) int {
		v, ok := b.View(report.KindCPU)
		if !ok {
			t.Fatal("no cpu view")
		}
		return len(v.Match(func(analysis.StackSample) bool { return true }))
	}
	plain, err := analysis.Load([]analysis.Input{in}, analysis.Meta{}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := all(plain); n != 2 {
		t.Fatalf("without Exclude: %d samples, want 2", n)
	}
	self, err := analysis.Load([]analysis.Input{in}, analysis.Meta{}, analysis.Options{Exclude: analysis.SelfMatcher(selfModule, selfModule+"/internal/testprog")})
	if err != nil {
		t.Fatal(err)
	}
	if n := all(self); n != 1 {
		t.Fatalf("with Exclude: %d samples, want 1", n)
	}
}

// TestLoadDropsSelfGoroutines proves that the goroutines of the dump that run a frame of the module leave the dump (R7), and the
// others stay.
func TestLoadDropsSelfGoroutines(t *testing.T) {
	in := analysistest.Profile("g", report.KindGoroutine, "goroutine", "count",
		analysistest.Sample{Stack: selfFrames("main.wait"), Value: 1})
	in.Text = []byte("goroutine 1 [chan receive]:\nmain.wait()\n\t/src/main.go:10 +0x1\n\n" +
		"goroutine 2 [chan receive]:\ngithub.com/fsvxavier/gopherscope/collector.(*Runner).Collect()\n\t/src/collector.go:20 +0x1\n\n")
	b, err := analysis.Load([]analysis.Input{in}, analysis.Meta{}, analysis.Options{Exclude: analysis.SelfMatcher(selfModule, selfModule+"/internal/testprog")})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := b.Dump()
	if !ok {
		t.Fatal("no dump")
	}
	if len(d.Goroutines) != 1 || d.Goroutines[0].ID != 1 {
		t.Fatalf("dump goroutines = %+v, want only goroutine 1", d.Goroutines)
	}
}
