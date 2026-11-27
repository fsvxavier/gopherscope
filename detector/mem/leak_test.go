// File leak_test.go holds the synthetic cases of mem.leak (RFC-0005 §5 R1, §9 T8; PRJ-08 §3 first layer): the rule with two
// portraits, its two conditions, the exact limits, the growth from zero, the projection per hour, the subtype and the single
// portrait that gives at most an info (PRJ-04 §6 rule 2).

package mem

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

const (
	mib = 1 << 20
	gib = 1 << 30
)

// detect runs the rule on b with th and fails the test on an error.
func detect(t *testing.T, b *analysis.Bundle, th detector.Thresholds) []report.Finding {
	t.Helper()
	fs, err := leak.Detect(context.Background(), b, th)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return fs
}

// evidenceOf returns the evidence of f named metric, and false when f has none.
func evidenceOf(f report.Finding, metric string) (report.Evidence, bool) {
	for _, e := range f.Evidence {
		if e.Metric == metric {
			return e, true
		}
	}
	return report.Evidence{}, false
}

// wantEvidence fails the test when f lacks metric or its value differs from want.
func wantEvidence(t *testing.T, f report.Finding, metric string, want float64) report.Evidence {
	t.Helper()
	e, ok := evidenceOf(f, metric)
	if !ok {
		t.Fatalf("evidência %s ausente: %+v", metric, f.Evidence)
	}
	if math.Abs(e.Value-want) > 1e-9 {
		t.Errorf("evidência %s = %v, quer %v", metric, e.Value, want)
	}
	return e
}

// TestLeakFires is the case of RFC-0005 §5 R1 with the numbers of the rule: 40 MiB grows to 52 MiB in 60 s.
func TestLeakFires(t *testing.T) {
	b := bundleOf(t, []sample{retained(42, 40*mib)}, []sample{retained(42, 52*mib)}, time.Minute)
	fs := detect(t, b, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("quer 1 achado, veio %d: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Code != "mem.leak" || f.Severity != report.SeverityMedium || f.Confidence != report.ConfidenceMedium {
		t.Errorf("código %s, severidade %s, confiança %s; quer mem.leak, medium, medium", f.Code, f.Severity, f.Confidence)
	}
	if f.Location.Line != 42 || f.Location.Function != "example.com/app/cache.(*Store).Put" {
		t.Errorf("local %s:%d; quer o quadro do usuário na linha 42", f.Location.Function, f.Location.Line)
	}
	if len(f.Evidence) == 0 || f.Evidence[0].Metric != "inuse_growth" {
		t.Errorf("primeira evidência deve ser inuse_growth (é a que o texto usa): %+v", f.Evidence)
	}
	g := wantEvidence(t, f, "inuse_growth", 12*mib)
	if g.Threshold != 8*mib || g.WindowNS != int64(time.Minute) {
		t.Errorf("inuse_growth: limiar %v, janela %d ns; quer 8 MiB e 60e9 ns", g.Threshold, g.WindowNS)
	}
	wantEvidence(t, f, "inuse_first", 40*mib)
	wantEvidence(t, f, "inuse_second", 52*mib)
	r := wantEvidence(t, f, "growth_ratio", 0.30)
	if math.Abs(r.Threshold-0.20) > 1e-9 {
		t.Errorf("growth_ratio: limiar %v; quer 0.20", r.Threshold)
	}
	wantEvidence(t, f, "bytes_per_minute", 12*mib)
}

// TestBothConditions checks that the two conditions are joined by "e": a large growth that is a small share of the first
// portrait, and a large share of a small base, are both silent (RFC-0005 §5 R1).
func TestBothConditions(t *testing.T) {
	cases := []struct {
		name        string
		first, last int64
	}{
		{"bytes sem razão", 100 * mib, 109 * mib},
		{"razão sem bytes", 10 * mib, 13 * mib},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bundleOf(t, []sample{retained(42, c.first)}, []sample{retained(42, c.last)}, time.Minute)
			if fs := detect(t, b, detector.DefaultThresholds()); len(fs) != 0 {
				t.Errorf("quer nenhum achado, veio %+v", fs)
			}
		})
	}
}

// TestLeakExact checks the limits themselves: growth equal to the bytes limit does not fire, and a ratio equal to the
// ratio limit does not fire either (both comparisons are strict).
func TestLeakExact(t *testing.T) {
	cases := []struct {
		name        string
		first, last int64
	}{
		{"8 MiB exatos com razão de 25%", 32 * mib, 40 * mib},
		{"9 MiB com razão de exatamente 20%", 45 * mib, 54 * mib},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bundleOf(t, []sample{retained(42, c.first)}, []sample{retained(42, c.last)}, time.Minute)
			if fs := detect(t, b, detector.DefaultThresholds()); len(fs) != 0 {
				t.Errorf("quer nenhum achado no limiar exato, veio %+v", fs)
			}
		})
	}
}

// TestGrowthFromZero checks a site that was empty at the first portrait: the ratio has no base, so it is left out of the
// evidence and nothing divides by zero.
func TestGrowthFromZero(t *testing.T) {
	b := bundleOf(t, []sample{}, []sample{retained(42, 20*mib)}, time.Minute)
	fs := detect(t, b, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("quer 1 achado com base zero, veio %d", len(fs))
	}
	if _, ok := evidenceOf(fs[0], "growth_ratio"); ok {
		t.Errorf("growth_ratio não deve aparecer com base zero: %+v", fs[0].Evidence)
	}
	wantEvidence(t, fs[0], "inuse_growth", 20*mib)
}

// TestRatePerHour checks the projection: the rate comes from the interval between the portraits (60 s here), and
// 20 MiB in that interval is 1,2 GiB per hour, above the 1 GiB limit, so the severity is critical.
func TestRatePerHour(t *testing.T) {
	cases := []struct {
		name     string
		growth   int64
		severity report.Severity
	}{
		{"20 MiB em 60 s são 1,2 GiB por hora", 20 * mib, report.SeverityCritical},
		{"12 MiB em 60 s são 720 MiB por hora", 12 * mib, report.SeverityMedium},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bundleOf(t, []sample{retained(42, 40*mib)}, []sample{retained(42, 40*mib+c.growth)}, time.Minute)
			fs := detect(t, b, detector.DefaultThresholds())
			if len(fs) != 1 {
				t.Fatalf("quer 1 achado, veio %d", len(fs))
			}
			if fs[0].Severity != c.severity {
				t.Errorf("severidade %s; quer %s", fs[0].Severity, c.severity)
			}
		})
	}
}

// TestRateUsesInterval checks that the projection uses the interval between the portraits: the same 12 MiB over 10 minutes
// is 72 MiB per hour, and must not be read as the 60 s of the CPU window (the bug of RFC-0005 §5 R1).
func TestRateUsesInterval(t *testing.T) {
	b := bundleOf(t, []sample{retained(42, 40*mib)}, []sample{retained(42, 52*mib)}, 10*time.Minute)
	fs := detect(t, b, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("quer 1 achado, veio %d", len(fs))
	}
	if fs[0].Severity != report.SeverityMedium {
		t.Errorf("severidade %s; quer medium: 72 MiB por hora não passa de 1 GiB", fs[0].Severity)
	}
	// 12 MiB in 10 minutes is 1,2 MiB per minute; the 60 s of the CPU window would give 12 MiB per minute.
	wantEvidence(t, fs[0], "bytes_per_minute", 1.2*mib)
}

// TestSubtype checks the subtype given by the frames between the leaf and the user frame: a map insertion, a slice growth,
// or none of them.
func TestSubtype(t *testing.T) {
	mapFrames := []frame{
		{fn: "runtime.mallocgc", file: "/usr/local/go/src/runtime/malloc.go", line: 1},
		{fn: "runtime.mapassign_faststr", file: "/usr/local/go/src/runtime/map_faststr.go", line: 1},
	}
	sliceFrames := []frame{
		{fn: "runtime.mallocgc", file: "/usr/local/go/src/runtime/malloc.go", line: 1},
		{fn: "runtime.growslice", file: "/usr/local/go/src/runtime/slice.go", line: 1},
	}
	cases := []struct {
		name    string
		leaves  []frame
		subtype string
	}{
		{"inserção em map", mapFrames, "map_growth"},
		{"crescimento de slice", sliceFrames, "slice_growth"},
		{"outra alocação", mallocFrames, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := sample{stack: append(append([]frame(nil), c.leaves...), userFrame(42)), inuse: 52 * mib}
			b := bundleOf(t, []sample{}, []sample{s}, time.Minute)
			fs := detect(t, b, detector.DefaultThresholds())
			if len(fs) != 1 {
				t.Fatalf("quer 1 achado, veio %d", len(fs))
			}
			if fs[0].Subtype != c.subtype {
				t.Errorf("subtipo %q; quer %q", fs[0].Subtype, c.subtype)
			}
		})
	}
}

// TestNegativeIgnored checks that a site that shrank does not fire, and that a shrink is not read as growth.
func TestNegativeIgnored(t *testing.T) {
	b := bundleOf(t, []sample{retained(42, 50*mib)}, []sample{retained(42, 20*mib)}, time.Minute)
	if fs := detect(t, b, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("quer nenhum achado para um local que encolheu, veio %+v", fs)
	}
}

// TestSingleSnapshotInfo is T8 of RFC-0005 §9 and PRJ-04 §6 rule 2: with one portrait, mem.leak says nothing above info,
// and lists the largest retainers. Six sites give five rows of evidence, the top five by inuse_space.
func TestSingleSnapshotInfo(t *testing.T) {
	var s []sample
	for i := int64(1); i <= 6; i++ {
		s = append(s, retained(40+i, i*mib))
	}
	b := bundleOf(t, nil, s, time.Minute)
	fs := detect(t, b, detector.DefaultThresholds())
	if len(fs) > 1 {
		t.Fatalf("com um só retrato quer no máximo 1 achado, veio %d", len(fs))
	}
	if len(fs) == 0 {
		t.Fatal("com um só retrato quer o achado info com os maiores retentores")
	}
	f := fs[0]
	if f.Severity != report.SeverityInfo {
		t.Errorf("severidade %s; com um só retrato quer info", f.Severity)
	}
	if f.Subtype != "retainers" {
		t.Errorf("subtipo %q; quer retainers", f.Subtype)
	}
	if len(f.Evidence) != 5 {
		t.Fatalf("evidência com %d linhas; quer 5", len(f.Evidence))
	}
	if f.Evidence[0].Value != 6*mib {
		t.Errorf("maior retentor = %v; quer 6 MiB", f.Evidence[0].Value)
	}
}

// TestDefaultsMatchRFC checks the declared defaults against the table of RFC-0005 §5 (ADR-0013 §2).
func TestDefaultsMatchRFC(t *testing.T) {
	th := detector.DefaultThresholds()
	want := map[string]float64{
		"mem.leak_min_growth_bytes":        8 * mib,
		"mem.leak_min_growth_ratio":        0.20,
		"mem.leak_critical_bytes_per_hour": 1 * gib,
	}
	for name, v := range want {
		if got := th.Get(name); got != v {
			t.Errorf("%s = %v; quer %v (RFC-0005 §5)", name, got, v)
		}
	}
}

// TestLeakCodeOnly fails when the rule reports a code other than mem.leak, so the evidence of the other rules stays apart.
func TestLeakCodeOnly(t *testing.T) {
	if got := leak.Code(); got != "mem.leak" {
		t.Errorf("Code() = %q; quer mem.leak", got)
	}
}

// TestLeakNeedsHeap checks that the rule reads the heap profile (RFC-0005 §3).
func TestLeakNeedsHeap(t *testing.T) {
	needs := leak.Needs()
	if len(needs) != 1 || needs[0] != report.KindHeap {
		t.Errorf("Needs() = %v; quer [heap]", needs)
	}
}

// TestNoHeap checks that the rule gives nothing, and no error, on a session without a heap view.
func TestNoHeap(t *testing.T) {
	fs, err := leak.Detect(context.Background(), &analysis.Bundle{}, detector.DefaultThresholds())
	if err != nil || len(fs) != 0 {
		t.Errorf("sem heap quer nil e nenhum achado, veio %+v, %v", fs, err)
	}
}

// TestSingleEmpty checks that a single portrait with no sample gives no finding.
func TestSingleEmpty(t *testing.T) {
	b := bundleOf(t, nil, []sample{}, time.Minute)
	if fs := detect(t, b, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("sem amostras quer nenhum achado, veio %+v", fs)
	}
}

// TestNearestSite checks a site without a user frame: the growth is charged to the nearest frame that is not runtime
// (ADR-0005), and the subtype is read from the frames below that frame.
func TestNearestSite(t *testing.T) {
	lib := frame{fn: "example.com/other/lib.Put", file: "/src/example.com/other/lib/lib.go", line: 9}
	stack := append(append([]frame(nil), mallocFrames...), frame{fn: "runtime.mapassign_faststr", file: "/usr/local/go/src/runtime/map_faststr.go", line: 1}, lib)
	b := bundleOf(t, []sample{}, []sample{{stack: stack, inuse: 20 * mib}}, time.Minute)
	fs := detect(t, b, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("quer 1 achado, veio %d", len(fs))
	}
	if fs[0].Attribution != report.AttributionNearest || fs[0].Location.Function != lib.fn {
		t.Errorf("atribuição %s em %s; quer nearest em %s", fs[0].Attribution, fs[0].Location.Function, lib.fn)
	}
	if fs[0].Subtype != "map_growth" {
		t.Errorf("subtipo %q; quer map_growth", fs[0].Subtype)
	}
}

// TestSiteWithTwoSamples checks that a site keeps the subtype of any of its samples, even when its first sample has none, and
// that a sample with no site (only runtime frames) is left out of the subtypes.
func TestSiteWithTwoSamples(t *testing.T) {
	plain := retained(42, 4*mib)
	mapped := sample{stack: append([]frame{{fn: "runtime.mapassign", file: "/usr/local/go/src/runtime/map.go", line: 1}}, userFrame(42)), inuse: 4 * mib}
	again := mapped
	runtimeOnly := sample{stack: []frame{{fn: "runtime.mallocgc", file: "/usr/local/go/src/runtime/malloc.go", line: 1}}, inuse: 4 * mib}
	b := bundleOf(t, []sample{}, []sample{plain, mapped, again, runtimeOnly}, time.Minute)
	fs := detect(t, b, detector.DefaultThresholds())
	if len(fs) != 1 || fs[0].Subtype != "map_growth" {
		t.Errorf("quer um achado com map_growth, veio %+v", fs)
	}
}

// TestNoInuseSpace checks that a heap view without inuse_space is an error, not a silent zero (RFC-0003 §3).
func TestNoInuseSpace(t *testing.T) {
	cpuLike := profileOf([][2]string{{"samples", "count"}}, []sample{retained(42, 5*mib)})
	single := bundleOf(t, nil, []sample{}, time.Minute)
	_ = single
	load := func(first []byte, second []byte, span time.Duration) *analysis.Bundle {
		var in []analysis.Input
		if first != nil {
			in = append(in, analysis.Input{Kind: report.KindHeap, Name: "first", Data: first, TakenAt: synthTime})
		}
		in = append(in, analysis.Input{Kind: report.KindHeap, Name: "second", Data: second, TakenAt: synthTime.Add(span)})
		b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: testMainModule})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		return b
	}
	if _, err := leak.Detect(context.Background(), load(nil, cpuLike, 0), detector.DefaultThresholds()); err == nil {
		t.Error("retrato único sem inuse_space quer erro")
	}
	if _, err := leak.Detect(context.Background(), load(cpuLike, cpuLike, time.Minute), detector.DefaultThresholds()); err == nil {
		t.Error("par sem inuse_space quer erro")
	}
}

// TestSingleSnapshotText checks what the reader sees of one portrait: the text names the largest retainer and never says that
// memory grows, in both languages (PRJ-04 §6 rule 2).
func TestSingleSnapshotText(t *testing.T) {
	var s []sample
	for i := int64(1); i <= 6; i++ {
		s = append(s, retained(40+i, i*mib))
	}
	fs := detect(t, bundleOf(t, nil, s, time.Minute), detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("quer 1 achado, veio %d", len(fs))
	}
	for _, lang := range report.Langs() {
		tx, err := report.RenderText(fs[0], lang)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		all := tx.Title + " " + tx.Why + " " + tx.Fix
		for _, w := range []string{"cresc", "grow", "a mais", "more between", "crec", "de más"} {
			if strings.Contains(all, w) {
				t.Errorf("%s: o texto de um retrato contém %q: %q", lang, w, all)
			}
		}
	}
}

// TestLeakWarmupLowersConfidence checks R11 of RFC-0003: a process in warm-up gives its growth finding low confidence, and a
// process past warm-up keeps medium (RFC-0005 §5 R1).
func TestLeakWarmupLowersConfidence(t *testing.T) {
	cases := []struct {
		name   string
		uptime time.Duration
		want   report.Confidence
	}{
		{"em aquecimento, 10 s de vida", 10 * time.Second, report.ConfidenceLow},
		{"após o aquecimento, 1 h de vida", time.Hour, report.ConfidenceMedium},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bundleUptime(t, []sample{retained(42, 40*mib)}, []sample{retained(42, 52*mib)}, time.Minute, c.uptime)
			fs := detect(t, b, detector.DefaultThresholds())
			if len(fs) != 1 {
				t.Fatalf("quer 1 achado, veio %d", len(fs))
			}
			if fs[0].Confidence != c.want {
				t.Errorf("confiança %s; quer %s", fs[0].Confidence, c.want)
			}
		})
	}
}

// TestZeroInterval checks two portraits with the same instant: there is no rate to project, so the rule is not evaluable,
// and it does not report a bytes_per_minute of zero (RFC-0005 §5 R1, detector.NotEvaluable).
func TestZeroInterval(t *testing.T) {
	b := bundleOf(t, []sample{retained(42, 40*mib)}, []sample{retained(42, 52*mib)}, 0)
	fs, err := leak.Detect(context.Background(), b, detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Fatalf("erro %v; quer detector.ErrNotEvaluable", err)
	}
	if err.Error() != "zero interval between snapshots" {
		t.Errorf("motivo %q; quer %q", err.Error(), "zero interval between snapshots")
	}
	if len(fs) != 0 {
		t.Errorf("quer nenhum achado, veio %+v", fs)
	}
}

// TestLeakCriticalExact is the boundary of the critical severity: a projection of exactly cdr_critical_rate is medium, because the
// rule compares with "above". 12 MiB in 60 s project to 720 MiB per hour.
func TestLeakCriticalExact(t *testing.T) {
	th := detector.DefaultThresholds()
	th[thCriticalRate] = 720 * mib
	b := bundleOf(t, []sample{retained(42, 40*mib)}, []sample{retained(42, 52*mib)}, time.Minute)
	fs := detect(t, b, th)
	if len(fs) != 1 || fs[0].Severity != report.SeverityMedium {
		t.Fatalf("projection equal to the critical rate: findings %+v, quer 1 medium", fs)
	}
}

// TestSiteIndexFrame is the frame that a sample is charged to: the user frame when Site found one, even when a non-runtime frame
// comes first; without a user frame, the first frame that is not runtime.
func TestSiteIndexFrame(t *testing.T) {
	std := analysis.Frame{Function: "strings.Index", Origin: report.OriginStdlib}
	user := analysis.Frame{Function: "main.F", Origin: report.OriginUser}
	rt := analysis.Frame{Function: "runtime.gopark", Origin: report.OriginRuntime}
	if got := siteIndex(analysis.StackSample{Stack: []analysis.Frame{std, user}, UserFrame: 1}); got != 1 {
		t.Errorf("siteIndex with user frame at 1 = %d, quer 1", got)
	}
	if got := siteIndex(analysis.StackSample{Stack: []analysis.Frame{rt, std}, UserFrame: -1}); got != 1 {
		t.Errorf("siteIndex without user frame = %d, quer 1 (primeiro frame que não é runtime)", got)
	}
}

// Mutantes equivalentes de mem/leak.go (ADR-0019 item 7), registrados aqui com o motivo:
//   - 138:14 (g.Value <= 0 vira < 0): com g.Value 0, a comparação seguinte, 0 <= minBytes, já manda continuar, porque minBytes tem
//     domínio mínimo 0 (DeclareThreshold).
//   - 145:12 (first > 0 vira >= 0): com first 0, ratio vira +Inf, mas ratio só é lido dentro do mesmo if e na evidência, que continua
//     exigindo first > 0; o achado não muda.
//   - 191:16 (len(sites) > retainerRows vira >=): com len igual ao limite, sites[:retainerRows] é a própria fatia.
//   - 241:17 (UserFrame >= 0 vira > 0): com UserFrame 0, o frame 0 é do usuário, então o laço devolve 0 do mesmo jeito.
//   - 241:37 (UserFrame < len vira <=): UserFrame, quando não é -1, é índice de Stack (StackSample.Site); igual a len nunca ocorre.
