// File view_test.go tests the reading, the kind inference, the matching and the aggregations of ProfileView on profiles built by hand.

package analysis

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/google/pprof/profile"
)

// sampleSpec is one sample of a hand-made profile: its stack with the leaf first, and its values.
type sampleSpec struct {
	stack []string
	vals  []int64
}

// typesOf returns a profile with only the value types given as pairs of type and unit, for inferKind.
func typesOf(types ...[2]string) *profile.Profile {
	p := &profile.Profile{}
	for _, ty := range types {
		p.SampleType = append(p.SampleType, &profile.ValueType{Type: ty[0], Unit: ty[1]})
	}
	return p
}

// buildProfile serializes a hand-made profile with the value types and samples given, and returns its bytes.
// Each function name gets one Function and one Location with a single Line, so every frame is a Line.
func buildProfile(t *testing.T, types [][2]string, samples []sampleSpec) []byte {
	t.Helper()
	p := typesOf(types...)
	locs := map[string]*profile.Location{}
	for _, s := range samples {
		ps := &profile.Sample{Value: s.vals}
		for _, name := range s.stack {
			loc, ok := locs[name]
			if !ok {
				fn := &profile.Function{ID: uint64(len(p.Function) + 1), Name: name, Filename: "x.go"}
				p.Function = append(p.Function, fn)
				loc = &profile.Location{ID: uint64(len(p.Location) + 1), Line: []profile.Line{{Function: fn, Line: 1}}}
				p.Location = append(p.Location, loc)
				locs[name] = loc
			}
			ps.Location = append(ps.Location, loc)
		}
		p.Sample = append(p.Sample, ps)
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestInferKind checks the kind that each set of sample types yields, and that block and mutex need a declared kind.
func TestInferKind(t *testing.T) {
	cases := []struct {
		name  string
		types [][2]string
		want  report.Kind
	}{
		{"cpu", [][2]string{{"samples", "count"}, {"cpu", "nanoseconds"}}, report.KindCPU},
		{"heap", [][2]string{{"alloc_objects", "count"}, {"alloc_space", "bytes"}, {"inuse_objects", "count"}, {"inuse_space", "bytes"}}, report.KindHeap},
		{"goroutine", [][2]string{{"goroutine", "count"}}, report.KindGoroutine},
		{"goroutineleak", [][2]string{{"goroutineleak", "count"}}, report.KindGoroutineLeak},
		{"threadcreate", [][2]string{{"threadcreate", "count"}}, report.KindThreadCreate},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := inferKind(typesOf(c.types...))
			if err != nil || got != c.want {
				t.Errorf("inferKind = %q, %v; quer %q", got, err, c.want)
			}
		})
	}
	for _, types := range [][][2]string{
		{{"contentions", "count"}, {"delay", "nanoseconds"}},
		{{"x", "y"}},
	} {
		if _, err := inferKind(typesOf(types...)); !errors.Is(err, ErrUnknownKind) {
			t.Errorf("inferKind(%v) err = %v; quer ErrUnknownKind", types, err)
		}
	}
}

// TestValueByName checks that values are found by name, whatever their position, and that an unknown name gives 0 and is not listed.
func TestValueByName(t *testing.T) {
	data := buildProfile(t, [][2]string{{"cpu", "nanoseconds"}, {"samples", "count"}}, []sampleSpec{
		{stack: []string{"a"}, vals: []int64{100, 1}},
		{stack: []string{"a"}, vals: []int64{50, 2}},
	})
	v, err := parse(Input{Kind: report.KindCPU, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	if got := ok(v.Total("cpu")); got != 150 {
		t.Errorf("Total(cpu) = %d; quer 150", got)
	}
	if got := ok(v.Total("samples")); got != 3 {
		t.Errorf("Total(samples) = %d; quer 3", got)
	}
	for _, vt := range v.Values() {
		if vt.Name == "nope" {
			t.Errorf("Values() contém nope")
		}
	}
}

// ok returns v when err is nil and panics with err otherwise; the tests that use a value name that exists take its result with it.
func ok[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// TestUnknownValue checks that each function that takes a value name fails with ErrUnknownValue when the profile has no value of
// that name (RFC-0003 §3), and that the message names the request and the values the profile has.
func TestUnknownValue(t *testing.T) {
	data := buildProfile(t, [][2]string{{"cpu", "nanoseconds"}, {"samples", "count"}}, []sampleSpec{
		{stack: []string{"a"}, vals: []int64{100, 1}},
	})
	v, err := parse(Input{Kind: report.KindCPU, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Total("inuse_bytes"); !errors.Is(err, ErrUnknownValue) {
		t.Errorf("Total(inuse_bytes) err = %v; quer ErrUnknownValue", err)
	}
	if _, err := v.TopFlat("inuse_bytes", 5); !errors.Is(err, ErrUnknownValue) {
		t.Errorf("TopFlat(inuse_bytes) err = %v; quer ErrUnknownValue", err)
	}
	if _, err := v.TopCum("inuse_bytes", 5); !errors.Is(err, ErrUnknownValue) {
		t.Errorf("TopCum(inuse_bytes) err = %v; quer ErrUnknownValue", err)
	}
	if _, err := v.Total("inuse_bytes"); err == nil || !strings.Contains(err.Error(), "inuse_bytes") || !strings.Contains(err.Error(), "cpu, samples") {
		t.Errorf("mensagem = %v; quer o nome pedido e os disponíveis cpu, samples", err)
	}
}

// flatCumSamples are the samples of TestFlatCum and TestMatch: [c b a]=10, [b a]=5, [d a]=1, leaf first.
var flatCumSamples = []sampleSpec{
	{stack: []string{"c", "b", "a"}, vals: []int64{10}},
	{stack: []string{"b", "a"}, vals: []int64{5}},
	{stack: []string{"d", "a"}, vals: []int64{1}},
}

// TestFlatCum checks flat, cumulative and the order of ties on the same three samples.
func TestFlatCum(t *testing.T) {
	data := buildProfile(t, [][2]string{{"samples", "count"}}, flatCumSamples)
	v, err := parse(Input{Kind: report.KindCPU, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	wantFlat := []report.FuncStat{{Function: "c", Value: 10}, {Function: "b", Value: 5}, {Function: "d", Value: 1}}
	if got := ok(v.TopFlat("samples", 10)); !sameRows(got, wantFlat) {
		t.Errorf("TopFlat = %v; quer %v", got, wantFlat)
	}
	if got := ok(v.TopFlat("samples", 2)); !sameRows(got, wantFlat[:2]) {
		t.Errorf("TopFlat(2) = %v; quer %v", got, wantFlat[:2])
	}
	wantCum := []report.FuncStat{{Function: "a", Value: 16}, {Function: "b", Value: 15}, {Function: "c", Value: 10}, {Function: "d", Value: 1}}
	if got := ok(v.TopCum("samples", 10)); !sameRows(got, wantCum) {
		t.Errorf("TopCum = %v; quer %v", got, wantCum)
	}
	if got := ok(v.TopCum("samples", 1)); !sameRows(got, wantCum[:1]) {
		t.Errorf("TopCum(1) = %v; quer %v", got, wantCum[:1])
	}
}

// sameRows reports whether two top tables have the same functions and values in the same order.
func sameRows(got, want []report.FuncStat) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestCumRecursion checks that a function that recurses is counted once per sample: cum(f) is 7, not 21.
func TestCumRecursion(t *testing.T) {
	data := buildProfile(t, [][2]string{{"samples", "count"}}, []sampleSpec{
		{stack: []string{"f", "f", "f", "main"}, vals: []int64{7}},
	})
	v, err := parse(Input{Kind: report.KindCPU, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	got := ok(v.TopCum("samples", 5))
	want := []report.FuncStat{{Function: "f", Value: 7}, {Function: "main", Value: 7}}
	if !sameRows(got, want) {
		t.Errorf("TopCum = %v; quer %v (cum(f) não pode somar por quadro)", got, want)
	}
}

// TestMatch checks that ByFunction selects the samples that contain the function, in the order of the profile.
func TestMatch(t *testing.T) {
	data := buildProfile(t, [][2]string{{"samples", "count"}}, flatCumSamples)
	v, err := parse(Input{Kind: report.KindCPU, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	got := v.Match(ByFunction("b"))
	if len(got) != 2 || got[0].Values[0] != 10 || got[1].Values[0] != 5 {
		t.Errorf("Match(b) = %v; quer as amostras [c b a]=10 e [b a]=5", got)
	}
	if got := v.Match(ByFunction("nope")); len(got) != 0 {
		t.Errorf("Match(nope) = %v; quer vazio", got)
	}
	if v.Kind() != report.KindCPU {
		t.Errorf("Kind() = %q", v.Kind())
	}
}

// TestTopEdges checks the rows that the aggregations leave out or cut: an empty stack, an unknown name and a limit below 1.
func TestTopEdges(t *testing.T) {
	data := buildProfile(t, [][2]string{{"samples", "count"}}, []sampleSpec{
		{stack: nil, vals: []int64{4}},
		{stack: []string{"a"}, vals: []int64{3}},
		{stack: []string{"z"}, vals: []int64{0}},
	})
	v, err := parse(Input{Kind: report.KindCPU, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	if got := ok(v.TopFlat("samples", 5)); !sameRows(got, []report.FuncStat{{Function: "a", Value: 3}}) {
		t.Errorf("TopFlat = %v; quer só a com 3, a amostra sem pilha não conta", got)
	}
	if got := ok(v.TopCum("samples", 5)); !sameRows(got, []report.FuncStat{{Function: "a", Value: 3}}) {
		t.Errorf("TopCum = %v; quer só a com 3: a amostra com valor 0 não entra", got)
	}
	if got := ok(v.TopFlat("samples", 0)); len(got) != 0 {
		t.Errorf("TopFlat(0) = %v; quer vazio", got)
	}
	if got := ok(v.TopFlat("samples", -1)); len(got) != 0 {
		t.Errorf("TopFlat(-1) = %v; quer vazio", got)
	}
}

// TestDeclaredKindPrevails checks that heap and allocs share their sample types, that the declared kind wins, and
// that block and mutex without a declared kind fail with ErrUnknownKind.
func TestDeclaredKindPrevails(t *testing.T) {
	heapTypes := [][2]string{{"alloc_objects", "count"}, {"alloc_space", "bytes"}, {"inuse_objects", "count"}, {"inuse_space", "bytes"}}
	data := buildProfile(t, heapTypes, []sampleSpec{{stack: []string{"a"}, vals: []int64{1, 2, 3, 4}}})
	v, err := parse(Input{Kind: report.KindAllocs, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind() != report.KindAllocs {
		t.Errorf("declared allocs: kind = %q; quer allocs", v.Kind())
	}
	v, err = parse(Input{Data: data})
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind() != report.KindHeap {
		t.Errorf("inferred: kind = %q; quer heap", v.Kind())
	}
	blk := buildProfile(t, [][2]string{{"contentions", "count"}, {"delay", "nanoseconds"}}, []sampleSpec{{stack: []string{"a"}, vals: []int64{1, 2}}})
	if _, err := parse(Input{Data: blk}); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("block sem Kind: err = %v; quer ErrUnknownKind", err)
	}
	v, err = parse(Input{Kind: report.KindMutex, Data: blk})
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind() != report.KindMutex {
		t.Errorf("mutex declarado: kind = %q; quer mutex", v.Kind())
	}
}

// TestInvalidProfile checks that bytes that are not a profile fail with ErrInvalidProfile, and that a profile without
// function names fails with ErrNoSymbols.
func TestInvalidProfile(t *testing.T) {
	if _, err := parse(Input{Kind: report.KindCPU, Data: []byte{0x00, 0x01, 0x02, 0xff}}); !errors.Is(err, ErrInvalidProfile) {
		t.Errorf("bytes aleatórios: err = %v; quer ErrInvalidProfile", err)
	}
	data := buildProfile(t, [][2]string{{"samples", "count"}}, []sampleSpec{{stack: []string{""}, vals: []int64{1}}})
	if _, err := parse(Input{Kind: report.KindCPU, Data: data}); !errors.Is(err, ErrNoSymbols) {
		t.Errorf("perfil sem Function.Name: err = %v; quer ErrNoSymbols", err)
	}
}

// TestEmptyProfile checks that a profile with no samples, such as an idle goroutineleak profile, parses with no error and totals 0.
func TestEmptyProfile(t *testing.T) {
	data := buildProfile(t, [][2]string{{"goroutineleak", "count"}}, nil)
	v, err := parse(Input{Data: data})
	if err != nil {
		t.Fatalf("perfil sem amostras: err = %v; quer nil", err)
	}
	if v.Kind() != report.KindGoroutineLeak || ok(v.Total("goroutineleak")) != 0 {
		t.Errorf("kind = %q, total = %d; quer goroutineleak e 0", v.Kind(), ok(v.Total("goroutineleak")))
	}
}
