// File bundle_test.go checks Load, Bundle and the delta of two portraits: pairs, order, negative values, partial reads, skipped profiles, warm-up and kinds (RFC-0003 §5 R1, R8, R11, §9 T6).

package analysis

import (
	"bytes"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/google/pprof/profile"
)

// testSample is one sample of a synthetic profile: its stack with the leaf first and one value per sample type.
type testSample struct {
	stack  []string
	values []int64
}

// stack returns the function names of a synthetic stack, prefixed with the module path used by the tests.
func stack(names ...string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "example.com/app." + n
	}
	return out
}

// profileBytes encodes a synthetic pprof profile with the given sample types and samples, as profile.Write does.
func profileBytes(t *testing.T, types [][2]string, samples []testSample) []byte {
	t.Helper()
	p := &profile.Profile{}
	for _, ty := range types {
		p.SampleType = append(p.SampleType, &profile.ValueType{Type: ty[0], Unit: ty[1]})
	}
	locs := make(map[string]*profile.Location)
	loc := func(name string) *profile.Location {
		if l, ok := locs[name]; ok {
			return l
		}
		f := &profile.Function{ID: uint64(len(p.Function) + 1), Name: name, SystemName: name, Filename: "app.go"}
		p.Function = append(p.Function, f)
		l := &profile.Location{ID: uint64(len(p.Location) + 1), Line: []profile.Line{{Function: f, Line: 1}}}
		p.Location = append(p.Location, l)
		locs[name] = l
		return l
	}
	for _, s := range samples {
		smp := &profile.Sample{Value: s.values}
		for _, n := range s.stack {
			smp.Location = append(smp.Location, loc(n))
		}
		p.Sample = append(p.Sample, smp)
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

var (
	heapTypes = [][2]string{{"inuse_space", "bytes"}}
	cpuTypes  = [][2]string{{"samples", "count"}, {"cpu", "nanoseconds"}}
	t0        = time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	t1        = t0.Add(time.Minute)
	t2        = t0.Add(2 * time.Minute)
)

// heapPair returns a = {[f main]=100, [g main]=50} and b = {[f main]=180, [g main]=20, [h main]=7}, as inuse_space.
func heapPair(t *testing.T) (a, b []byte) {
	t.Helper()
	a = profileBytes(t, heapTypes, []testSample{
		{stack("f", "main"), []int64{100}},
		{stack("g", "main"), []int64{50}},
	})
	b = profileBytes(t, heapTypes, []testSample{
		{stack("f", "main"), []int64{180}},
		{stack("g", "main"), []int64{20}},
		{stack("h", "main"), []int64{7}},
	})
	return a, b
}

// flat returns the flat value of every function of v for the value named value.
func flat(t *testing.T, v *ProfileView, value string) map[string]int64 {
	t.Helper()
	rows, err := v.TopFlat(value, 100)
	if err != nil {
		t.Fatal(err)
	}
	m := make(map[string]int64, len(rows))
	for _, r := range rows {
		m[r.Function] = r.Value
	}
	return m
}

// wantDelta is b - a of heapPair, by leaf function.
var wantDelta = map[string]int64{"example.com/app.f": 80, "example.com/app.g": -30, "example.com/app.h": 7}

// TestDelta (T6): the delta of two portraits is b - a by stack, and a function that only appears in b keeps its value.
func TestDelta(t *testing.T) {
	a, b := heapPair(t)
	bu, err := Load([]Input{
		{Kind: report.KindHeap, Data: a, TakenAt: t0},
		{Kind: report.KindHeap, Data: b, TakenAt: t1},
	}, Meta{}, Options{MainModule: "example.com/app"})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := bu.Delta(report.KindHeap)
	if !ok {
		t.Fatal("Delta(heap) sem par de retratos")
	}
	if got := flat(t, d, "inuse_space"); !maps.Equal(got, wantDelta) {
		t.Fatalf("delta = %v; quer %v", got, wantDelta)
	}
}

// TestIsDelta (M1): the view of Delta reports IsDelta, and the view of View does not.
func TestIsDelta(t *testing.T) {
	a, b := heapPair(t)
	bu, err := Load([]Input{
		{Kind: report.KindHeap, Data: a, TakenAt: t0},
		{Kind: report.KindHeap, Data: b, TakenAt: t1},
	}, Meta{}, Options{MainModule: "example.com/app"})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := bu.Delta(report.KindHeap)
	if !ok {
		t.Fatal("Delta(heap) sem par de retratos")
	}
	if !d.IsDelta() {
		t.Fatal("Delta(heap).IsDelta() = false; quer true")
	}
	v, ok := bu.View(report.KindHeap)
	if !ok {
		t.Fatal("View(heap) ausente")
	}
	if v.IsDelta() {
		t.Fatal("View(heap).IsDelta() = true; quer false")
	}
}

// TestDeltaNegative: the negative value of g (-30) is kept, so the total is 80 - 30 + 7 = 57 (R8).
func TestDeltaNegative(t *testing.T) {
	a, b := heapPair(t)
	bu, err := Load([]Input{
		{Kind: report.KindHeap, Data: a, TakenAt: t0},
		{Kind: report.KindHeap, Data: b, TakenAt: t1},
	}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := bu.Delta(report.KindHeap)
	if !ok {
		t.Fatal("Delta(heap) sem par de retratos")
	}
	if got := flat(t, d, "inuse_space")["example.com/app.g"]; got != -30 {
		t.Fatalf("valor de g = %d; quer -30 (redução preservada)", got)
	}
	total, err := d.Total("inuse_space")
	if err != nil {
		t.Fatal(err)
	}
	if total != 57 {
		t.Fatalf("Total(inuse_space) = %d; quer 57", total)
	}
}

// TestPairOrder: the Inputs come in the reverse order of TakenAt, and the older portrait is still the subtrahend a.
func TestPairOrder(t *testing.T) {
	a, b := heapPair(t)
	bu, err := Load([]Input{
		{Kind: report.KindHeap, Data: b, TakenAt: t1},
		{Kind: report.KindHeap, Data: a, TakenAt: t0},
	}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := bu.Delta(report.KindHeap)
	if !ok {
		t.Fatal("Delta(heap) sem par de retratos")
	}
	if got := flat(t, d, "inuse_space"); !maps.Equal(got, wantDelta) {
		t.Fatalf("delta com entradas trocadas = %v; quer %v (a é o mais antigo)", got, wantDelta)
	}
}

// TestKeepsOldestAndNewest: with three portraits the delta is the newest minus the oldest; the middle one is not used.
func TestKeepsOldestAndNewest(t *testing.T) {
	a, b := heapPair(t)
	mid := profileBytes(t, heapTypes, []testSample{{stack("f", "main"), []int64{1000}}})
	bu, err := Load([]Input{
		{Kind: report.KindHeap, Data: mid, TakenAt: t1},
		{Kind: report.KindHeap, Data: b, TakenAt: t2},
		{Kind: report.KindHeap, Data: a, TakenAt: t0},
	}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := bu.Delta(report.KindHeap)
	if !ok {
		t.Fatal("Delta(heap) sem par de retratos")
	}
	if got := flat(t, d, "inuse_space"); !maps.Equal(got, wantDelta) {
		t.Fatalf("delta = %v; quer %v (mais novo menos mais antigo)", got, wantDelta)
	}
}

// TestDeltaSingle: with one portrait there is no delta, and View returns that portrait.
func TestDeltaSingle(t *testing.T) {
	a, _ := heapPair(t)
	bu, err := Load([]Input{{Kind: report.KindHeap, Data: a, TakenAt: t0}}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := bu.Delta(report.KindHeap)
	if ok || d != nil {
		t.Fatalf("Delta com um retrato = (%v, %v); quer (nil, false)", d, ok)
	}
	v, ok := bu.View(report.KindHeap)
	if !ok {
		t.Fatal("View(heap) não encontrou o retrato")
	}
	total, err := v.Total("inuse_space")
	if err != nil {
		t.Fatal(err)
	}
	if total != 150 {
		t.Fatalf("Total do retrato = %d; quer 150", total)
	}
}

// TestDeltaMismatch: two portraits whose sample types differ cannot be subtracted; Load warns and keeps no delta.
func TestDeltaMismatch(t *testing.T) {
	a, _ := heapPair(t)
	cpu := profileBytes(t, cpuTypes, []testSample{{stack("f", "main"), []int64{1, 1000}}})
	bu, err := Load([]Input{
		{Kind: report.KindHeap, Data: a, TakenAt: t0},
		{Kind: report.KindHeap, Data: cpu, TakenAt: t1},
	}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := bu.Delta(report.KindHeap); ok {
		t.Fatal("Delta com tipos de valor diferentes; quer sem delta")
	}
	if len(bu.Warnings()) == 0 {
		t.Fatal("falha do delta não gerou aviso")
	}
}

// TestLoadPartial (R1): a corrupted profile does not stop the valid one; the warning cites it, and err is nil.
func TestLoadPartial(t *testing.T) {
	cpu := profileBytes(t, cpuTypes, []testSample{{stack("f", "main"), []int64{1, 1000}}})
	bu, err := Load([]Input{
		{Kind: report.KindCPU, Data: cpu},
		{Kind: report.KindHeap, Data: []byte("não é pprof")},
	}, Meta{}, Options{})
	if err != nil {
		t.Fatalf("Load com um perfil válido: err = %v; quer nil", err)
	}
	if _, ok := bu.View(report.KindCPU); !ok {
		t.Fatal("o perfil de cpu válido não foi lido")
	}
	if !strings.Contains(strings.Join(bu.Warnings(), "\n"), "heap") {
		t.Fatalf("Warnings() = %q; quer um aviso citando heap", bu.Warnings())
	}
}

// TestLoadAllInvalid: when no profile can be read, Load returns an error that satisfies errors.Is(err, ErrInvalidProfile).
func TestLoadAllInvalid(t *testing.T) {
	_, err := Load([]Input{{Kind: report.KindHeap, Data: []byte("x")}}, Meta{}, Options{})
	if !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("err = %v; quer ErrInvalidProfile", err)
	}
}

// TestSkipped: a skipped Input has no data, is not an error, and is listed by Skipped.
func TestSkipped(t *testing.T) {
	const reason = "cpu profile already in use"
	bu, err := Load([]Input{{Kind: report.KindCPU, Skipped: reason}}, Meta{}, Options{})
	if err != nil {
		t.Fatalf("Load com Input pulado: err = %v; quer nil", err)
	}
	if got := bu.Skipped()[report.KindCPU]; got != reason {
		t.Fatalf("Skipped()[cpu] = %q; quer %q", got, reason)
	}
	if _, ok := bu.View(report.KindCPU); ok {
		t.Fatal("View(cpu) encontrou um perfil que foi pulado")
	}
}

// TestWarmup (R11): the process is in warm-up while its uptime is below Options.Warmup, which is 60 s when it is zero.
func TestWarmup(t *testing.T) {
	tests := []struct {
		name   string
		meta   Meta
		opts   Options
		warmup bool
	}{
		{"abaixo do limiar", Meta{Uptime: 59 * time.Second}, Options{Warmup: 60 * time.Second}, true},
		{"no limiar", Meta{Uptime: 60 * time.Second}, Options{Warmup: 60 * time.Second}, false},
		{"limiar zero usa 60 s", Meta{Uptime: 59 * time.Second}, Options{}, true},
		{"limiar zero, acima de 60 s", Meta{Uptime: 61 * time.Second}, Options{}, false},
		{"uptime desconhecido (zero) conta como aquecimento", Meta{}, Options{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bu, err := Load(nil, tc.meta, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if bu.Warmup() != tc.warmup {
				t.Fatalf("Warmup() = %v; quer %v", bu.Warmup(), tc.warmup)
			}
			if bu.Meta() != tc.meta {
				t.Fatalf("Meta() = %+v; quer %+v", bu.Meta(), tc.meta)
			}
		})
	}
}

// TestKindsOrder: Kinds lists the kinds in the fixed order of RFC-0003 §5 R10 and puts unknown kinds last, sorted.
func TestKindsOrder(t *testing.T) {
	a, _ := heapPair(t)
	cpu := profileBytes(t, cpuTypes, []testSample{{stack("f", "main"), []int64{1, 1000}}})
	bu, err := Load([]Input{
		{Kind: "custom", Data: a},
		{Kind: report.KindHeap, Data: a},
		{Kind: report.KindCPU, Data: cpu},
	}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The trace is not a View: its bytes are kept for tracex (RFC-0008 §10.1, 2026-11-27), so it is not listed here.
	want := []report.Kind{report.KindCPU, report.KindHeap, "custom"}
	got := bu.Kinds()
	if len(got) != len(want) {
		t.Fatalf("Kinds() = %v; quer %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Kinds() = %v; quer %v", got, want)
		}
	}
}

// TestDeltaViewBadPortrait checks that deltaView returns the parse error of either portrait, the older (a) or the newer (c),
// when the bytes are not a profile; Load only reaches deltaView with portraits it already parsed.
func TestDeltaViewBadPortrait(t *testing.T) {
	good, _ := heapPair(t)
	bad := portrait{data: []byte("not a profile")}
	if _, err := deltaView(report.KindHeap, bad, portrait{data: good}, Options{}); err == nil {
		t.Error("retrato anterior inválido: deltaView sem erro")
	}
	if _, err := deltaView(report.KindHeap, portrait{data: good}, bad, Options{}); err == nil {
		t.Error("retrato posterior inválido: deltaView sem erro")
	}
}
