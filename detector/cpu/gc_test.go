// File gc_test.go checks the rule cpu.gc_pressure (RFC-0004 §5 R4) on synthetic profiles: the three cases of PRJ-08 §3 for the share
// of the collector, the union of its samples, the malloc share kept apart, the evidence of the allocators, and the cross with allocs.

package cpu

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// gcUser is a user frame under which the collector or the allocator runs: app/api.Render at line 4 of main.go.
var gcUser = fr("app/api.Render", 4)

// near reports whether got is want within 1e-9, for the ratios of the synthetic profiles.
func near(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

// evidenceOf returns the evidence of f with the metric name, in order.
func evidenceOf(f report.Finding, metric string) []report.Evidence {
	var out []report.Evidence
	for _, e := range f.Evidence {
		if e.Metric == metric {
			out = append(out, e)
		}
	}
	return out
}

// TestGCFires is R4: 18 % in gcBgMarkWorker plus 9 % in gcAssistAlloc make 27 % of T, above gc_share 0.25. The finding has no
// primary location, is medium with high confidence, and its first evidence is the gc_share.
func TestGCFires(t *testing.T) {
	fs := run(t, gcPressure{}, hourBundle(t,
		smp(1.8e9, fr("runtime.gcBgMarkWorker", 1)),
		smp(0.9e9, fr("runtime.gcAssistAlloc", 2), gcUser),
		other(7.3e9)))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	f := fs[0]
	if f.Code != "cpu.gc_pressure" || f.Severity != report.SeverityMedium || f.Confidence != report.ConfidenceHigh {
		t.Fatalf("finding %s %s %s; quer cpu.gc_pressure medium high", f.Code, f.Severity, f.Confidence)
	}
	if len(f.Evidence) == 0 || f.Evidence[0].Metric != "gc_share" || f.Evidence[0].Threshold != 0.25 {
		t.Fatalf("evidence = %+v; quer gc_share com limiar 0.25 em primeiro", f.Evidence)
	}
	if !near(f.Evidence[0].Value, 0.27) {
		t.Fatalf("gc_share = %v; quer 0.27", f.Evidence[0].Value)
	}
}

// TestGCNotFires: 24 % is below gc_share, so nothing is reported.
func TestGCNotFires(t *testing.T) {
	fs := run(t, gcPressure{}, hourBundle(t,
		smp(1.8e9, fr("runtime.gcBgMarkWorker", 1)),
		smp(0.6e9, fr("runtime.gcAssistAlloc", 2), gcUser),
		other(7.6e9)))
	if len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com 24 %%", fs)
	}
}

// TestGCExact: exactly 25.0 % does not fire, because R4 says "passa de" gc_share.
func TestGCExact(t *testing.T) {
	fs := run(t, gcPressure{}, hourBundle(t, smp(2.5e9, fr("runtime.gcBgMarkWorker", 1)), other(7.5e9)))
	if len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com 25,0 %%", fs)
	}
}

// TestGCUnion: a sample whose stack holds gcDrain and gcBgMarkWorker is one sample. Summing the two frames would give 40 % and fire;
// counting the union gives 15 % + 10 % = 25 %, which does not fire.
func TestGCUnion(t *testing.T) {
	fs := run(t, gcPressure{}, hourBundle(t,
		smp(1.5e9, fr("runtime.gcDrain", 1), fr("runtime.gcBgMarkWorker", 2)),
		smp(1.0e9, fr("runtime.gcAssistAlloc", 3), gcUser),
		other(7.5e9)))
	if len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum: a amostra aninhada conta uma vez", fs)
	}
}

// TestMallocSeparate: mallocgc at 12 % is reported as malloc_share and is kept out of the gc_share sum. Without that split the
// sum would be 39 %, not 27 %.
func TestMallocSeparate(t *testing.T) {
	fs := run(t, gcPressure{}, hourBundle(t,
		smp(1.8e9, fr("runtime.gcBgMarkWorker", 1)),
		smp(0.9e9, fr("runtime.gcAssistAlloc", 2), gcUser),
		smp(1.2e9, fr("runtime.mallocgc", 3), gcUser),
		other(6.1e9)))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	if e := evidenceOf(fs[0], "gc_share"); len(e) != 1 || !near(e[0].Value, 0.27) {
		t.Fatalf("gc_share = %+v; quer 0.27 sem mallocgc", e)
	}
	m := evidenceOf(fs[0], "malloc_share")
	if len(m) != 1 || !near(m[0].Value, 0.12) {
		t.Fatalf("malloc_share = %+v; quer 0.12", m)
	}
}

// gcSamples is a profile with the collector at 27 % and six user sites under mallocgc, from the largest to the smallest.
func gcSamples() []analysistest.Sample {
	return []analysistest.Sample{
		smp(2.7e9, fr("runtime.gcBgMarkWorker", 1)),
		smp(1.0e9, fr("runtime.mallocgc", 2), fr("app/a.F1", 11)),
		smp(0.9e9, fr("runtime.mallocgc", 2), fr("app/a.F2", 12)),
		smp(0.8e9, fr("runtime.mallocgc", 2), fr("app/a.F3", 13)),
		smp(0.7e9, fr("runtime.mallocgc", 2), fr("app/a.F4", 14)),
		smp(0.6e9, fr("runtime.mallocgc", 2), fr("app/a.F5", 15)),
		smp(0.5e9, fr("runtime.mallocgc", 2), fr("app/a.F6", 16)),
		other(2.8e9),
	}
}

// gcBundle loads in as the inputs of a session of the window of the package, not in warm-up, with app as user code.
func gcBundle(t testing.TB, in ...analysis.Input) *analysis.Bundle {
	t.Helper()
	meta := analysis.Meta{GoVersion: "go1.27", Uptime: time.Hour, Window: window}
	b, err := analysis.Load(in, meta, analysis.Options{MainModule: "example.com/svc", UserPackages: []string{"app"}})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	return b
}

// TestNoPrimaryLocation: the finding has no primary location, and its allocator evidence lists the five largest user sites under
// runtime.mallocgc, in order, each with its place in the note; the sixth is left out (R4).
func TestNoPrimaryLocation(t *testing.T) {
	fs := run(t, gcPressure{}, gcBundle(t, analysistest.CPU("cpu", gcSamples()...)))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	f := fs[0]
	if f.Location.Function != "" || f.Location.File != "" || f.Location.Line != 0 {
		t.Fatalf("location = %+v; quer vazia", f.Location)
	}
	got := evidenceOf(f, "allocator")
	if len(got) != 5 {
		t.Fatalf("allocator = %d; quer 5", len(got))
	}
	for i, e := range got {
		want := "app/a.F" + string(rune('1'+i)) + " "
		if !strings.HasPrefix(e.Note, want) {
			t.Fatalf("allocator[%d].Note = %q; quer prefixo %q", i, e.Note, want)
		}
	}
}

// TestWithAllocs: when the session has allocs, its three largest alloc_space sites are cited as alloc_space_top, in order.
func TestWithAllocs(t *testing.T) {
	allocs := analysistest.Profile("allocs", report.KindAllocs, "alloc_space", "bytes",
		smp(5e6, fr("runtime.mallocgc", 2), fr("app/a.F5", 15)),
		smp(4e6, fr("runtime.mallocgc", 2), fr("app/a.F1", 11)),
		smp(3e6, fr("runtime.mallocgc", 2), fr("app/a.F2", 12)),
		smp(2e6, fr("runtime.mallocgc", 2), fr("app/a.F3", 13)),
		smp(1e6, fr("runtime.mallocgc", 2), fr("app/a.F4", 14)))
	fs := run(t, gcPressure{}, gcBundle(t, analysistest.CPU("cpu", gcSamples()...), allocs))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	got := evidenceOf(fs[0], "alloc_space_top")
	if len(got) != 3 {
		t.Fatalf("alloc_space_top = %d; quer 3", len(got))
	}
	for i, want := range []string{"app/a.F5 ", "app/a.F1 ", "app/a.F2 "} {
		if !strings.HasPrefix(got[i].Note, want) {
			t.Fatalf("alloc_space_top[%d].Note = %q; quer prefixo %q", i, got[i].Note, want)
		}
	}
}

// TestWithoutAllocs: a session with no allocs profile gives the finding and no alloc_space_top, and no error.
func TestWithoutAllocs(t *testing.T) {
	fs := run(t, gcPressure{}, gcBundle(t, analysistest.CPU("cpu", gcSamples()...)))
	if len(fs) != 1 || len(evidenceOf(fs[0], "alloc_space_top")) != 0 {
		t.Fatalf("findings = %+v; quer 1 sem alloc_space_top", fs)
	}
}

// hintAllocs is the alloc_space profile of the hint tests: five sites of 5, 4, 3, 2 and 1 MB, 15 MB in all.
func hintAllocs(kind report.Kind) analysis.Input {
	return analysistest.Profile(string(kind), kind, "alloc_space", "bytes",
		smp(5e6, fr("runtime.mallocgc", 2), fr("app/a.F5", 15)),
		smp(4e6, fr("runtime.mallocgc", 2), fr("app/a.F1", 11)),
		smp(3e6, fr("runtime.mallocgc", 2), fr("app/a.F2", 12)),
		smp(2e6, fr("runtime.mallocgc", 2), fr("app/a.F3", 13)),
		smp(1e6, fr("runtime.mallocgc", 2), fr("app/a.F4", 14)))
}

// TestHintShare: each site of the hint is a share of the whole alloc_space, not of the cpu total (RFC-0004 §5 R4). The 5 MB site of
// 15 MB in all is 0.3333, the top of the list, and its note names the function and the line.
func TestHintShare(t *testing.T) {
	fs := run(t, gcPressure{}, gcBundle(t, analysistest.CPU("cpu", gcSamples()...), hintAllocs(report.KindAllocs)))
	got := evidenceOf(fs[0], "alloc_space_top_share")
	if len(got) != 3 {
		t.Fatalf("alloc_space_top_share = %d; quer 3 (cpu.gc_pressure_hint_top, padrão 3)", len(got))
	}
	if !near(got[0].Value, 1.0/3) || got[0].Unit != "ratio" {
		t.Fatalf("alloc_space_top_share[0] = %+v; quer 0.3333 ratio", got[0])
	}
	if !strings.HasPrefix(got[0].Note, "app/a.F5 ") {
		t.Fatalf("alloc_space_top_share[0].Note = %q; quer o maior site, app/a.F5", got[0].Note)
	}
}

// TestHintTopThreshold: cpu.gc_pressure_hint_top sets how many sites the hint lists; 2 gives two, and the default is 3 (ADR-0013).
func TestHintTopThreshold(t *testing.T) {
	b := gcBundle(t, analysistest.CPU("cpu", gcSamples()...), hintAllocs(report.KindAllocs))
	fs, err := gcPressure{}.Detect(context.Background(), b, detector.Thresholds{"cpu.gc_pressure_hint_top": 2})
	if err != nil || len(fs) != 1 {
		t.Fatalf("Detect = %+v, %v; quer 1 achado", fs, err)
	}
	if got := evidenceOf(fs[0], "alloc_space_top_share"); len(got) != 2 {
		t.Fatalf("alloc_space_top_share = %d com hint_top 2; quer 2", len(got))
	}
}

// TestHintFromHeap: a session with no allocs but a heap profile that carries alloc_space gives the same hint from the heap (RFC-0004 §5
// R4), because the two profiles share their sample types.
func TestHintFromHeap(t *testing.T) {
	fs := run(t, gcPressure{}, gcBundle(t, analysistest.CPU("cpu", gcSamples()...), hintAllocs(report.KindHeap)))
	if len(fs) != 1 || len(evidenceOf(fs[0], "alloc_space_top_share")) != 3 {
		t.Fatalf("findings = %+v; quer 1 achado com 3 alloc_space_top_share do heap", fs)
	}
}

// TestNoAllocsNote: with neither allocs nor heap alloc_space there is no hint, and gc_share says that collecting allocs points at the
// allocator (the same note as rt.gc_latency, RFC-0008 §5 R1).
func TestNoAllocsNote(t *testing.T) {
	fs := run(t, gcPressure{}, gcBundle(t, analysistest.CPU("cpu", gcSamples()...)))
	if len(fs) != 1 || len(evidenceOf(fs[0], "alloc_space_top_share")) != 0 {
		t.Fatalf("findings = %+v; quer 1 sem alloc_space_top_share", fs)
	}
	const want = "collect allocs in the same session to point at the allocator"
	if got := evidenceOf(fs[0], "gc_share")[0].Note; got != want {
		t.Fatalf("gc_share.Note = %q; quer %q", got, want)
	}
}

// TestZeroAllocsNoHint: an allocs profile whose alloc_space is all zero gives no hint and keeps the note of gc_share, so the
// session is read as one with no allocator to point at.
func TestZeroAllocsNoHint(t *testing.T) {
	zero := analysistest.Profile("allocs", report.KindAllocs, "alloc_space", "bytes",
		smp(0, fr("runtime.mallocgc", 2), fr("app/a.F1", 11)))
	fs := run(t, gcPressure{}, gcBundle(t, analysistest.CPU("cpu", gcSamples()...), zero))
	if len(fs) != 1 || len(evidenceOf(fs[0], "alloc_space_top_share")) != 0 {
		t.Fatalf("findings = %+v; quer 1 sem pista com alloc_space zero", fs)
	}
	if got := evidenceOf(fs[0], "gc_share")[0].Note; !strings.Contains(got, "collect allocs") {
		t.Fatalf("gc_share.Note = %q; quer a nota de coletar allocs", got)
	}
}

// TestAllocHintZeroTotal: allocHint gives no site when the alloc_space total is zero, so the share never divides by zero, even though
// allocProfile already keeps such a profile out of the rule.
func TestAllocHintZeroTotal(t *testing.T) {
	zero := analysistest.Profile("allocs", report.KindAllocs, "alloc_space", "bytes",
		smp(0, fr("runtime.mallocgc", 2), fr("app/a.F1", 11)))
	v, ok := gcBundle(t, zero).View(report.KindAllocs)
	if !ok {
		t.Fatal("View(allocs) = false; quer o perfil")
	}
	if got := allocHint(v, 3, 0); len(got) != 0 {
		t.Fatalf("allocHint = %+v com total zero; quer nenhuma evidência", got)
	}
}

// TestGCIdle: a profile below cpu.min_cpu_total is not evaluated, with the idle reason of the other cpu rules.
func TestGCIdle(t *testing.T) {
	_, err := gcPressure{}.Detect(context.Background(), hourBundle(t, smp(5e8, fr("runtime.gcBgMarkWorker", 1))), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) || err.Error() != "idle: cpu total 500ms below 1s" {
		t.Fatalf("erro = %v; quer not-evaluable com o motivo idle", err)
	}
}

// TestCatalogByVersion: the collector catalog has no version bound, because no name of it differs between go1.26 and go1.27 (checked in
// the sources and the recorded profiles). A sample of the collector therefore fires the same way under both lines.
func TestCatalogByVersion(t *testing.T) {
	for _, goVersion := range []string{"go1.26", "go1.27"} {
		in := analysistest.CPU("cpu", smp(1.8e9, fr("runtime.gcBgMarkWorker", 1)), smp(0.9e9, fr("runtime.gcAssistAlloc", 2), gcUser), other(7.3e9))
		meta := analysis.Meta{GoVersion: goVersion, Uptime: time.Hour, Window: window}
		b, err := analysis.Load([]analysis.Input{in}, meta, analysis.Options{MainModule: "example.com/svc", UserPackages: []string{"app"}})
		if err != nil {
			t.Fatalf("analysis.Load %s: %v", goVersion, err)
		}
		fs := run(t, gcPressure{}, b)
		if len(fs) != 1 || !near(evidenceOf(fs[0], "gc_share")[0].Value, 0.27) {
			t.Fatalf("%s: findings = %+v; quer um cpu.gc_pressure com gc_share 0.27", goVersion, fs)
		}
	}
}

// TestGCNoCPUProfile: a session with no cpu profile gives nothing and no error, and the charge of the rule gives nothing either.
func TestGCNoCPUProfile(t *testing.T) {
	heap := analysistest.Profile("heap", report.KindHeap, "inuse_space", "bytes", smp(10, fr("main.hot", 10)))
	b := bundleWith(t, window, heap)
	if fs := run(t, gcPressure{}, b); len(fs) != 0 {
		t.Fatalf("cpu.gc_pressure sem cpu: %+v", fs)
	}
	if fs := gcCharge(b, detector.DefaultThresholds(), &claims{taken: map[int]bool{}}); len(fs) != 0 {
		t.Fatalf("gcCharge sem cpu: %+v", fs)
	}
}

// TestGCNoCPUValue: a cpu profile that has no value named cpu is an error of Detect, because the total cannot be read.
func TestGCNoCPUValue(t *testing.T) {
	samples := analysistest.Profile("cpu", report.KindCPU, "samples", "count", smp(10, fr("runtime.gcBgMarkWorker", 1)))
	_, err := gcPressure{}.Detect(context.Background(), bundleWith(t, window, samples), detector.DefaultThresholds())
	if err == nil {
		t.Fatal("Detect sem o valor cpu: não devolveu erro")
	}
}

// TestGCEmptyCharge: a profile with no samples has no total, so the charge of the rule reports nothing.
func TestGCEmptyCharge(t *testing.T) {
	b := bundleWith(t, window, analysistest.CPU("cpu"))
	if fs := gcCharge(b, detector.DefaultThresholds(), &claims{taken: map[int]bool{}}); len(fs) != 0 {
		t.Fatalf("gcCharge sem amostras: %+v", fs)
	}
}

// TestTopAllocatorsUnknownValue: a value the view does not have gives no sites, not a panic.
func TestTopAllocatorsUnknownValue(t *testing.T) {
	v, _ := gcBundle(t, analysistest.CPU("cpu", gcSamples()...)).View(report.KindCPU)
	if sites := topAllocators(v, "nope", nil, 1); sites != nil {
		t.Fatalf("sites = %+v; quer nil para valor desconhecido", sites)
	}
}

// TestGCMarkHidesHotPath: 35 % of T is a copy (runtime.memmove, low-level work of R1) that a collector assist makes inside app/h.Lookup.
// The cumulative branch of cpu.hot_path reports the site, since the leaf is low-level and the share passes cpu.hot_cum_share. The
// samples are the collector's, so gc_pressure charges them first (R7) and cpu.hot_path does not see them.
func TestGCMarkHidesHotPath(t *testing.T) {
	b := hourBundle(t,
		smp(3.5e9, fr("runtime.memmove", 1), fr("runtime.gcAssistAlloc", 2), fr("runtime.mallocgc", 3), fr("app/h.Lookup", 4)),
		other(6.5e9))
	if fs := run(t, hotPath{}, b); len(fs) != 0 {
		t.Fatalf("cpu.hot_path = %+v; quer nenhum: a amostra do coletor é de cpu.gc_pressure (R7)", fs)
	}
}

// TestMallocOverlapsGC pins the overlap of B1: a sample with gcAssistAlloc under mallocgc is in gc_share and in malloc_share. The rule
// keeps both sums over the same samples, so the malloc share is the cost of allocating that includes the assists under it.
func TestMallocOverlapsGC(t *testing.T) {
	fs := run(t, gcPressure{}, hourBundle(t,
		smp(2.0e9, fr("runtime.gcAssistAlloc", 1), fr("runtime.mallocgc", 2), gcUser),
		smp(0.9e9, fr("runtime.gcBgMarkWorker", 3)),
		other(7.1e9)))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	if !near(evidenceOf(fs[0], "gc_share")[0].Value, 0.29) || !near(evidenceOf(fs[0], "malloc_share")[0].Value, 0.20) {
		t.Fatalf("gc_share = %v, malloc_share = %v; quer 0.29 e 0.20 (a amostra sobreposta conta nas duas)", evidenceOf(fs[0], "gc_share"), evidenceOf(fs[0], "malloc_share"))
	}
}

// TestGCIdleBoundary: a total of exactly cpu.min_cpu_total (1 s) is evaluated, not idle.
func TestGCIdleBoundary(t *testing.T) {
	run(t, gcPressure{}, hourBundle(t, smp(1e9, fr("runtime.gcBgMarkWorker", 1))))
}

// TestAllocatorShare pins the allocator evidence: each user site's value is its share of T, here F1 with 1.0 s of 10.0 s.
func TestAllocatorShare(t *testing.T) {
	fs := run(t, gcPressure{}, hourBundle(t, gcSamples()...))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	got := evidenceOf(fs[0], "allocator")
	if len(got) == 0 || !near(got[0].Value, 0.1) {
		t.Fatalf("allocator = %+v; quer o primeiro com valor 0.1", got)
	}
}
