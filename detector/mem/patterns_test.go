// File patterns_test.go holds the synthetic cases of the three allocation rules that claim samples first (RFC-0005 §5 R3, R4, R5,
// §9 T5, T6, T7; PRJ-08 §3 first layer), and of the order of R6 that keeps a sample from counting twice.

package mem

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// rtFrame returns a runtime frame of the synthetic program named fn.
func rtFrame(fn string) frame {
	return frame{fn: fn, file: "/usr/local/go/src/runtime/alloc.go", line: 1}
}

// xFrame returns the user frame Build of the package x of the synthetic program, at line.
func xFrame(line int64) frame {
	return frame{fn: testMainModule + "/x.Build", file: "/src/" + testMainModule + "/x/build.go", line: line}
}

// hFrame returns the user frame Upload of the package h of the synthetic program, at line.
func hFrame(line int64) frame {
	return frame{fn: testMainModule + "/h.Upload", file: "/src/" + testMainModule + "/h/upload.go", line: line}
}

// allocSample returns a sample of one site: its stack, leaf first, with alloc_objects, alloc_space and inuse_space.
func allocSample(stack []frame, objects, space, inuse int64) sample {
	return sample{stack: stack, values: []int64{objects, space, 0, inuse}}
}

// runOne runs one rule on b with the default thresholds and fails the test on an error.
func runOne(t *testing.T, d detector.Detector, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, err := d.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("%s Detect: %v", d.Code(), err)
	}
	return fs
}

// wantOneAt fails the test unless fs holds exactly one finding of code on line.
func wantOneAt(t *testing.T, fs []report.Finding, code string, line int) report.Finding {
	t.Helper()
	if len(fs) != 1 {
		t.Fatalf("%d achados, quer 1 de %s: %+v", len(fs), code, fs)
	}
	if fs[0].Code != code || fs[0].Location.Line != line {
		t.Fatalf("achado %s na linha %d, quer %s na linha %d", fs[0].Code, fs[0].Location.Line, code, line)
	}
	return fs[0]
}

// concatCPU is the CPU evidence of a concatenation at line 7 of Build: n samples in runtime.concatstring2.
func concatCPU(n int64) []sample {
	return []sample{cpuAt(rtFrame("runtime.concatstring2"), xFrame(7), n)}
}

// TestConcatFires is R5 (T6): alloc_objects of a site must pass 100 000 (strict), and the CPU profile must put at least
// mem.kind_min_cpu_samples samples of the site in a concatenation helper.
func TestConcatFires(t *testing.T) {
	cases := []struct {
		name    string
		objects int64
		cpu     int64
		fires   bool
	}{
		{"acima do limite", 150000, 20, true},
		{"um acima", 100001, 20, true},
		{"no limite", 100000, 20, false},
		{"abaixo do limite", 99999, 20, false},
		{"amostras de CPU abaixo do limite", 150000, 3, false},
		{"amostras de CPU no limite", 150000, 4, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			heap := []sample{allocSample([]frame{xFrame(7)}, c.objects, 4*mib, 0)}
			fs := runOne(t, concat, bundleKinds(t, heap, concatCPU(c.cpu)))
			if !c.fires {
				if len(fs) != 0 {
					t.Fatalf("achados %+v, quer nenhum", fs)
				}
				return
			}
			f := wantOneAt(t, fs, "mem.string_concat", 7)
			if f.Confidence != report.ConfidenceHigh {
				t.Errorf("confiança %s, quer high (PRJ-04 §3.2)", f.Confidence)
			}
			wantEvidence(t, f, "alloc_objects", float64(c.objects))
		})
	}
}

// TestConcatNotEvaluable: without the CPU profile the kind of allocation is unknown, so R5 is not evaluable and gives no finding
// (RFC-0005 §10.1, 2026-11-26).
func TestConcatNotEvaluable(t *testing.T) {
	heap := []sample{allocSample([]frame{xFrame(7)}, 150000, 4*mib, 0)}
	_, err := concat.Detect(context.Background(), bundleKinds(t, heap, nil), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Fatalf("erro %v, quer ErrNotEvaluable sem perfil de CPU", err)
	}
}

// TestReadAllFires is R3 (T5): the site must allocate more than 32 MiB in all and more than 1 MiB per object. Both limits are strict.
func TestReadAllFires(t *testing.T) {
	cases := []struct {
		name    string
		fn      string
		space   int64
		objects int64
		fires   bool
	}{
		{"io.ReadAll grande", "io.ReadAll", 64 * mib, 16, true},
		{"os.ReadFile grande", "os.ReadFile", 64 * mib, 16, true},
		{"bytes.Buffer.ReadFrom grande", "bytes.(*Buffer).ReadFrom", 64 * mib, 16, true},
		{"objetos pequenos", "io.ReadAll", 64 * mib, 1000, false},
		{"volume abaixo do mínimo", "io.ReadAll", 16 * mib, 4, false},
		{"volume exato no mínimo", "io.ReadAll", 32 * mib, 16, false},
		{"média exata no limite", "io.ReadAll", 33 * mib, 33, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := allocSample([]frame{rtFrame(c.fn), hFrame(12)}, c.objects, c.space, 0)
			fs := runOne(t, readall, bundleOf(t, nil, []sample{s}, 0))
			if !c.fires {
				if len(fs) != 0 {
					t.Fatalf("achados %+v, quer nenhum", fs)
				}
				return
			}
			f := wantOneAt(t, fs, "mem.read_all", 12)
			if f.Confidence != report.ConfidenceMedium {
				t.Errorf("confiança %s, quer medium (PRJ-04 §3.2)", f.Confidence)
			}
		})
	}
}

// TestEscapeFires is R4 (T7): the leaf must be runtime.newobject, with more than 1 000 000 objects and fewer than 128 bytes each.
func TestEscapeFires(t *testing.T) {
	cases := []struct {
		name    string
		objects int64
		avg     int64
		fires   bool
	}{
		{"pequeno e muitos", 2e6, 48, true},
		{"objeto grande", 2e6, 512, false},
		{"poucos objetos", 5e5, 48, false},
		{"objetos exatos no limite", 1e6, 48, false},
		{"média exata no limite", 2e6, 128, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := allocSample([]frame{xFrame(12)}, c.objects, c.objects*c.avg, 0)
			fs := runOne(t, escape, bundleKinds(t, []sample{s}, objectCPU(20)))
			if !c.fires {
				if len(fs) != 0 {
					t.Fatalf("achados %+v, quer nenhum", fs)
				}
				return
			}
			f := wantOneAt(t, fs, "mem.heap_escape", 12)
			if f.Confidence != report.ConfidenceLow {
				t.Errorf("confiança %s, quer low: o perfil não prova que o escape era evitável", f.Confidence)
			}
		})
	}
}

// objectCPU is the CPU evidence of an object allocation at line 12 of Build: n samples in runtime.newobject, the helper of Go 1.26
// (Go 1.27 names mallocgcSmallNoScanSC2 for the same call, which isMallocgc also reads).
func objectCPU(n int64) []sample {
	return []sample{cpuAt(rtFrame("runtime.newobject"), xFrame(12), n)}
}

// TestEscapeNoSubtype: a site whose CPU samples go through a slice growth or a conversion, not directly to the object helper, is not an
// object site (R4 reads the direct callee).
func TestEscapeNoSubtype(t *testing.T) {
	s := allocSample([]frame{xFrame(12)}, 2e6, 2e6*48, 0)
	cpu := []sample{cpuAt(rtFrame("runtime.makeslice"), xFrame(12), 20)}
	if fs := runOne(t, escape, bundleKinds(t, []sample{s}, cpu)); len(fs) != 0 {
		t.Fatalf("achados %+v com makeslice como quadro filho, quer nenhum", fs)
	}
}

// TestEscapeLowAndCommand is the second half of T7: the finding is low, and its evidence names the build command of the package
// of the site, which the person runs to check the escape analysis.
func TestEscapeLowAndCommand(t *testing.T) {
	s := allocSample([]frame{xFrame(12)}, 2e6, 2e6*48, 0)
	f := wantOneAt(t, runOne(t, escape, bundleKinds(t, []sample{s}, objectCPU(20))), "mem.heap_escape", 12)
	if f.Confidence != report.ConfidenceLow {
		t.Fatalf("confiança %s, quer low", f.Confidence)
	}
	const want = "go build -gcflags='-m' ./x"
	var note string
	for _, e := range f.Evidence {
		if strings.HasPrefix(e.Note, "go build -gcflags='-m' ./") {
			note = e.Note
		}
	}
	if note != want {
		t.Fatalf("comando da evidência = %q, quer %q", note, want)
	}
}

// TestNoDoubleCount is R6: a sample that mem.string_concat charges is not charged again by mem.alloc_churn, even when it is also
// a churn of its own (2 GiB, nothing retained). Running all four rules gives only the concat finding, and running them twice
// over one bundle gives the same result, because the claims are not kept between runs.
func TestNoDoubleCount(t *testing.T) {
	samples := []sample{
		allocSample([]frame{xFrame(7)}, 150000, 2<<30, 0),
		allocSample([]frame{rtFrame("runtime.mallocgc"), hFrame(30)}, 10, 1*mib, 1*mib),
	}
	b := bundleKinds(t, samples, concatCPU(20))
	rules := []detector.Detector{concat, readall, escape, churn}
	for range 2 {
		fs, _, err := detector.Run(context.Background(), rules, b, detector.DefaultThresholds())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(fs) != 1 || fs[0].Code != "mem.string_concat" || fs[0].Location.Line != 7 {
			t.Fatalf("achados %+v, quer só mem.string_concat na linha 7", fs)
		}
	}
}

// TestRulesRepeatable checks the same bundle with the same rules twice: the findings are equal, as R6 needs no state between runs.
func TestRulesRepeatable(t *testing.T) {
	samples := []sample{
		allocSample([]frame{rtFrame("runtime.growslice"), rtFrame("runtime.mallocgc"), xFrame(42)}, 100, 150*mib, 3*mib),
		allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(77)}, 1000, 874*mib, 874*mib),
	}
	b := bundleOf(t, nil, samples, 0)
	rules := []detector.Detector{concat, readall, escape, churn}
	first, _, err := detector.Run(context.Background(), rules, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	second, _, err := detector.Run(context.Background(), rules, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(first) != 1 || len(second) != len(first) || first[0].Code != second[0].Code || first[0].Location != second[0].Location {
		t.Fatalf("segunda rodada %+v difere da primeira %+v", second, first)
	}
}

// TestOrder is the order of R6: string_concat, read_all, heap_escape, alloc_churn. mem.leak is not in it, because it reads another value.
func TestOrder(t *testing.T) {
	want := []string{"mem.string_concat", "mem.read_all", "mem.heap_escape", "mem.alloc_churn"}
	got := Order()
	if len(got) != len(want) {
		t.Fatalf("Order() = %v, quer %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Order() = %v, quer %v", got, want)
		}
	}
}

// TestZeroDivisors: a site without objects has no average for R3 and R4, and a site without bytes has no ratio for R2. None of them
// panics or gives a finding.
func TestZeroDivisors(t *testing.T) {
	noObjects := allocSample([]frame{xFrame(5)}, 0, 900*mib, 0)
	readNoObjects := allocSample([]frame{rtFrame("io.ReadAll"), hFrame(6)}, 0, 64*mib, 0)
	noBytes := allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(9)}, 5, 0, 0)
	cpu := append(objectCPU(20), cpuAt(rtFrame("runtime.mallocgc"), xFrame(9), 20))
	b := bundleKinds(t, []sample{noObjects, readNoObjects, noBytes}, cpu)
	if fs := runOne(t, readall, b); len(fs) != 0 {
		t.Errorf("read_all com objetos zero: %+v", fs)
	}
	if fs := runOne(t, escape, b); len(fs) != 0 {
		t.Errorf("heap_escape com objetos zero: %+v", fs)
	}
	// R2 divides by alloc_space only: the site with zero bytes gives no ratio, while the site that keeps everything is not a churn.
	withTotal := bundleKinds(t, []sample{noBytes, allocSample([]frame{rtFrame("runtime.mallocgc"), xFrame(77)}, 1000, gib, gib)}, nil)
	if fs := runOne(t, churn, withTotal); len(fs) != 0 {
		t.Errorf("alloc_churn com bytes zero: %+v", fs)
	}
}

// TestEscapeFindingLocation is a small sanity check on the site of a finding: the line of the user frame, not the runtime leaf.
func TestEscapeFindingLocation(t *testing.T) {
	s := allocSample([]frame{xFrame(12)}, 2e6, 2e6*48, 0)
	f := wantOneAt(t, runOne(t, escape, bundleKinds(t, []sample{s}, objectCPU(20))), "mem.heap_escape", 12)
	if !strings.HasSuffix(f.Location.Function, ".Build") || f.Attribution != report.AttributionUser {
		t.Fatalf("local %+v, atribuição %s: quer x.Build com atribuição user", f.Location, f.Attribution)
	}
}

// TestPatternsNotEvaluable: a pair taken at the same instant has no window, so the three rules of R3 to R5 are not evaluable, as
// mem.alloc_churn is (detector.NotEvaluable), and none of them gives a finding.
func TestPatternsNotEvaluable(t *testing.T) {
	s := allocSample([]frame{rtFrame("io.ReadAll"), hFrame(12)}, 16, 64*mib, 0)
	pair := bundleOf(t, []sample{s}, []sample{s}, 0)
	for _, d := range []detector.Detector{concat, readall, escape} {
		if _, err := d.Detect(context.Background(), pair, detector.DefaultThresholds()); !errors.Is(err, detector.ErrNotEvaluable) {
			t.Errorf("%s: erro %v, quer ErrNotEvaluable", d.Code(), err)
		}
	}
}

// TestEscapeObjectHelpers is the kind of R4 from the CPU profile: runtime.newobject (Go 1.26) and the runtime.mallocgc family (Go 1.27)
// are the object helpers, a race helper between the site and the helper is skipped, and mem.kind_min_cpu_samples is inclusive.
func TestEscapeObjectHelpers(t *testing.T) {
	cases := []struct {
		name  string
		cpu   []sample
		fires bool
	}{
		{"newobject", []sample{cpuAt(rtFrame("runtime.newobject"), xFrame(12), 4)}, true},
		{"mallocgc de classe de tamanho", []sample{cpuAt(rtFrame("runtime.mallocgcSmallNoScanSC2"), xFrame(12), 4)}, true},
		{"abaixo do limite de amostras", []sample{cpuAt(rtFrame("runtime.newobject"), xFrame(12), 3)}, false},
		{"helper de race no meio", []sample{{stack: []frame{rtFrame("runtime.newobject"), rtFrame("runtime.racefuncenter"), xFrame(12)}, values: []int64{4, 0}}}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := allocSample([]frame{xFrame(12)}, 2e6, 2e6*48, 0)
			fs := runOne(t, escape, bundleKinds(t, []sample{s}, c.cpu))
			if c.fires {
				wantOneAt(t, fs, "mem.heap_escape", 12)
			} else if len(fs) != 0 {
				t.Fatalf("achados %+v, quer nenhum", fs)
			}
		})
	}
}

// TestEnoughBoundaries: a site with no sample of the kind never has enough, even when the minimum is 0, and the minimum itself is enough.
func TestEnoughBoundaries(t *testing.T) {
	if enough(0, 0) {
		t.Errorf("enough(0, 0) = true, quer false: zero amostras nunca bastam")
	}
	if !enough(4, 4) || enough(3, 4) {
		t.Errorf("enough: 4 de 4 deve bastar e 3 de 4 não")
	}
}

// Mutantes equivalentes de mem/patterns.go (ADR-0019 item 7), registrados aqui com o motivo:
//   - 206:9 (j >= 0 vira j > 0): com j 0, o frame 0 é de runtime race; o laço para nele, mas callee não casa com nenhum catálogo
//     (race não é growslice, convT, concat, object nem mallocgc), então nenhum tipo é contado; o resultado é o mesmo.
//   - 375:52 (s.objects <= 0 vira < 0): com objects 0, a cláusula float64(s.objects) <= minObjects já manda continuar, porque
//     mem.escape_min_objects tem domínio mínimo 0.

// TestReadAllCountsOnlyTheReadingCall proves the rule of RFC-0005 §10.1 (BE-F1-017, PR #37): a sample counts for mem.read_all only when
// the first frame of its stack that is not runtime is a function of the mem.readall catalog. A small allocation made further down, such as
// syscall.ByteSliceFromString under os.ReadFile, is not the read and must not lower the average object size of the site.
func TestReadAllCountsOnlyTheReadingCall(t *testing.T) {
	big := allocSample([]frame{rtFrame("runtime.mallocgc"), rtFrame("os.readFileContents"), rtFrame("os.ReadFile"), hFrame(12)}, 33, 528*mib, 0)
	small := allocSample([]frame{rtFrame("runtime.mallocgc"), rtFrame("syscall.ByteSliceFromString"), rtFrame("os.ReadFile"), hFrame(12)}, 10000, 480<<10, 0)
	f := wantOneAt(t, runOne(t, readall, bundleOf(t, nil, []sample{big, small}, 0)), "mem.read_all", 12)
	if f.Subtype != "" {
		t.Errorf("subtipo %q, quer vazio", f.Subtype)
	}
}

// TestReadAllNotFromSmallAllocationAlone proves the other side of the rule: a site whose only samples are small allocations below
// os.ReadFile is not a read, so it gives no finding.
func TestReadAllNotFromSmallAllocationAlone(t *testing.T) {
	small := allocSample([]frame{rtFrame("runtime.mallocgc"), rtFrame("syscall.ByteSliceFromString"), rtFrame("os.ReadFile"), hFrame(12)}, 10000, 480<<10, 0)
	if fs := runOne(t, readall, bundleOf(t, nil, []sample{small}, 0)); len(fs) != 0 {
		t.Fatalf("achados %+v, quer nenhum", fs)
	}
}

// TestBufferWriteIsNotAReadAll proves the rule of RFC-0005 §10.1 (BE-F1-017, review of PR #37, round 3): the growth of a bytes.Buffer
// under Write is not a read. The internal frames of bytes (bytes.growSlice and bytes.(*Buffer).grow) are skipped, and the first frame
// after them is bytes.(*Buffer).Write, which is not in the catalog.
func TestBufferWriteIsNotAReadAll(t *testing.T) {
	s := allocSample([]frame{rtFrame("runtime.mallocgc"), rtFrame("runtime.growslice"), rtFrame("bytes.growSlice"),
		rtFrame("bytes.(*Buffer).grow"), rtFrame("bytes.(*Buffer).Write"), hFrame(12)}, 33, 528*mib, 0)
	if fs := runOne(t, readall, bundleOf(t, nil, []sample{s}, 0)); len(fs) != 0 {
		t.Fatalf("achados %+v, quer nenhum: Write de bytes.Buffer não é leitura", fs)
	}
}

// TestBufferReadFromIsAReadAll proves the other side: the same growth reached through bytes.(*Buffer).ReadFrom is a read and counts.
func TestBufferReadFromIsAReadAll(t *testing.T) {
	s := allocSample([]frame{rtFrame("runtime.mallocgc"), rtFrame("runtime.growslice"), rtFrame("bytes.growSlice"),
		rtFrame("bytes.(*Buffer).grow"), rtFrame("bytes.(*Buffer).ReadFrom"), hFrame(12)}, 33, 528*mib, 0)
	wantOneAt(t, runOne(t, readall, bundleOf(t, nil, []sample{s}, 0)), "mem.read_all", 12)
}
