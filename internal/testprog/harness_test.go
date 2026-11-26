// File harness_test.go tests the harness of the sample programs against the hotpath sample: the expected line, the live
// collection, the restore of the profiling rates and the window cap (PRJ-08 §2, §3; RFC-0003 §5 R6, R7).

package testprog_test

import (
	"bytes"
	"context"
	"fmt"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	"github.com/fsvxavier/gopherscope/report"
)

// hotPath is the expected marker of the hotpath sample: its file and the line that carries the marker comment.
const hotPath = "internal/testprog/hotpath/main.go"

// fakeTB records Errorf and Fatalf instead of failing the test. Fatalf ends the goroutine, as testing.T does.
type fakeTB struct {
	testing.TB
	msgs []string
}

func (f *fakeTB) Helper() {}

func (f *fakeTB) Errorf(format string, args ...any) {
	f.msgs = append(f.msgs, fmt.Sprintf(format, args...))
}

func (f *fakeTB) Fatalf(format string, args ...any) {
	f.msgs = append(f.msgs, fmt.Sprintf(format, args...))
	runtime.Goexit()
}

// runFake calls fn in a goroutine, so that a Fatalf in the fake ends only that goroutine, and returns the messages of f.
func runFake(f *fakeTB, fn func(testing.TB)) []string {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(f)
	}()
	<-done
	return f.msgs
}

// mustHotpath returns the registered hotpath sample, failing the test when the registry does not have it.
func mustHotpath(t *testing.T) testprog.Program {
	t.Helper()
	p, ok := testprog.Get("hotpath")
	if !ok {
		t.Fatal("cobaia hotpath não registrado")
	}
	return p
}

// TestExpectations checks that the marker of the hotpath sample is read with its code, its file and its own line.
func TestExpectations(t *testing.T) {
	got, err := testprog.Expectations(hotPath)
	if err != nil {
		t.Fatal(err)
	}
	want := []testprog.Expect{{Code: "cpu.hot_path", File: hotPath, Line: 27}}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("Expectations = %+v; quer %+v", got, want)
	}
}

// TestCollectHotpath collects the hotpath sample live and checks that the analysis reads it and that its hot function leads.
func TestCollectHotpath(t *testing.T) {
	p := mustHotpath(t)
	in := testprog.Collect(t, p, false, testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 500 * time.Millisecond})
	if len(in) != 1 || in[0].Kind != report.KindCPU || len(in[0].Data) == 0 {
		t.Fatalf("Collect devolveu %d entradas; quer 1 de cpu não vazia", len(in))
	}
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	v, ok := b.View(report.KindCPU)
	if !ok {
		t.Fatal("a sessão não tem perfil de cpu")
	}
	// Under -race with atomic coverage (make coverage-check) the counters of the hot loop are race-runtime calls, and their
	// samples carry no Go frames, so the leaf is not Hot. shortcut: this check is skipped in that mode only; make test runs
	// without coverage and keeps it.
	if testing.CoverMode() == "atomic" {
		t.Log("cobertura atômica: o topo plano é o runtime do race; a asserção de hotpath.Hot fica para make test")
		return
	}
	top, err := v.TopFlat("cpu", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(top) == 0 || !strings.HasSuffix(top[0].Function, "hotpath.Hot") {
		t.Fatalf("TopFlat(cpu,1) = %+v; quer hotpath.Hot", top)
	}
}

// TestCollectFixed checks that the fixed version of the sample does not have the hot function among its top functions.
func TestCollectFixed(t *testing.T) {
	p := mustHotpath(t)
	in := testprog.Collect(t, p, true, testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 500 * time.Millisecond})
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	v, ok := b.View(report.KindCPU)
	if !ok {
		t.Fatal("a sessão não tem perfil de cpu")
	}
	top, err := v.TopFlat("cpu", 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range top {
		if strings.HasSuffix(f.Function, "hotpath.Hot") {
			t.Fatalf("a versão corrigida ainda tem o laço quente no topo: %+v", top)
		}
	}
}

// TestCollectRestores checks that Collect gives back the mutex profiling rate it found, and that CPU profiling works after it.
func TestCollectRestores(t *testing.T) {
	p := mustHotpath(t)
	before := runtime.SetMutexProfileFraction(-1)
	testprog.Collect(t, p, false, testprog.Capture{
		Kinds:  []report.Kind{report.KindBlock, report.KindMutex},
		Window: 100 * time.Millisecond,
	})
	if after := runtime.SetMutexProfileFraction(-1); after != before {
		t.Fatalf("taxa de mutex depois de Collect = %d; quer %d", after, before)
	}
	var buf bytes.Buffer
	if err := pprof.StartCPUProfile(&buf); err != nil {
		t.Fatalf("StartCPUProfile depois de Collect: %v", err)
	}
	pprof.StopCPUProfile()
}

// TestCollectWindowCap checks that a window above 2 s stops the test before anything runs.
func TestCollectWindowCap(t *testing.T) {
	p := mustHotpath(t)
	f := &fakeTB{}
	msgs := runFake(f, func(tb testing.TB) {
		testprog.Collect(tb, p, false, testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 10 * time.Second})
	})
	if len(msgs) != 1 || !strings.Contains(msgs[0], "2s") {
		t.Fatalf("mensagens = %q; quer uma citando o limite de 2s", msgs)
	}
}

// TestCollectPair checks that a pair of heap portraits comes back as two inputs of the same kind.
func TestCollectPair(t *testing.T) {
	p := mustHotpath(t)
	in := testprog.Collect(t, p, false, testprog.Capture{
		Kinds:   []report.Kind{report.KindHeap},
		Window:  200 * time.Millisecond,
		Pair:    true,
		PairGap: 50 * time.Millisecond,
	})
	if len(in) != 2 || in[0].Kind != report.KindHeap || in[1].Kind != report.KindHeap {
		t.Fatalf("Collect em par devolveu %d entradas; quer 2 de heap", len(in))
	}
}

// TestCollectPairWithCPU checks that a pair of heap portraits can come with a cpu profile of the same run: two heap inputs, then the
// cpu one (RFC-0005 §10.1, 2026-11-26). Collect used to refuse Pair with the cpu kind.
func TestCollectPairWithCPU(t *testing.T) {
	p := mustHotpath(t)
	in := testprog.Collect(t, p, false, testprog.Capture{
		Kinds:   []report.Kind{report.KindCPU, report.KindHeap},
		Window:  300 * time.Millisecond,
		Pair:    true,
		PairGap: 50 * time.Millisecond,
	})
	var kinds []report.Kind
	for _, x := range in {
		kinds = append(kinds, x.Kind)
	}
	want := []report.Kind{report.KindHeap, report.KindHeap, report.KindCPU}
	if len(kinds) != len(want) || kinds[0] != want[0] || kinds[1] != want[1] || kinds[2] != want[2] {
		t.Fatalf("tipos = %v; quer %v", kinds, want)
	}
}

// TestAssertFinding checks that a finding on the marked line passes, and that one line off fails and shows both lines.
func TestAssertFinding(t *testing.T) {
	e := testprog.Expect{Code: "cpu.hot_path", File: hotPath, Line: 27}
	ok := []report.Finding{{Code: "cpu.hot_path", Location: report.Location{File: hotPath, Line: 27}}}
	testprog.AssertFinding(t, ok, e)

	off := []report.Finding{{Code: "cpu.hot_path", Location: report.Location{File: hotPath, Line: 28}}}
	f := &fakeTB{}
	runFake(f, func(tb testing.TB) { testprog.AssertFinding(tb, off, e) })
	if len(f.msgs) != 1 || !strings.Contains(f.msgs[0], "esperado") || !strings.Contains(f.msgs[0], "obtido") ||
		!strings.Contains(f.msgs[0], ":27") || !strings.Contains(f.msgs[0], ":28") {
		t.Fatalf("mensagem = %q; quer esperado :27 e obtido :28", f.msgs)
	}
}

// TestAssertNoFinding checks that a finding with the code fails AssertNoFinding and that an absent code passes.
func TestAssertNoFinding(t *testing.T) {
	testprog.AssertNoFinding(t, nil, "cpu.hot_path")
	fs := []report.Finding{{Code: "cpu.hot_path"}}
	f := &fakeTB{}
	runFake(f, func(tb testing.TB) { testprog.AssertNoFinding(tb, fs, "cpu.hot_path") })
	if len(f.msgs) != 1 {
		t.Fatalf("mensagens = %q; quer uma", f.msgs)
	}
}

// TestLoadRecordedCurrentGo checks that the profile recorded for the running Go version is found and read by the analysis, and
// that a missing one fails with the hint to run make record.
func TestLoadRecordedCurrentGo(t *testing.T) {
	parts := strings.SplitN(runtime.Version(), ".", 3)
	ver := parts[0] + "." + parts[1]
	in := testprog.LoadRecorded(t, "hotpath", report.KindCPU, ver)
	if in.Kind != report.KindCPU || len(in.Data) == 0 {
		t.Fatalf("LoadRecorded(%s) = kind %q, %d bytes; quer cpu não vazio", ver, in.Kind, len(in.Data))
	}
	if _, err := analysis.Load([]analysis.Input{in}, analysis.Meta{Uptime: time.Hour}, analysis.Options{}); err != nil {
		t.Fatal(err)
	}
	f := &fakeTB{}
	runFake(f, func(tb testing.TB) { testprog.LoadRecorded(tb, "hotpath", report.KindCPU, "go0.0") })
	if len(f.msgs) != 1 || !strings.Contains(f.msgs[0], "make record") {
		t.Fatalf("mensagens = %q; quer uma citando make record", f.msgs)
	}
}

// TestCollectPairHeap checks that the second heap portrait of a pair sees the 4 MiB that the sample keeps from 100 ms on.
// Collect runs runtime.GC before each heap portrait, so the in-use figure is current (RFC-0003 §5 R8, ADR-0006).
func TestCollectPairHeap(t *testing.T) {
	var keep [][]byte
	run := func(ctx context.Context) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
		keep = append(keep, make([]byte, 4<<20))
		<-ctx.Done()
	}
	p := testprog.Program{Name: "retainer", Run: run}
	in := testprog.Collect(t, p, false, testprog.Capture{
		Kinds:   []report.Kind{report.KindHeap},
		Window:  300 * time.Millisecond,
		Pair:    true,
		PairGap: 50 * time.Millisecond,
	})
	if len(in) != 2 {
		t.Fatalf("Collect em par devolveu %d entradas; quer 2", len(in))
	}
	first, second := inUse(t, in[0]), inUse(t, in[1])
	if second-first < 2<<20 {
		t.Fatalf("inuse_space do primeiro retrato %d e do segundo %d; quer crescimento de pelo menos 2 MiB", first, second)
	}
	runtime.KeepAlive(keep)
}

// inUse returns the inuse_space total of a heap input.
func inUse(t *testing.T, in analysis.Input) int64 {
	t.Helper()
	b, err := analysis.Load([]analysis.Input{in}, analysis.Meta{Uptime: time.Hour}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	v, ok := b.View(report.KindHeap)
	if !ok {
		t.Fatal("a sessão não tem perfil de heap")
	}
	total, err := v.Total("inuse_space")
	if err != nil {
		t.Fatal(err)
	}
	return total
}

// TestCollectIgnoresCtx checks that a program which ignores its context makes Collect fail with a message, and that the mutex
// rate is put back only after the program stops, not while it still runs (RFC-0003 §5 R7).
func TestCollectIgnoresCtx(t *testing.T) {
	stop := make(chan struct{})
	p := testprog.Program{Name: "stubborn", Run: func(context.Context) { <-stop }}
	before := runtime.SetMutexProfileFraction(-1)
	f := &fakeTB{}
	msgs := runFake(f, func(tb testing.TB) {
		testprog.Collect(tb, p, false, testprog.Capture{Kinds: []report.Kind{report.KindMutex}, Window: 100 * time.Millisecond})
	})
	if len(msgs) != 1 || !strings.Contains(msgs[0], "ignorou o contexto") {
		t.Fatalf("mensagens = %q; quer uma dizendo que o programa ignorou o contexto", msgs)
	}
	if now := runtime.SetMutexProfileFraction(-1); now == before {
		t.Fatalf("taxa de mutex voltou enquanto o cobaia ainda roda")
	}
	close(stop)
	deadline := time.Now().Add(5 * time.Second)
	for runtime.SetMutexProfileFraction(-1) != before {
		if time.Now().After(deadline) {
			t.Fatal("taxa de mutex não voltou depois que o cobaia parou")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestAssertFindingSeverity checks that the severity and confidence options pass a matching finding, and that a different
// value fails with a message that names the value found.
func TestAssertFindingSeverity(t *testing.T) {
	e := testprog.Expect{Code: "cpu.hot_path", File: hotPath, Line: 27}
	fs := []report.Finding{{
		Code:       "cpu.hot_path",
		Severity:   report.SeverityHigh,
		Confidence: report.ConfidenceHigh,
		Location:   report.Location{File: hotPath, Line: 27},
	}}
	testprog.AssertFinding(t, fs, e, testprog.WithSeverity(report.SeverityHigh), testprog.WithConfidence(report.ConfidenceHigh))

	f := &fakeTB{}
	runFake(f, func(tb testing.TB) { testprog.AssertFinding(tb, fs, e, testprog.WithSeverity(report.SeverityMedium)) })
	if len(f.msgs) != 1 || !strings.Contains(f.msgs[0], "medium") || !strings.Contains(f.msgs[0], "high") {
		t.Fatalf("mensagem de severidade = %q; quer medium esperado e high obtido", f.msgs)
	}
	g := &fakeTB{}
	runFake(g, func(tb testing.TB) { testprog.AssertFinding(tb, fs, e, testprog.WithConfidence(report.ConfidenceLow)) })
	if len(g.msgs) != 1 || !strings.Contains(g.msgs[0], "low") {
		t.Fatalf("mensagem de confiança = %q; quer low esperado", g.msgs)
	}
}
