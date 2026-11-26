// File churn_test.go holds the synthetic cases of mem.alloc_churn (RFC-0005 §5 R2, §9 T3, T4; PRJ-08 §3 first layer): the share and the
// retained ratio with their exact limits, the subtypes read from the runtime frames, the delta of a pair, and the cases that are not
// evaluable.

package mem

import (
	"context"
	"errors"
	"testing"
	"time"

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

// TestChurnFires is R2 with the numbers of the rule: 150 MiB allocated of 1 GiB, of which 3 MiB are kept. Its evidence gives the
// share, the retained ratio and the total, and a single portrait says so in its note, because it counts from the start of the process.
func TestChurnFires(t *testing.T) {
	b := bundleOf(t, nil, churnCase([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, 150*mib, 3*mib), 0)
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
			b := bundleOf(t, nil, churnCase([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, c.alloc, c.inuse), 0)
			if fs := runOne(t, churn, b); len(fs) != 0 {
				t.Fatalf("achados %+v, quer nenhum", fs)
			}
		})
	}
}

// TestChurnExact: the limits are strict. A site at exactly 10% of the allocation, or at exactly 5% retained, is not a churn.
// The total is 1 000 bytes, so both ratios are exact in binary.
func TestChurnExact(t *testing.T) {
	samples := []sample{
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(42)}, 1, 100, 0),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(43)}, 1, 200, 10),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(77)}, 1, 700, 700),
	}
	if fs := runOne(t, churn, bundleOf(t, nil, samples, 0)); len(fs) != 0 {
		t.Fatalf("achados %+v, quer nenhum no limite exato", fs)
	}
}

// TestChurnSubtype is the subtype of R2, read from the runtime frame in the stack of the site: growslice, a conversion between string
// and []byte, or the generic pool.
func TestChurnSubtype(t *testing.T) {
	cases := []struct {
		name  string
		stack []frame
		want  string
	}{
		{"growslice", []frame{rtFrame("runtime.growslice"), rtFrame("runtime.mallocgc"), xFrame(42)}, "growslice"},
		{"slicebytetostring", []frame{rtFrame("runtime.mallocgc"), rtFrame("runtime.slicebytetostring"), xFrame(42)}, "bytes_string_conv"},
		{"stringtoslicebyte", []frame{rtFrame("runtime.stringtoslicebyte"), xFrame(42)}, "bytes_string_conv"},
		{"sem função conhecida", []frame{rtFrame("runtime.mallocgc"), rtFrame("runtime.makeslice"), xFrame(42)}, "pool"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bundleOf(t, nil, churnCase(c.stack, 150*mib, 3*mib), 0)
			f := wantOneAt(t, runOne(t, churn, b), "mem.alloc_churn", 42)
			if f.Subtype != c.want {
				t.Fatalf("subtipo = %q, quer %q", f.Subtype, c.want)
			}
		})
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
