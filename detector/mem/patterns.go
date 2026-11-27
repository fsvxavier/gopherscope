// File patterns.go holds the three allocation rules that charge their samples before mem.alloc_churn in the order of RFC-0005 §5 R6:
// mem.string_concat (R5), mem.read_all (R3) and mem.heap_escape (R4), and the chain that runs them over one window. The kind of each
// allocation comes from the CPU profile of the same bundle, because the heap profile of Go 1.26 and 1.27 has no runtime frames
// (RFC-0005 §10.1, 2026-11-26). The thresholds follow ADR-0013 and the confidences PRJ-04 §3.2.

package mem

import (
	"context"
	"errors"
	"math"
	"path"
	"strings"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of the rules of R3, R4 and R5 (RFC-0005 §5, ADR-0013 §2). Their defaults are declared in init, next to the rules.
const (
	thConcatMinObjects = "mem.concat_min_objects"
	thReadAllMinBytes  = "mem.readall_min_bytes"
	thReadAllAvgBytes  = "mem.readall_avg_object_bytes"
	thEscapeMaxBytes   = "mem.escape_max_object_bytes"
	thEscapeMinObjects = "mem.escape_min_objects"
	thKindMinSamples   = "mem.kind_min_cpu_samples"
)

// concatRule, readallRule and escapeRule are the rules of R5, R3 and R4. They are stateless: the thresholds come with each call.
type (
	concatRule  struct{}
	readallRule struct{}
	escapeRule  struct{}
)

// concat, readall and escape are the registered instances of the rules.
var (
	concat  concatRule
	readall readallRule
	escape  escapeRule
)

// init declares the thresholds and the symbol catalogs of the rules, and registers them. It runs before any detector is used, as
// detector.Register and detector.DeclareSymbols require.
func init() {
	detector.DeclareThreshold(thConcatMinObjects, 1e5, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thReadAllMinBytes, 32<<20, "bytes", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thReadAllAvgBytes, 1<<20, "bytes", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thEscapeMaxBytes, 128, "bytes", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thEscapeMinObjects, 1e6, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	// 4 CPU samples at 100 Hz are 40 ms of CPU in the site. Measured in a 1,5 s window under -race, the samples of a growslice site
	// are 5 to 11, and without -race 78 to 90; a site with no allocation gives 0 (RFC-0005 §10.1, 2026-11-26).
	detector.DeclareThreshold(thKindMinSamples, 4, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	// shortcut: the names are exact functions, as in mem.leak (detector.SymbolEntry matches prefixes only by package). A new
	// function of these in a later Go version is added here (PRJ-12 §2 V9).
	// The reading function is the first frame of the stack that is neither runtime nor a bytes internal (readOwner, bufferInternals):
	// os.readFileContents is the loop of os.ReadFile from Go 1.26.0 (BE-F1-017, RFC-0005 §10.1).
	detector.DeclareSymbols("mem.readall",
		detector.SymbolEntry{Exact: "io.ReadAll"},
		detector.SymbolEntry{Exact: "os.ReadFile"},
		detector.SymbolEntry{Exact: "os.readFileContents"},
		detector.SymbolEntry{Exact: "bytes.(*Buffer).ReadFrom"},
	)
	detector.DeclareSymbols("mem.kind_concat",
		detector.SymbolEntry{Exact: "runtime.concatstring2"},
		detector.SymbolEntry{Exact: "runtime.concatstring3"},
		detector.SymbolEntry{Exact: "runtime.concatstring4"},
		detector.SymbolEntry{Exact: "runtime.concatstring5"},
		detector.SymbolEntry{Exact: "runtime.concatstrings"},
		// The []byte concatenation helpers (runtime/string.go, Go 1.27).
		detector.SymbolEntry{Exact: "runtime.concatbyte2"},
		detector.SymbolEntry{Exact: "runtime.concatbyte3"},
		detector.SymbolEntry{Exact: "runtime.concatbyte4"},
		detector.SymbolEntry{Exact: "runtime.concatbyte5"},
		detector.SymbolEntry{Exact: "runtime.concatbytes"},
	)
	detector.DeclareSymbols("mem.kind_object", detector.SymbolEntry{Exact: "runtime.newobject"})
	detector.Register(concat)
	detector.Register(readall)
	detector.Register(escape)
}

// Order returns the codes that charge samples, in the order of RFC-0005 §5 R6: a sample belongs to the first of them that selects it
// and charges its site. mem.leak reads another value and is not in the order.
func Order() []string {
	return []string{"mem.string_concat", "mem.read_all", "mem.heap_escape", "mem.alloc_churn"}
}

// Code returns mem.string_concat, the problem code of PRJ-04 §3 P-MEM-05.
func (concatRule) Code() string { return "mem.string_concat" }

// Needs lists the heap profile, the one that gives the volume and the site. The CPU profile gives the kind of allocation
// (RFC-0005 §10.1, 2026-11-26) but is not listed: without it Detect returns detector.NotEvaluable.
func (concatRule) Needs() []report.Kind { return []report.Kind{report.KindHeap} }

// Detect applies R5 to b: a site whose samples call runtime.concatstrings and allocate more than mem.concat_min_objects objects in the
// window is a finding, when the CPU profile puts at least mem.kind_min_cpu_samples samples of the same site in a concatenation helper.
// Example: 150 000 objects with 90 CPU samples in runtime.concatstring2 fire with the defaults; 99 999 objects do not.
// Without a CPU profile the rule is not evaluable.
func (concatRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	ch, err := runChain(b, t)
	if err != nil || ch == nil {
		return nil, err
	}
	if !ch.cpu {
		return nil, detector.NotEvaluable("cpu profile required to tell allocation kind")
	}
	return ch.concat.findings, nil
}

// Code returns mem.read_all, the problem code of PRJ-04 §3 P-MEM-03.
func (readallRule) Code() string { return "mem.read_all" }

// Needs lists the heap profile.
func (readallRule) Needs() []report.Kind { return []report.Kind{report.KindHeap} }

// Detect applies R3 to b: a site whose samples call io.ReadAll, os.ReadFile or bytes.(*Buffer).ReadFrom is a finding when it allocates
// more than mem.readall_min_bytes in the window and its average object is larger than mem.readall_avg_object_bytes.
// Example: 64 MiB in 16 objects is 4 MiB each, so it fires with the defaults; 64 MiB in 1 000 objects is 64 KiB each, and it does not.
func (readallRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	ch, err := runChain(b, t)
	if err != nil || ch == nil {
		return nil, err
	}
	return ch.readall.findings, nil
}

// Code returns mem.heap_escape, the problem code of PRJ-04 §3 P-MEM-04.
func (escapeRule) Code() string { return "mem.heap_escape" }

// Needs lists the heap profile only; the CPU profile is checked in Detect (see concatRule.Needs).
func (escapeRule) Needs() []report.Kind { return []report.Kind{report.KindHeap} }

// Detect applies R4 to b: a site whose allocations call the object helper directly (runtime.newobject, or a runtime.mallocgc function),
// with more than mem.escape_min_objects objects of fewer than mem.escape_max_object_bytes bytes each, is a finding with confidence low
// (the profile shows that the object went to the heap, not that it had to). The CPU profile must put at least mem.kind_min_cpu_samples
// samples of the site under that helper. Its evidence names the build command that checks the escape analysis of the package of the site.
// Example: 2 000 000 objects of 48 bytes, with 77 CPU samples in runtime.mallocgcSmallNoScanSC2, fire with the defaults; the same
// objects of 512 bytes do not. Without a CPU profile the rule is not evaluable.
func (escapeRule) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	ch, err := runChain(b, t)
	if err != nil || ch == nil {
		return nil, err
	}
	if !ch.cpu {
		return nil, detector.NotEvaluable("cpu profile required to tell allocation kind")
	}
	return ch.escape.findings, nil
}

// claimed reports whether a rule charges a sample. It depends on the sample alone, so every rule computes the same claim on the same
// bundle, and no claim is kept between runs (RFC-0005 §5 R6).
type claimed func(analysis.StackSample) bool

// none charges no sample. It is the claim before the first rule of R6.
func none(analysis.StackSample) bool { return false }

// either charges a sample when a or b charges it.
func either(a, b claimed) claimed {
	return func(s analysis.StackSample) bool { return a(s) || b(s) }
}

// siteOf returns the site key of a sample, and false when the sample has no site (every frame is runtime).
func siteOf(s analysis.StackSample) (siteKey, bool) {
	loc, att, ok := s.Site()
	return siteKey{loc, att}, ok
}

// window returns the view that the allocation rules read, the interval the view covers in nanoseconds and whether it is a pair. With
// two heap portraits the view is their difference, which counts the allocation of the interval (RFC-0005 §5 R2). With one portrait it is
// the newest portrait, which counts from the start of the process, so the interval is 0. A pair taken at the same instant has no rate, so
// it is not evaluable. It returns a nil view when the session has no heap.
func window(b *analysis.Bundle) (*analysis.ProfileView, int64, bool, error) {
	if d, paired := b.Delta(report.KindHeap); paired {
		span, _ := b.DeltaSpan(report.KindHeap)
		if span <= 0 {
			return nil, 0, false, detector.NotEvaluable("zero interval between snapshots")
		}
		return d, int64(span), true, nil
	}
	v, _ := b.View(report.KindHeap)
	return v, 0, false, nil
}

// kinds is the CPU evidence of one site: the CPU samples of the site whose direct callee is an allocation helper of each class.
type kinds struct{ concat, object, grow, conv int64 }

// siteKinds reads the CPU profile of b and charges each sample to the site of its frame above the callee, that is, the frame of the code
// that asked for the allocation (RFC-0005 §10.1, 2026-11-26). The callee is the frame directly below the site, past any race-detector
// helper, so a site with a makeslice between it and the object helper is not an object site. It returns false when the bundle has no CPU profile.
func siteKinds(b *analysis.Bundle, gv string) (map[siteKey]kinds, bool) {
	cpu, ok := b.View(report.KindCPU)
	if !ok {
		return nil, false
	}
	concatM := detector.Symbols("mem.kind_concat").Matcher(gv)
	objectM := detector.Symbols("mem.kind_object").Matcher(gv)
	growM := detector.Symbols("mem.leak_slice").Matcher(gv)
	convM := detector.Symbols("mem.conv").Matcher(gv)
	n := valueIndex(cpu, "samples")
	out := map[siteKey]kinds{}
	for _, s := range cpu.Match(all) {
		k, ok := siteOf(s)
		if !ok {
			continue
		}
		j := siteIndex(s) - 1
		for j >= 0 && isRaceFrame(s.Stack[j].Function) {
			j--
		}
		if j < 0 {
			continue
		}
		callee := s.Stack[j]
		one := analysis.StackSample{Stack: s.Stack[j : j+1]}
		c := out[k]
		switch {
		case concatM(one):
			c.concat += s.Values[n]
		case objectM(one), isMallocgc(callee.Function):
			c.object += s.Values[n]
		case growM(one):
			c.grow += s.Values[n]
		case convM(one):
			c.conv += s.Values[n]
		}
		out[k] = c
	}
	return out, true
}

// isRaceFrame reports whether fn is a runtime helper of the race detector. Under -race it sits between an allocation and its helper, so
// the callee is read past it: it is instrumentation, not the kind of the allocation (RFC-0005 §10.1, 2026-11-26).
func isRaceFrame(fn string) bool {
	return strings.HasPrefix(fn, "runtime.race")
}

// isMallocgc reports whether fn is a runtime.mallocgc function. Go 1.27 names the small-object allocation after its size class
// (runtime.mallocgcSmallNoScanSC2), so the family cannot be listed as exact names (RFC-0005 §10.1, 2026-11-26).
func isMallocgc(fn string) bool {
	return strings.HasPrefix(fn, "runtime.mallocgc")
}

// valueIndex returns the index of the value named name in v, and 0 when v does not have it.
func valueIndex(v *analysis.ProfileView, name string) int {
	for i, vt := range v.Values() {
		if vt.Name == name {
			return i
		}
	}
	return 0
}

// allocSite is one site of the window with the sums of alloc_objects and alloc_space over the samples charged to it.
type allocSite struct {
	loc     report.Location
	att     report.Attribution
	objects int64
	bytes   int64
}

// key returns the site key of s.
func (s allocSite) key() siteKey { return siteKey{s.loc, s.att} }

// allocSites groups by site the samples of v that match sel and that before does not charge, with their alloc_objects and alloc_space.
// The sites come in the order of ByUserFrame, by objects from the highest.
func allocSites(v *analysis.ProfileView, sel analysis.Matcher, before claimed) ([]allocSite, error) {
	open := func(s analysis.StackSample) bool { return sel(s) && !before(s) }
	objs, errObjs := v.ByUserFrame("alloc_objects", v.Match(open))
	spaces, errSpace := v.ByUserFrame("alloc_space", v.Match(open))
	if err := errors.Join(errObjs, errSpace); err != nil {
		return nil, err
	}
	bytesAt := make(map[siteKey]int64, len(spaces))
	for _, s := range spaces {
		bytesAt[siteKey{s.Location, s.Attribution}] = s.Value
	}
	out := make([]allocSite, 0, len(objs))
	for _, s := range objs {
		out = append(out, allocSite{loc: s.Location, att: s.Attribution, objects: s.Value, bytes: bytesAt[siteKey{s.Location, s.Attribution}]})
	}
	return out, nil
}

// chargedBy returns the claim of a rule: the samples that sel selects, that before does not charge, and whose site the rule emitted.
func chargedBy(sel analysis.Matcher, before claimed, emitted map[siteKey]bool) claimed {
	return func(s analysis.StackSample) bool {
		if !sel(s) || before(s) {
			return false
		}
		k, ok := siteOf(s)
		return ok && emitted[k]
	}
}

// pass is the outcome of one rule over the window: its findings, and the claim of the samples it charged, which the rules after it in
// R6 do not count.
type pass struct {
	findings []report.Finding
	charged  claimed
}

// enough reports whether a site has at least min CPU samples of its kind. A site with no sample of the kind never has enough, whatever
// min is.
func enough(n int64, min float64) bool {
	return n > 0 && float64(n) >= min
}

// concatPass applies R5 to v. The site must allocate more than mem.concat_min_objects objects (strict, as the limit of RFC-0005 §5 R5),
// and the CPU profile must put enough samples of it in a concatenation helper. The selection is every sample: the heap profile has no
// runtime frame to select by, so the CPU kind of the site does that work.
func concatPass(v *analysis.ProfileView, t detector.Thresholds, span int64, before claimed, ks map[siteKey]kinds) (pass, error) {
	sites, err := allocSites(v, all, before)
	if err != nil {
		return pass{}, err
	}
	limit := t.Get(thConcatMinObjects)
	minCPU := t.Get(thKindMinSamples)
	emitted := map[siteKey]bool{}
	var out []report.Finding
	for _, s := range sites {
		if float64(s.objects) <= limit || !enough(ks[s.key()].concat, minCPU) {
			continue
		}
		emitted[s.key()] = true
		ev := []report.Evidence{{Metric: "alloc_objects", Value: float64(s.objects), Unit: "count", Threshold: limit, WindowNS: span}}
		out = append(out, heapFinding("mem.string_concat", report.SeverityMedium, report.ConfidenceHigh, s, ev))
	}
	return pass{findings: out, charged: chargedBy(all, before, emitted)}, nil
}

// readallPass applies R3 to v. A site fires when it allocates more than mem.readall_min_bytes (strict) and its average object is larger
// than mem.readall_avg_object_bytes (strict). A site without objects has no average and is skipped. It does not read the CPU profile.
func readallPass(v *analysis.ProfileView, gv string, t detector.Thresholds, span int64, before claimed) (pass, error) {
	match := readOwner(detector.Symbols("mem.readall").Matcher(gv))
	sites, err := allocSites(v, match, before)
	if err != nil {
		return pass{}, err
	}
	minBytes := t.Get(thReadAllMinBytes)
	avgLimit := t.Get(thReadAllAvgBytes)
	emitted := map[siteKey]bool{}
	var out []report.Finding
	for _, s := range sites {
		if float64(s.bytes) <= minBytes || s.objects <= 0 {
			continue
		}
		avg := float64(s.bytes) / float64(s.objects)
		if avg <= avgLimit {
			continue
		}
		emitted[s.key()] = true
		ev := []report.Evidence{
			{Metric: "alloc_space", Value: float64(s.bytes), Unit: "bytes", Threshold: minBytes, WindowNS: span},
			{Metric: "avg_object_bytes", Value: avg, Unit: "bytes", Threshold: avgLimit},
			{Metric: "alloc_objects", Value: float64(s.objects), Unit: "count"},
		}
		out = append(out, heapFinding("mem.read_all", report.SeverityMedium, report.ConfidenceMedium, s, ev))
	}
	return pass{findings: out, charged: chargedBy(match, before, emitted)}, nil
}

// readOwner returns the matcher of the samples that count for mem.read_all: the first frame of the stack, read from the leaf, that is
// neither a runtime frame nor a bytes internal frame must be a function of the catalog m. A catalog name lower in the stack, such as
// os.ReadFile above syscall.ByteSliceFromString, does not make the sample a read, so a small allocation below the call does not lower
// the average object size of the site (RFC-0005 §10.1, BE-F1-017, PR #37).
func readOwner(m analysis.Matcher) analysis.Matcher {
	return func(s analysis.StackSample) bool {
		for _, f := range s.Stack {
			if isRuntimeFrame(f.Function) || bufferInternals[f.Function] {
				continue
			}
			return m(analysis.StackSample{Stack: []analysis.Frame{f}})
		}
		return false
	}
}

// isRuntimeFrame reports whether fn is a function of the runtime: the packages runtime, runtime/..., and internal/runtime/... (the origin
// rule of RFC-0003 §5 R2).
func isRuntimeFrame(fn string) bool {
	return strings.HasPrefix(fn, "runtime.") || strings.HasPrefix(fn, "runtime/") || strings.HasPrefix(fn, "internal/runtime/")
}

// bufferInternals are the functions of package bytes that allocate the growth of a bytes.Buffer on behalf of the method that asked for
// it (Write, WriteString, Grow, ReadFrom, and others). readOwner skips them, so the method that asked for the growth is the frame that
// counts. This list is the only place that names them; bytes.(*Buffer).ReadFrom is not here, because it is the reading call itself.
var bufferInternals = map[string]bool{
	"bytes.growSlice":      true,
	"bytes.(*Buffer).grow": true,
}

// escapePass applies R4 to v, over every sample as concatPass does. The site must have more than mem.escape_min_objects objects (strict) with an average below
// mem.escape_max_object_bytes (strict), and the CPU profile must put enough of its samples under an object helper, called directly.
// A site without objects is skipped. Its note names the build command of its package: go build -gcflags='-m' ./<dir of the file>.
func escapePass(v *analysis.ProfileView, t detector.Thresholds, span int64, before claimed, ks map[siteKey]kinds) (pass, error) {
	sites, err := allocSites(v, all, before)
	if err != nil {
		return pass{}, err
	}
	minObjects := t.Get(thEscapeMinObjects)
	maxBytes := t.Get(thEscapeMaxBytes)
	minCPU := t.Get(thKindMinSamples)
	emitted := map[siteKey]bool{}
	var out []report.Finding
	for _, s := range sites {
		if float64(s.objects) <= minObjects || s.objects <= 0 || !enough(ks[s.key()].object, minCPU) {
			continue
		}
		avg := float64(s.bytes) / float64(s.objects)
		if avg >= maxBytes {
			continue
		}
		emitted[s.key()] = true
		dir := strings.TrimPrefix(path.Dir(s.loc.File), ".")
		ev := []report.Evidence{
			{Metric: "alloc_objects", Value: float64(s.objects), Unit: "count", Threshold: minObjects, WindowNS: span, Note: "go build -gcflags='-m' ./" + dir},
			{Metric: "avg_object_bytes", Value: avg, Unit: "bytes", Threshold: maxBytes},
		}
		out = append(out, heapFinding("mem.heap_escape", report.SeverityLow, report.ConfidenceLow, s, ev))
	}
	return pass{findings: out, charged: chargedBy(all, before, emitted)}, nil
}

// heapFinding builds the finding of code for site s with the evidence ev. The evidence carries the profile of the rule, heap.
func heapFinding(code string, sev report.Severity, conf report.Confidence, s allocSite, ev []report.Evidence) report.Finding {
	return report.Finding{
		Code:        code,
		Severity:    sev,
		Confidence:  conf,
		Location:    s.loc,
		Attribution: s.att,
		Profile:     string(report.KindHeap),
		Evidence:    ev,
	}
}

// chain is the outcome of R5, R3 and R4 run in the order of R6 over one window. Its charged claim is the samples the three charged, which
// mem.alloc_churn leaves out. cpu tells whether the bundle has a CPU profile, and kinds holds its evidence by site.
type chain struct {
	concat, readall, escape pass
	charged                 claimed
	cpu                     bool
	kinds                   map[siteKey]kinds
}

// runChain runs R5, R3 and R4 over the window of b, each one after the claims of the ones before it. It returns nil, with no error, when
// the session has no heap, and the error of window otherwise. Every rule calls it, so a rule gives the same findings whichever rules run
// with it, and running a bundle twice gives the same result. Without a CPU profile R5 and R4 charge nothing: they are not evaluable, and
// their Detect says so.
func runChain(b *analysis.Bundle, t detector.Thresholds) (*chain, error) {
	v, span, _, err := window(b)
	if err != nil || v == nil {
		return nil, err
	}
	gv := b.Meta().GoVersion
	ks, hasCPU := siteKinds(b, gv)
	ch := chain{cpu: hasCPU, kinds: ks}
	ch.concat, err = concatPass(v, t, span, none, ks)
	if err == nil {
		ch.readall, err = readallPass(v, gv, t, span, ch.concat.charged)
	}
	before := either(ch.concat.charged, ch.readall.charged)
	if err == nil {
		ch.escape, err = escapePass(v, t, span, before, ks)
	}
	if err != nil {
		return nil, err
	}
	ch.charged = either(before, ch.escape.charged)
	return &ch, nil
}

// Compile-time checks that the rules implement the Detector contract (RFC-0003 §4.1).
var (
	_ detector.Detector = concat
	_ detector.Detector = readall
	_ detector.Detector = escape
)
