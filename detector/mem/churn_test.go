// File churn_test.go holds the synthetic cases of mem.alloc_churn (RFC-0005 §5 R2, §9 T3, T4; PRJ-08 §3 first layer): the share and the
// retained ratio with their exact limits, the subtypes from the CPU profile, the confidence without it, the minimum volume, the delta of
// a pair, and the cases that are not evaluable.

package mem

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// churnCase is a profile of 1 GiB in which one site, at line 42 of Build, allocates alloc bytes and keeps inuse bytes, and a second
// site keeps everything it allocates, so that it never is a churn itself.
func churnCase(stack []frame, alloc, inuse int64) []sample {
	return []sample{
		allocSample(stack, 100, alloc, inuse),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(77)}, 1000, gib-alloc, gib-alloc),
	}
}

// poolCPU is the CPU evidence of a site with a generic allocation: its callee is runtime.mallocgc, which is not a subtype.
func poolCPU(n int64) []sample {
	return []sample{cpuAt(rtFrame("runtime.mallocgc"), xFrame(42), n)}
}

// TestChurnFires is R2 with the numbers of the rule: 150 MiB allocated of 1 GiB, of which 3 MiB are kept. With the CPU profile the
// confidence is high (PRJ-04 §3.2); a single portrait says in its note that the window counts from the start of the process.
func TestChurnFires(t *testing.T) {
	b := bundleKinds(t, churnCase([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, 150*mib, 3*mib), poolCPU(20))
	f := wantOneAt(t, runOne(t, churn, b), "mem.alloc_churn", 42)
	if f.Confidence != report.ConfidenceHigh {
		t.Errorf("confiança %s, quer high (PRJ-04 §3.2)", f.Confidence)
	}
	wantEvidence(t, f, "alloc_share", float64(150*mib)/float64(gib))
	wantEvidence(t, f, "retained_ratio", 3.0/150.0)
	if f.Evidence[0].Note != "since process start" {
		t.Errorf("nota da evidência primária = %q, quer %q", f.Evidence[0].Note, "since process start")
	}
	if f.Evidence[0].WindowNS != 0 {
		t.Errorf("janela = %d com um retrato, quer 0", f.Evidence[0].WindowNS)
	}
}

// TestChurnConfidenceWithoutCPU: without the CPU profile the subtype is pool and the confidence drops one level (RFC-0005 §10.1).
func TestChurnConfidenceWithoutCPU(t *testing.T) {
	b := bundleKinds(t, churnCase([]frame{rtFrame("runtime.growslice"), xFrame(42)}, 150*mib, 3*mib), nil)
	f := wantOneAt(t, runOne(t, churn, b), "mem.alloc_churn", 42)
	if f.Confidence != report.ConfidenceMedium || f.Subtype != "pool" {
		t.Errorf("sem CPU: confiança %s subtipo %q, quer medium e pool", f.Confidence, f.Subtype)
	}
}

// TestChurnNotFires: a site with 15% of the allocation and 40% of it kept is retention, not churn (R2); a site with 9% is below the
// share limit.
func TestChurnNotFires(t *testing.T) {
	cases := []struct {
		name         string
		alloc, inuse int64
	}{
		{"15% com retenção de 40%", 150 * mib, 60 * mib},
		{"9% sem retenção", gib * 9 / 100, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bundleKinds(t, churnCase([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, c.alloc, c.inuse), poolCPU(20))
			if fs := runOne(t, churn, b); len(fs) != 0 {
				t.Fatalf("achados %+v, quer nenhum", fs)
			}
		})
	}
}

// TestChurnExact: the limits are strict. A site at exactly 10% of the allocation, or at exactly 5% retained, is not a churn. The total
// is 1000 MiB, so both ratios are exact in binary.
func TestChurnExact(t *testing.T) {
	samples := []sample{
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, 1, 100*mib, 0),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(43)}, 1, 200*mib, 10*mib),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(77)}, 1, 700*mib, 700*mib),
	}
	if fs := runOne(t, churn, bundleKinds(t, samples, nil)); len(fs) != 0 {
		t.Fatalf("achados %+v, quer nenhum no limite exato", fs)
	}
}

// TestChurnSubtype is the subtype of R2 from the CPU profile: the helper that the site called, with enough samples, gives its subtype.
// Without enough samples, or without any helper, the subtype is pool.
func TestChurnSubtype(t *testing.T) {
	stack := []frame{rtFrame("runtime.mallocgc"), xFrame(42)}
	cases := []struct {
		name string
		cpu  []sample
		want string
	}{
		{"growslice", []sample{cpuAt(rtFrame("runtime.growslice"), xFrame(42), 20)}, "growslice"},
		{"slicebytetostring", []sample{cpuAt(rtFrame("runtime.slicebytetostring"), xFrame(42), 20)}, "bytes_string_conv"},
		{"stringtoslicebyte", []sample{cpuAt(rtFrame("runtime.stringtoslicebyte"), xFrame(42), 20)}, "bytes_string_conv"},
		{"amostras abaixo do limite", []sample{cpuAt(rtFrame("runtime.growslice"), xFrame(42), 3)}, "pool"},
		{"amostras no limite", []sample{cpuAt(rtFrame("runtime.growslice"), xFrame(42), 4)}, "growslice"},
		{"helper que não é subtipo", poolCPU(20), "pool"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bundleKinds(t, churnCase(stack, 150*mib, 3*mib), c.cpu)
			f := wantOneAt(t, runOne(t, churn, b), "mem.alloc_churn", 42)
			if f.Subtype != c.want {
				t.Fatalf("subtipo = %q, quer %q", f.Subtype, c.want)
			}
		})
	}
}

// TestChurnMinBytes: a window that allocates less than mem.churn_min_bytes is not evaluable, however large its share. A collector
// that allocates 1 MB in a program that allocates nothing gives such a share (RFC-0005 §10.1, 2026-11-26).
func TestChurnMinBytes(t *testing.T) {
	small := []sample{
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, 10, 1*mib, 0),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(77)}, 10, 1*mib, 1*mib),
	}
	_, err := churn.Detect(context.Background(), bundleKinds(t, small, nil), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Fatalf("erro %v, quer ErrNotEvaluable por volume abaixo do mínimo", err)
	}
}

// TestChurnUsesDelta is R2 with a pair: the share is the delta of alloc_space, not the total since the start. In the first case the
// delta gives 50 MiB of 1 GiB, which is not a churn, while the cumulative 950 MiB of 1.9 GiB would be. In the second the delta gives
// 150 MiB, which is a churn, and its evidence carries the window of the pair.
func TestChurnUsesDelta(t *testing.T) {
	stack := []frame{rtFrame("runtime.mallocgc"), xFrame(42)}
	build := []frame{rtFrame("runtime.mallocgc"), xFrame(77)}

	first := []sample{allocSample(stack, 100, 900*mib, 1*mib)}
	quiet := []sample{allocSample(stack, 120, 950*mib, 3*mib), allocSample(build, 1000, 974*mib, 974*mib)}
	if fs := runOne(t, churn, bundleOf(t, first, quiet, time.Minute)); len(fs) != 0 {
		t.Fatalf("com delta de 50 MiB de 1 GiB saiu %+v, quer nenhum", fs)
	}

	loud := []sample{allocSample(stack, 120, 1050*mib, 3*mib), allocSample(build, 1000, 874*mib, 874*mib)}
	f := wantOneAt(t, runOne(t, churn, bundleOf(t, first, loud, time.Minute)), "mem.alloc_churn", 42)
	if f.Evidence[0].WindowNS != int64(time.Minute) {
		t.Errorf("janela = %d, quer %d (o intervalo do par)", f.Evidence[0].WindowNS, int64(time.Minute))
	}
	if f.Evidence[0].Note != "" {
		t.Errorf("nota = %q com par; a janela já diz o período", f.Evidence[0].Note)
	}
}

// TestChurnNotEvaluable: two portraits at the same instant have no rate, and a profile without allocation has no total to share.
// Both are not evaluable, not findings (detector.NotEvaluable).
func TestChurnNotEvaluable(t *testing.T) {
	stack := []frame{rtFrame("runtime.mallocgc"), xFrame(42)}
	pair := bundleOf(t, []sample{allocSample(stack, 1, 1, 0)}, []sample{allocSample(stack, 2, 2, 0)}, 0)
	if _, err := churn.Detect(context.Background(), pair, detector.DefaultThresholds()); !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("intervalo zero: erro %v, quer ErrNotEvaluable", err)
	}
	empty := bundleOf(t, nil, []sample{allocSample(stack, 0, 0, 0)}, 0)
	if _, err := churn.Detect(context.Background(), empty, detector.DefaultThresholds()); !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("sem alocação: erro %v, quer ErrNotEvaluable", err)
	}
}

// TestChurnSubtypeSkipsRace: under -race the append of a site is instrumented, so a race helper sits between the site and the growth
// helper; the subtype is read past it (RFC-0005 §10.1, 2026-11-26).
func TestChurnSubtypeSkipsRace(t *testing.T) {
	stack := []frame{rtFrame("runtime.mallocgc"), xFrame(42)}
	cpu := []sample{{stack: []frame{rtFrame("runtime.growslice"), rtFrame("runtime.racecalladdr"), xFrame(42)}, values: []int64{20, 0}}}
	b := bundleKinds(t, churnCase(stack, 150*mib, 3*mib), cpu)
	f := wantOneAt(t, runOne(t, churn, b), "mem.alloc_churn", 42)
	if f.Subtype != "growslice" {
		t.Fatalf("subtipo = %q, quer growslice com helper de race no meio", f.Subtype)
	}
}

// TestHeapValuesMissing: a heap profile without the allocation values (alloc_objects, alloc_space) cannot be read, and the rules that read
// them return that error. A profile with alloc_space but without inuse_space fails only in mem.alloc_churn, the rule that reads inuse_space.
func TestHeapValuesMissing(t *testing.T) {
	all4 := []detector.Detector{concat, readall, escape, churn}
	cases := []struct {
		name    string
		types   [][2]string
		vals    int
		failing []detector.Detector
	}{
		{"sem valores de alocação", [][2]string{{"inuse_space", "bytes"}}, 1, all4},
		{"sem inuse_space", [][2]string{{"alloc_objects", "count"}, {"alloc_space", "bytes"}}, 2, []detector.Detector{churn}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := sample{stack: []frame{xFrame(42)}, values: make([]int64, c.vals)}
			for i := range s.values {
				s.values[i] = 1 << 30
			}
			in := []analysis.Input{
				{Kind: report.KindHeap, Name: "heap", Data: profileOf(c.types, []sample{s}), TakenAt: synthTime},
				{Kind: report.KindCPU, Name: "cpu", Data: cpuProfile(objectCPU(20)), TakenAt: synthTime, Duration: time.Second},
			}
			b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: testMainModule})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			for _, d := range c.failing {
				if _, err := d.Detect(context.Background(), b, detector.DefaultThresholds()); err == nil {
					t.Errorf("%s: sem erro com o perfil incompleto", d.Code())
				}
			}
		})
	}
}

// TestChurnZeroAlloc: a window with no alloc_space at all is not evaluable for that reason, not for the volume.
func TestChurnZeroAlloc(t *testing.T) {
	zero := []sample{allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, 0, 0, 0)}
	_, err := churn.Detect(context.Background(), bundleKinds(t, zero, poolCPU(20)), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Fatalf("erro %v, quer ErrNotEvaluable", err)
	}
	if err != nil && err.Error() != "no alloc_space in the window" {
		t.Errorf("motivo %q, quer o de volume zero", err.Error())
	}
}

// TestChurnMinBytesExact: an allocation volume of exactly mem.churn_min_bytes (16 MiB) is evaluated, because the test is "below".
func TestChurnMinBytesExact(t *testing.T) {
	small := []sample{
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, 10, 8*mib, 0),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(77)}, 10, 8*mib, 0),
	}
	if _, err := churn.Detect(context.Background(), bundleKinds(t, small, nil), detector.DefaultThresholds()); errors.Is(err, detector.ErrNotEvaluable) {
		t.Fatalf("erro %v, quer avaliado no volume exato do limite", err)
	}
}

// TestChurnThresholdEvidence pins the threshold of the allocation evidence: the share limit times the window total. churnCase adds a
// second site, so the total is 1 GiB and the threshold is 0.10 of it.
func TestChurnThresholdEvidence(t *testing.T) {
	stack := []frame{rtFrame("runtime.mallocgc"), xFrame(42)}
	f := wantOneAt(t, runOne(t, churn, bundleKinds(t, churnCase(stack, 150*mib, 3*mib), poolCPU(20))), "mem.alloc_churn", 42)
	e, ok := evidenceOf(f, "alloc_space")
	if !ok || math.Abs(e.Threshold-0.10*gib) > 1e-6 {
		t.Fatalf("threshold de alloc_space = %v (presente %v), quer 0,10 de 1 GiB", e.Threshold, ok)
	}
}

// Mutante equivalente de mem/churn.go (ADR-0019 item 7), registrado aqui com o motivo:
//   - 98:14 (s.Value <= 0 vira < 0): com s.Value 0, a parcela é 0, que não passa de mem.churn_share (domínio mínimo 0), então continua.
