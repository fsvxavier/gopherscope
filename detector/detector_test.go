// File detector_test.go tests the detector contract: the registry, the thresholds, the symbol catalogs,
// the merge of findings and the run order (RFC-0003 §4.1, §5 R6, R9, R10 and §9 T7).

package detector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// fake is a Detector whose Detect is the function run.
type fake struct {
	code  string
	needs []report.Kind
	run   func() ([]report.Finding, error)
}

func (f fake) Code() string         { return f.code }
func (f fake) Needs() []report.Kind { return f.needs }

func (f fake) Detect(ctx context.Context, b *analysis.Bundle, t Thresholds) ([]report.Finding, error) {
	return f.run()
}

// isolate gives the test empty registries and restores the previous ones when it ends.
func isolate(t *testing.T) {
	t.Helper()
	savedDetectors, savedThresholds, savedSymbols := detectors, thresholdDecls, symbolCatalogs
	detectors = nil
	thresholdDecls = map[string]thresholdDecl{}
	symbolCatalogs = map[string][]SymbolEntry{}
	t.Cleanup(func() {
		detectors, thresholdDecls, symbolCatalogs = savedDetectors, savedThresholds, savedSymbols
	})
}

// codes returns the codes of ds in order.
func codes(ds []Detector) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code())
	}
	return out
}

// metrics returns the Metric of the first evidence of each finding, which the tests use as an identifier.
func metrics(fs []report.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Evidence[0].Metric)
	}
	return out
}

func TestRegisterDefault(t *testing.T) {
	isolate(t)
	Register(fake{code: "b.x"})
	Register(fake{code: "a.y"})
	if got := codes(Default()); fmt.Sprint(got) != "[a.y b.x]" {
		t.Fatalf("Default() = %v, want [a.y b.x]", got)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Register of a duplicate code did not panic")
		}
	}()
	Register(fake{code: "a.y"})
}

func TestThresholds(t *testing.T) {
	isolate(t)
	DeclareThreshold("cpu.hot_flat_share", 0.25, "ratio", Domain{Min: 0, Max: 1})
	if got := DefaultThresholds().Get("cpu.hot_flat_share"); got != 0.25 {
		t.Fatalf("Get = %v, want 0.25", got)
	}
	if err := DefaultThresholds().Validate(); err != nil {
		t.Fatalf("Validate of the defaults = %v, want nil", err)
	}
	err := Thresholds{"cpu.hot_flat_share": -1}.Validate()
	if !errors.Is(err, ErrThreshold) || !strings.Contains(err.Error(), "cpu.hot_flat_share") {
		t.Fatalf("Validate(-1) = %v, want ErrThreshold naming the threshold", err)
	}
	if err := (Thresholds{"nao.existe": 1}).Validate(); !errors.Is(err, ErrThreshold) {
		t.Fatalf("Validate of an undeclared name = %v, want ErrThreshold", err)
	}
}

func TestThresholdUndeclared(t *testing.T) {
	isolate(t)
	defer func() {
		r := recover()
		if r == nil || !strings.Contains(fmt.Sprint(r), "nao.existe") {
			t.Fatalf("panic = %v, want a panic naming nao.existe", r)
		}
	}()
	DefaultThresholds().Get("nao.existe")
}

func TestSymbols(t *testing.T) {
	isolate(t)
	DeclareSymbols("gc",
		SymbolEntry{Exact: "runtime.gcBgMarkWorker"},
		SymbolEntry{Exact: "runtime.scanobject", Until: "go1.26"},
		SymbolEntry{Exact: "runtime.scan.*"},
		SymbolEntry{PkgPrefix: "encoding/json"},
	)
	stack := func(fn string) analysis.StackSample {
		return analysis.StackSample{Stack: []analysis.Frame{{Function: fn}}}
	}
	cases := []struct {
		version, fn string
		want        bool
	}{
		{"go1.27", "runtime.gcBgMarkWorker", true},
		{"go1.27", "encoding/json.Marshal", true},
		{"go1.27", "encoding/jsonx.F", false},
		{"go1.27", "runtime.scanobject", false},
		{"go1.26", "runtime.scanobject", true},
		{"go1.26.3", "runtime.scanobject", true},
		{"go1.27", "runtime.scan.*", true},
		{"go1.27", "runtime.scanXobject", false},
	}
	for _, c := range cases {
		if got := Symbols("gc").Matcher(c.version)(stack(c.fn)); got != c.want {
			t.Errorf("Matcher(%s) on %s = %v, want %v", c.version, c.fn, got, c.want)
		}
	}
}

func TestMergeKeepsMax(t *testing.T) {
	loc := report.Location{Function: "pkg.F", Package: "pkg", File: "f.go", Line: 10}
	a := report.Finding{Code: "cpu.hot_path", Severity: report.SeverityMedium, Confidence: report.ConfidenceHigh,
		Location: loc, Evidence: []report.Evidence{{Metric: "a", Value: 1}}}
	b := report.Finding{Code: "cpu.hot_path", Severity: report.SeverityHigh, Confidence: report.ConfidenceLow,
		Location: loc, Evidence: []report.Evidence{{Metric: "b", Value: 2}}}
	got := Merge([]report.Finding{a, b})
	if len(got) != 1 {
		t.Fatalf("Merge gave %d findings, want 1", len(got))
	}
	if got[0].Severity != report.SeverityHigh || got[0].Confidence != report.ConfidenceHigh {
		t.Fatalf("merged = %s/%s, want high/high", got[0].Severity, got[0].Confidence)
	}
	if len(got[0].Evidence) != 2 || got[0].Evidence[0].Metric != "a" || got[0].Evidence[1].Metric != "b" {
		t.Fatalf("evidence = %+v, want a then b in input order", got[0].Evidence)
	}
	if len(a.Evidence) != 1 {
		t.Fatalf("Merge changed its input: %d evidences in a", len(a.Evidence))
	}
}

func TestMergeOrder(t *testing.T) {
	f := func(id, code, fn string, sev report.Severity, conf report.Confidence, value float64, line int) report.Finding {
		return report.Finding{Code: code, Severity: sev, Confidence: conf,
			Location: report.Location{Function: fn, Line: line},
			Evidence: []report.Evidence{{Metric: id, Value: value}}}
	}
	in := []report.Finding{
		f("H", "x", "m.h", report.SeverityHigh, report.ConfidenceMedium, 100, 0),
		f("G", "x", "m.i", report.SeverityMedium, report.ConfidenceHigh, 100, 0),
		f("B", "c.one", "m.g", report.SeverityHigh, report.ConfidenceHigh, 1, 0),
		f("C", "c.one", "m.f", report.SeverityHigh, report.ConfidenceHigh, 1, 5),
		f("A", "c.one", "m.f", report.SeverityHigh, report.ConfidenceHigh, 1, 0),
		f("F", "c.b", "m.a", report.SeverityHigh, report.ConfidenceHigh, 1, 0),
		f("E", "c.a", "m.z", report.SeverityHigh, report.ConfidenceHigh, 9, 0),
	}
	got := metrics(Merge(in))
	if fmt.Sprint(got) != "[E F A C B H G]" {
		t.Fatalf("order = %v, want [E F A C B H G]", got)
	}
}

// fakeMapDetector builds its findings by ranging over a map, so a run that keeps the map order would change between runs.
func fakeMapDetector(code string) fake {
	return fake{code: code, run: func() ([]report.Finding, error) {
		m := map[string]int{"a": 1, "b": 2, "c": 3, "d": 4, "e": 5, "f": 6}
		var out []report.Finding
		for name, v := range m {
			out = append(out, report.Finding{Code: code, Severity: report.SeverityHigh, Confidence: report.ConfidenceMedium,
				Location: report.Location{Function: name, Package: "p", File: "f.go", Line: v},
				Evidence: []report.Evidence{{Metric: name, Value: float64(v), Unit: "count"}}})
		}
		return out, nil
	}}
}

func TestRunNotEvaluated(t *testing.T) {
	isolate(t)
	ds := []Detector{fake{code: "conc.mutex", needs: []report.Kind{report.KindMutex},
		run: func() ([]report.Finding, error) {
			return []report.Finding{{Code: "conc.mutex"}}, nil
		}}}
	findings, notEvaluated, _ := Run(context.Background(), ds, &analysis.Bundle{}, DefaultThresholds())
	if len(findings) != 0 {
		t.Fatalf("findings = %v, want none when the profile is missing", findings)
	}
	if len(notEvaluated) != 1 || notEvaluated[0].Code != "conc.mutex" || notEvaluated[0].Reason != "profile mutex not collected" {
		t.Fatalf("notEvaluated = %+v, want conc.mutex with reason 'profile mutex not collected'", notEvaluated)
	}
}

func TestRunPanic(t *testing.T) {
	isolate(t)
	ds := []Detector{
		fake{code: "cpu.boom", run: func() ([]report.Finding, error) { panic("kaboom") }},
		fake{code: "cpu.ok", run: func() ([]report.Finding, error) {
			return []report.Finding{{Code: "cpu.ok", Evidence: []report.Evidence{{Metric: "ok"}}}}, nil
		}},
	}
	findings, notEvaluated, _ := Run(context.Background(), ds, &analysis.Bundle{}, DefaultThresholds())
	if fmt.Sprint(metrics(findings)) != "[ok]" {
		t.Fatalf("findings = %v, want the finding of cpu.ok", metrics(findings))
	}
	if len(notEvaluated) != 1 || notEvaluated[0].Code != "cpu.boom" || !strings.HasPrefix(notEvaluated[0].Reason, "panic:") {
		t.Fatalf("notEvaluated = %+v, want cpu.boom with a reason starting with panic:", notEvaluated)
	}
}

func TestRunDeterministic(t *testing.T) {
	isolate(t)
	var ds []Detector
	for _, c := range []string{"cpu.e", "cpu.a", "mem.c", "rt.b", "conc.d"} {
		ds = append(ds, fakeMapDetector(c))
	}
	runJSON := func() string {
		findings, notEvaluated, _ := Run(context.Background(), ds, &analysis.Bundle{}, DefaultThresholds())
		b, err := json.Marshal(struct {
			Findings     []report.Finding
			NotEvaluated []report.NotEvaluated
		}{findings, notEvaluated})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	first := runJSON()
	for i := 1; i < 100; i++ {
		if got := runJSON(); got != first {
			t.Fatalf("run %d differs from run 1", i+1)
		}
	}
}

// mustPanic fails the test unless f panics.
func mustPanic(t *testing.T, what string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s did not panic", what)
		}
	}()
	f()
}

func TestDeclarePanics(t *testing.T) {
	isolate(t)
	DeclareThreshold("cpu.x", 1, "count", Domain{Min: 0, Max: math.Inf(1)})
	mustPanic(t, "second DeclareThreshold", func() { DeclareThreshold("cpu.x", 2, "count", Domain{Min: 0, Max: math.Inf(1)}) })
	DeclareSymbols("gc", SymbolEntry{Exact: "runtime.x"})
	mustPanic(t, "second DeclareSymbols", func() { DeclareSymbols("gc") })
	mustPanic(t, "default outside its domain", func() { DeclareThreshold("cpu.bad", 2, "ratio", Domain{Min: 0, Max: 1}) })
	mustPanic(t, "entry without Exact or PkgPrefix", func() { DeclareSymbols("empty", SymbolEntry{Since: "go1.26"}) })
	mustPanic(t, "bad bound version", func() { DeclareSymbols("bad", SymbolEntry{Exact: "a.b", Until: "1.26"}) })
	mustPanic(t, "undeclared catalog", func() { Symbols("nao.existe") })
}

func TestThresholdValues(t *testing.T) {
	isolate(t)
	DeclareThreshold("cpu.x", 0.5, "ratio", Domain{Min: 0, Max: 1})
	if got := (Thresholds{"cpu.x": 0.75}).Get("cpu.x"); got != 0.75 {
		t.Fatalf("Get with a set value = %v, want 0.75", got)
	}
	for _, v := range []float64{math.NaN(), math.Inf(1)} {
		if err := (Thresholds{"cpu.x": v}).Validate(); !errors.Is(err, ErrThreshold) {
			t.Fatalf("Validate(%v) = %v, want ErrThreshold", v, err)
		}
	}
	mustPanic(t, "Get of an undeclared name", func() { Thresholds{}.Get("nao.existe") })
}

func TestSymbolsSinceAndVersions(t *testing.T) {
	isolate(t)
	DeclareSymbols("gc", SymbolEntry{Exact: "runtime.newer", Since: "go1.27"}, SymbolEntry{Exact: "runtime.open"})
	stack := func(fn string) analysis.StackSample {
		return analysis.StackSample{Stack: []analysis.Frame{{Function: fn}}}
	}
	cases := []struct {
		version, fn string
		want        bool
	}{
		{"go1.26", "runtime.newer", false},
		{"go1.27", "runtime.newer", true},
		{"devel go1.28", "runtime.newer", false}, // a bounded entry needs a release line
		{"devel go1.28", "runtime.open", true},   // an entry without bounds always applies
		{"go1.26", "plain", false},               // a name without a package
	}
	for _, c := range cases {
		if got := Symbols("gc").Matcher(c.version)(stack(c.fn)); got != c.want {
			t.Errorf("Matcher(%s) on %s = %v, want %v", c.version, c.fn, got, c.want)
		}
	}
}

func TestParseGoVersion(t *testing.T) {
	for _, bad := range []string{"", "1.26", "gox1.26", "go1", "go1.x", "go.26"} {
		if _, ok := parseGoVersion(bad); ok {
			t.Errorf("parseGoVersion(%q) accepted, want rejected", bad)
		}
	}
	if line, ok := parseGoVersion("go1.26.3"); !ok || line != [2]int{1, 26} {
		t.Errorf("parseGoVersion(go1.26.3) = %v %v, want {1 26} true", line, ok)
	}
}

// TestRunError checks that a rule whose Detect returns an error is listed with the error as its reason.
func TestRunError(t *testing.T) {
	isolate(t)
	ds := []Detector{fake{code: "mem.err", run: func() ([]report.Finding, error) {
		return nil, errors.New("bad sample")
	}}}
	_, notEvaluated, _ := Run(context.Background(), ds, &analysis.Bundle{}, DefaultThresholds())
	if len(notEvaluated) != 1 || notEvaluated[0].Reason != "error: bad sample" {
		t.Fatalf("notEvaluated = %+v, want the error as reason", notEvaluated)
	}
}

// TestMergeRaisesConfidence checks that a later finding with a higher confidence raises the fused one.
func TestMergeRaisesConfidence(t *testing.T) {
	loc := report.Location{Function: "pkg.F"}
	got := Merge([]report.Finding{
		{Code: "mem.x", Severity: report.SeverityLow, Confidence: report.ConfidenceLow, Location: loc},
		{Code: "mem.x", Severity: report.SeverityLow, Confidence: report.ConfidenceHigh, Location: loc},
	})
	if len(got) != 1 || got[0].Confidence != report.ConfidenceHigh {
		t.Fatalf("merged = %+v, want one finding with high confidence", got)
	}
}

// TestMergeUnknownRankKeepsFirst checks a tie of two values off the scale: every unknown value ranks 0, so the fused finding
// keeps the Severity and the Confidence of the first finding of the group (R9, "keeps the fields of the first finding").
func TestMergeUnknownRankKeepsFirst(t *testing.T) {
	loc := report.Location{Function: "pkg.F"}
	got := Merge([]report.Finding{
		{Code: "x", Severity: "sev-a", Confidence: "conf-a", Location: loc},
		{Code: "x", Severity: "sev-b", Confidence: "conf-b", Location: loc},
	})
	if len(got) != 1 || got[0].Severity != "sev-a" || got[0].Confidence != "conf-a" {
		t.Fatalf("merged = %+v, want the severity and confidence of the first finding", got)
	}
}

// TestMergeNoEvidence checks that a finding without evidence counts as 0 in the order.
func TestMergeNoEvidence(t *testing.T) {
	got := Merge([]report.Finding{
		{Code: "y", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh, Evidence: []report.Evidence{{Value: -1}}},
		{Code: "x", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh},
	})
	if len(got) != 2 || got[0].Code != "x" || got[1].Code != "y" {
		t.Fatalf("order = %+v, want x (value 0) before y (value -1)", got)
	}
}

// TestThresholdDefaultFallback checks that a name the map does not set takes its default.
func TestThresholdDefaultFallback(t *testing.T) {
	isolate(t)
	DeclareThreshold("cpu.x", 0.5, "ratio", Domain{Min: 0, Max: 1})
	if got := (Thresholds{}).Get("cpu.x"); got != 0.5 {
		t.Fatalf("Get of an unset name = %v, want the default 0.5", got)
	}
}

// TestPkgOfWithoutDot checks a function name with no package and no dot, which no package prefix can name.
func TestPkgOfWithoutDot(t *testing.T) {
	isolate(t)
	DeclareSymbols("pkg", SymbolEntry{PkgPrefix: "encoding"})
	m := Symbols("pkg").Matcher("go1.26")
	if m(analysis.StackSample{Stack: []analysis.Frame{{Function: "plain"}}}) {
		t.Fatal("a name with no dot matched the package prefix encoding")
	}
}

// TestThresholdDomain checks that Validate rejects a value outside the declared domain, and accepts both
// inclusive bounds (ADR-0013 §1).
func TestThresholdDomain(t *testing.T) {
	isolate(t)
	DeclareThreshold("cpu.ratio", 0.25, "ratio", Domain{Min: 0, Max: 1})
	DeclareThreshold("mem.count", 10, "count", Domain{Min: 0, Max: math.Inf(1)})
	for _, ok := range []Thresholds{{"cpu.ratio": 0, "mem.count": 0}, {"cpu.ratio": 1, "mem.count": 1e9}} {
		if err := ok.Validate(); err != nil {
			t.Errorf("Validate(%v) = %v, want nil on the inclusive bounds", ok, err)
		}
	}
	cases := []struct {
		name string
		v    float64
	}{
		{"cpu.ratio", 1.5},
		{"mem.count", -1},
		{"cpu.ratio", math.NaN()},
	}
	for _, c := range cases {
		err := Thresholds{c.name: c.v}.Validate()
		if !errors.Is(err, ErrThreshold) || !strings.Contains(err.Error(), c.name) {
			t.Errorf("Validate(%s = %v) = %v, want ErrThreshold naming the threshold", c.name, c.v, err)
			continue
		}
		if !strings.Contains(err.Error(), fmt.Sprint(c.v)) && c.v == c.v {
			t.Errorf("Validate(%s = %v) = %v, want the value in the message", c.name, c.v, err)
		}
	}
	err := Thresholds{"cpu.ratio": 1.5}.Validate()
	if err == nil || !strings.Contains(err.Error(), "[0, 1]") {
		t.Fatalf("Validate(1.5) = %v, want the domain [0, 1] in the message", err)
	}
}

// TestRunCanceled checks that a context canceled by one detector stops the calls to the others: they are
// listed as not evaluated, and Run returns the findings already made and the context error.
func TestRunCanceled(t *testing.T) {
	isolate(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ds := []Detector{
		fake{code: "a.first", run: func() ([]report.Finding, error) {
			cancel()
			return []report.Finding{{Code: "a.first", Evidence: []report.Evidence{{Metric: "first"}}}}, nil
		}},
		fake{code: "b.second", run: func() ([]report.Finding, error) {
			t.Error("b.second ran after the context was canceled")
			return nil, nil
		}},
		fake{code: "c.third", run: func() ([]report.Finding, error) {
			t.Error("c.third ran after the context was canceled")
			return nil, nil
		}},
	}
	findings, notEvaluated, err := Run(ctx, ds, &analysis.Bundle{}, DefaultThresholds())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if fmt.Sprint(metrics(findings)) != "[first]" {
		t.Fatalf("findings = %v, want the finding made before the cancel", metrics(findings))
	}
	if len(notEvaluated) != 2 || notEvaluated[0].Code != "b.second" || notEvaluated[1].Code != "c.third" {
		t.Fatalf("notEvaluated = %+v, want b.second and c.third", notEvaluated)
	}
	for _, n := range notEvaluated {
		if !strings.HasPrefix(n.Reason, "canceled:") {
			t.Errorf("reason of %s = %q, want the prefix canceled:", n.Code, n.Reason)
		}
	}
}

// TestDeclared checks that Declared lists every declaration sorted by name, with its default, unit and domain (M1).
func TestDeclared(t *testing.T) {
	isolate(t)
	DeclareThreshold("mem.b", 2, "count", Domain{Min: 0, Max: math.Inf(1)})
	DeclareThreshold("cpu.a", 0.5, "ratio", Domain{Min: 0, Max: 1})
	want := []ThresholdInfo{
		{Name: "cpu.a", Default: 0.5, Unit: "ratio", Domain: Domain{Min: 0, Max: 1}},
		{Name: "mem.b", Default: 2, Unit: "count", Domain: Domain{Min: 0, Max: math.Inf(1)}},
	}
	if got := Declared(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Declared() = %+v, want %+v", got, want)
	}
}

// TestValuesShowRuler checks that Values gives every declared threshold: the value set, or the default (M1).
func TestValuesShowRuler(t *testing.T) {
	isolate(t)
	DeclareThreshold("cpu.a", 0.5, "ratio", Domain{Min: 0, Max: 1})
	DeclareThreshold("mem.b", 2, "count", Domain{Min: 0, Max: math.Inf(1)})
	got := Thresholds{"cpu.a": 0.75}.Values()
	want := map[string]float64{"cpu.a": 0.75, "mem.b": 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Values() = %v, want %v", got, want)
	}
}

// TestThresholdNameFormat checks that a name must be <area>.<name> with lowercase letters, digits and
// underscores, and that a well-formed name is accepted (B1).
func TestThresholdNameFormat(t *testing.T) {
	isolate(t)
	for _, name := range []string{"hot_share", "cpu.", ".hot", "a.b.c", "cpu.Hot", "cpu.hot share"} {
		mustPanic(t, "threshold name "+name, func() { DeclareThreshold(name, 0.1, "ratio", Domain{Min: 0, Max: 1}) })
	}
	DeclareThreshold("rt.sched_p99", 1, "nanoseconds", Domain{Min: 0, Max: math.Inf(1)})
}

// needsPanic is a detector whose Needs panics.
type needsPanic struct{ fake }

func (needsPanic) Needs() []report.Kind { panic("bad needs") }

// codePanic is a detector whose Code panics.
type codePanic struct{ fake }

func (codePanic) Code() string { panic("bad code") }

// TestRunNeedsPanic checks that a panic in Needs is recovered like one in Detect (B2).
func TestRunNeedsPanic(t *testing.T) {
	isolate(t)
	ds := []Detector{
		needsPanic{fake{code: "cpu.bad"}},
		fake{code: "cpu.ok", run: func() ([]report.Finding, error) {
			return []report.Finding{{Code: "cpu.ok", Evidence: []report.Evidence{{Metric: "ok"}}}}, nil
		}},
	}
	findings, notEvaluated, err := Run(context.Background(), ds, &analysis.Bundle{}, DefaultThresholds())
	if err != nil || fmt.Sprint(metrics(findings)) != "[ok]" {
		t.Fatalf("findings = %v, err = %v; want the finding of cpu.ok and no error", metrics(findings), err)
	}
	if len(notEvaluated) != 1 || notEvaluated[0].Code != "cpu.bad" || !strings.HasPrefix(notEvaluated[0].Reason, "panic:") {
		t.Fatalf("notEvaluated = %+v, want cpu.bad with a panic reason", notEvaluated)
	}
}

// TestRunCodePanic checks that a panic in Code does not stop the run (B2).
func TestRunCodePanic(t *testing.T) {
	isolate(t)
	ds := []Detector{
		codePanic{fake{code: "cpu.bad"}},
		fake{code: "cpu.ok", run: func() ([]report.Finding, error) {
			return []report.Finding{{Code: "cpu.ok", Evidence: []report.Evidence{{Metric: "ok"}}}}, nil
		}},
	}
	findings, notEvaluated, _ := Run(context.Background(), ds, &analysis.Bundle{}, DefaultThresholds())
	if fmt.Sprint(metrics(findings)) != "[ok]" {
		t.Fatalf("findings = %v, want the finding of cpu.ok", metrics(findings))
	}
	if len(notEvaluated) != 1 || !strings.HasPrefix(notEvaluated[0].Reason, "panic:") {
		t.Fatalf("notEvaluated = %+v, want one entry with a panic reason", notEvaluated)
	}
}

// TestRunNilBundle checks that a nil Bundle is an error, not a panic (B2).
func TestRunNilBundle(t *testing.T) {
	isolate(t)
	_, _, err := Run(context.Background(), []Detector{fake{code: "cpu.a"}}, nil, DefaultThresholds())
	if err == nil {
		t.Fatal("Run with a nil Bundle returned no error")
	}
}

// TestRunContextErrorFromDetect checks that a context error returned by Detect stops the run, even at the
// last detector, and that it is returned wrapped (B3).
func TestRunContextErrorFromDetect(t *testing.T) {
	isolate(t)
	ds := []Detector{
		fake{code: "a.ok", run: func() ([]report.Finding, error) {
			return []report.Finding{{Code: "a.ok", Evidence: []report.Evidence{{Metric: "ok"}}}}, nil
		}},
		fake{code: "z.last", run: func() ([]report.Finding, error) {
			return nil, fmt.Errorf("read: %w", context.DeadlineExceeded)
		}},
	}
	findings, notEvaluated, err := Run(context.Background(), ds, &analysis.Bundle{}, DefaultThresholds())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want it to wrap context.DeadlineExceeded", err)
	}
	if fmt.Sprint(metrics(findings)) != "[ok]" {
		t.Fatalf("findings = %v, want the finding made before the error", metrics(findings))
	}
	if len(notEvaluated) != 1 || notEvaluated[0].Code != "z.last" || !strings.HasPrefix(notEvaluated[0].Reason, "canceled:") {
		t.Fatalf("notEvaluated = %+v, want z.last with a canceled reason", notEvaluated)
	}
}

// TestRunSkippedReason checks that a missing profile that was skipped at capture gives the reason of the skip (B4).
func TestRunSkippedReason(t *testing.T) {
	isolate(t)
	b, err := analysis.Load([]analysis.Input{{Kind: report.KindMutex, Skipped: "block rate off"}}, analysis.Meta{}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ds := []Detector{fake{code: "conc.mutex", needs: []report.Kind{report.KindMutex}}}
	_, notEvaluated, _ := Run(context.Background(), ds, b, DefaultThresholds())
	want := "profile mutex not collected: block rate off"
	if len(notEvaluated) != 1 || notEvaluated[0].Reason != want {
		t.Fatalf("notEvaluated = %+v, want reason %q", notEvaluated, want)
	}
}

// TestRunNotEvaluable is the contract of an idle profile (RFC-0004 §10.1, 2026-11-26): a rule that returns an error wrapping
// ErrNotEvaluable is listed in notEvaluated with its reason, without the "error:" prefix, and it is not a failure of the run.
func TestRunNotEvaluable(t *testing.T) {
	b, err := analysis.Load([]analysis.Input{{Kind: report.KindMutex, Skipped: "off"}}, analysis.Meta{}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	reason := "idle: cpu total 500ms below 1s"
	skip := fake{code: "cpu.hot_path", run: func() ([]report.Finding, error) {
		return nil, NotEvaluable(reason)
	}}
	fs, notEval, err := Run(context.Background(), []Detector{skip}, b, DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v; quer nil", err)
	}
	if len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum", fs)
	}
	if len(notEval) != 1 || notEval[0].Code != "cpu.hot_path" || notEval[0].Reason != reason {
		t.Fatalf("notEvaluated = %+v; quer cpu.hot_path com motivo %q", notEval, reason)
	}
	if !errors.Is(NotEvaluable(reason), ErrNotEvaluable) {
		t.Fatal("NotEvaluable não satisfaz ErrNotEvaluable")
	}
}

// TestIsWordBoundaries is the edge of the alphabet of a threshold name: a, z, 0, 9 and underscore are words, and the bytes next to
// them (the sign of '`', '{', '/', ':', '@', 'A') are not.
func TestIsWordBoundaries(t *testing.T) {
	for _, s := range []string{"a", "z", "0", "9", "_", "a_0z9"} {
		if !isWord(s) {
			t.Errorf("isWord(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"`", "{", "/", ":", "@", "A", "a-b"} {
		if isWord(s) {
			t.Errorf("isWord(%q) = true, want false", s)
		}
	}
}

// TestMergeTiesKeepInputOrder is the last key of the report order: findings equal in severity, confidence, value, code, function and line
// keep their input order (they differ only in the file, so they do not fuse). A strict comparison of Location.Line is what keeps the
// sort from swapping them.
func TestMergeTiesKeepInputOrder(t *testing.T) {
	base := report.Finding{Code: "x.code", Severity: report.SeverityLow, Confidence: report.ConfidenceLow,
		Evidence: []report.Evidence{{Value: 1}}}
	a, b := base, base
	a.Location = report.Location{Function: "f", Line: 3, File: "a.go"}
	b.Location = report.Location{Function: "f", Line: 3, File: "b.go"}
	out := Merge([]report.Finding{a, b})
	if len(out) != 2 || out[0].Location.File != "a.go" || out[1].Location.File != "b.go" {
		t.Errorf("ordem = %+v; quer a.go antes de b.go, na ordem de entrada", out)
	}
}

// Mutantes equivalentes de detector/merge.go, detector.go, symbols.go e thresholds.go (ADR-0019 item 7), registrados aqui com o motivo.
// merge.go 34:24 e 37:26 (> vira >=) não são equivalentes: TestMergeUnknownRankKeepsFirst os mata, porque o posto 0 é compartilhado
// por todo valor fora da escala.
//   - merge.go 50:13, 53:13, 56:13 (ra > rb vira ra >= rb) e 59:17, 62:30 (< vira <=): ficam dentro de um if que exige ra != rb ou
//     a.Code != b.Code, então o >= e o <= nunca são avaliados com operandos iguais.
//   - detector.go 47:67 e 96:67 (< vira <= na ordenação por Code): os códigos são únicos, porque Register entra em pânico com código
//     repetido e WithDetectors (options.go da raiz) recusa código repetido, então o caso de empate não ocorre pela API pública.
//   - thresholds.go 99:59 (Name < vira <=): os nomes são chaves de mapa, portanto únicos; o empate não ocorre.
//   - symbols.go 139:44 (i >= 0 vira i > 0 em pkgOf): só difere quando o nome depois da última barra começa com ponto, o que um símbolo
//     Go real não tem (o nome do pacote nunca é vazio).

// TestRunTraceKind checks missing for the trace kind (RFC-0008 §5 R5): a whole trace and a truncated one count as present, and are
// judged; an unreadable trace or a session without one lists the rule as not evaluated, with the reason of the read or of the skip.
func TestRunTraceKind(t *testing.T) {
	isolate(t)
	ran := func() ([]report.Finding, error) { return []report.Finding{{Code: "rt.gc_latency"}}, nil }
	ds := []Detector{fake{code: "rt.gc_latency", needs: []report.Kind{report.KindTrace}, run: ran}}
	read := func(name string) []byte {
		data, err := os.ReadFile("../tracex/testdata/go1.27/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	cases := []struct {
		name     string
		in       []analysis.Input
		findings int
		reason   string
	}{
		{"whole", []analysis.Input{{Kind: report.KindTrace, Data: read("hotpath.trace")}}, 1, ""},
		{"truncated", []analysis.Input{{Kind: report.KindTrace, Data: read("truncated.trace")}}, 1, ""},
		{"unreadable", []analysis.Input{{Kind: report.KindTrace, Data: read("garbage.trace")}}, 0, "trace não lido: "},
		{"absent", []analysis.Input{{Kind: report.KindCPU, Skipped: "cpu desligada"}}, 0, "profile trace not collected"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := analysis.Load(c.in, analysis.Meta{}, analysis.Options{})
			if err != nil {
				t.Fatal(err)
			}
			fs, ne, _ := Run(context.Background(), ds, b, DefaultThresholds())
			if len(fs) != c.findings {
				t.Fatalf("findings = %d, want %d (notEvaluated %+v)", len(fs), c.findings, ne)
			}
			if c.findings == 0 && (len(ne) != 1 || !strings.Contains(ne[0].Reason, c.reason)) {
				t.Fatalf("notEvaluated = %+v, want reason containing %q", ne, c.reason)
			}
		})
	}
}
