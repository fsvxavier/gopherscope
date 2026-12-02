// File evidence_list_test.go checks the hand-written closed list of the evidence gauges (RFC-0014 §5 R14 regra 1,
// integrations/otel/evidence_names.go) against the detectors: every pair the detectors emit on the recorded profiles, dumps and traces of
// make record, and on one synthetic threadcreate profile, is in the list; every entry is emitted or carries an "unverified" reason; and
// every metric literal of detector/** is in the list for some code. The list is read with go/parser only, because the root module cannot
// import the integrations/otel module.

package archtest

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	_ "github.com/fsvxavier/gopherscope/detector/conc"
	_ "github.com/fsvxavier/gopherscope/detector/cpu"
	_ "github.com/fsvxavier/gopherscope/detector/ioint"
	_ "github.com/fsvxavier/gopherscope/detector/mem"
	_ "github.com/fsvxavier/gopherscope/detector/rt"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// evidenceListEntry is one entry of evidenceNames read from the source.
type evidenceListEntry struct {
	code, metric, unit string
	threshold          bool
	line               int
	unverified         bool
}

// readEvidenceList parses integrations/otel/evidence_names.go and returns its entries in order. An entry is unverified when a comment that
// contains "unverified:" ends on the line above it.
func readEvidenceList(t *testing.T) []evidenceListEntry {
	t.Helper()
	path := filepath.Join("..", "..", "integrations", "otel", "evidence_names.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	marked := map[int]bool{}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if strings.Contains(c.Text, "unverified:") {
				marked[fset.Position(c.End()).Line] = true
			}
		}
	}
	var out []evidenceListEntry
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "evidenceNames" {
			return true
		}
		cl := vs.Values[0].(*ast.CompositeLit)
		for _, el := range cl.Elts {
			e := el.(*ast.CompositeLit)
			s := func(i int) string {
				v, err := strconv.Unquote(e.Elts[i].(*ast.BasicLit).Value)
				if err != nil {
					t.Fatalf("%s: %v", path, err)
				}
				return v
			}
			line := fset.Position(e.Pos()).Line
			out = append(out, evidenceListEntry{
				code: s(0), metric: s(1), unit: s(2),
				threshold:  e.Elts[3].(*ast.Ident).Name == "true",
				line:       line,
				unverified: marked[line-1],
			})
		}
		return false
	})
	if len(out) == 0 {
		t.Fatalf("%s: evidenceNames not found", path)
	}
	return out
}

// evidenceDirs are the testdata directories of the detectors whose recorded dumps the list test reads (make record writes them there).
var evidenceDirs = []string{
	filepath.Join("..", "..", "detector", "conc", "testdata"),
	filepath.Join("..", "..", "detector", "ioint", "testdata"),
}

// dumpText returns the recorded goroutine dump <prog>.<kind>.<gv>.dump.txt, or nil when make record did not write it.
func dumpText(prog, kind, gv string) []byte {
	for _, dir := range evidenceDirs {
		if data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("%s.%s.%s.dump.txt", prog, kind, gv))); err == nil {
			return data
		}
	}
	return nil
}

// recordedInputs loads the recorded profiles of prog for gv, with the instants of the calibration (detector/calibration_integration_test.go)
// and of the goroutine pair (detector/conc/recorded_test.go): the first of a pair is the earlier portrait, and the goroutine dumps are
// the text of their profile (detector/ioint/recorded_test.go). have holds the recorded file names of gv.
func recordedInputs(t *testing.T, prog, gv string, have map[string]bool) []analysis.Input {
	t.Helper()
	t0 := time.Date(2026, time.November, 29, 10, 0, 0, 0, time.UTC)
	var in []analysis.Input
	for _, k := range []report.Kind{report.KindCPU, report.KindAllocs, report.KindBlock, report.KindMutex} {
		if !have[recordedName(prog, k, gv)] {
			continue
		}
		x := testprog.LoadRecorded(t, prog, k, gv)
		x.TakenAt, x.Duration = t0, 2*time.Second
		in = append(in, x)
	}
	if have[recordedName(prog, "heap.first", gv)] && have[recordedName(prog, report.KindHeap, gv)] {
		first := testprog.LoadRecorded(t, prog, report.Kind("heap.first"), gv)
		second := testprog.LoadRecorded(t, prog, report.KindHeap, gv)
		first.Kind, first.TakenAt = report.KindHeap, t0
		second.Kind, second.TakenAt = report.KindHeap, t0.Add(time.Second)
		in = append(in, first, second)
	}
	at := t0.Add(1500 * time.Millisecond)
	if have[recordedName(prog, report.KindGoroutine, gv)] {
		second := testprog.LoadRecorded(t, prog, report.KindGoroutine, gv)
		second.Kind, second.TakenAt, second.Text = report.KindGoroutine, at, dumpText(prog, "goroutine", gv)
		if have[recordedName(prog, "goroutine.first", gv)] {
			first := testprog.LoadRecorded(t, prog, report.Kind("goroutine.first"), gv)
			first.Kind, first.TakenAt, first.Text = report.KindGoroutine, t0, dumpText(prog, "goroutine.first", gv)
			in = append(in, first)
		}
		in = append(in, second)
		if have[recordedName(prog, report.KindGoroutineLeak, gv)] {
			leak := testprog.LoadRecorded(t, prog, report.KindGoroutineLeak, gv)
			leak.Kind, leak.TakenAt = report.KindGoroutineLeak, at
			in = append(in, leak)
		}
	}
	return in
}

// recordedName is the file name make record gives <prog>.<kind>.<gv>.pprof.
func recordedName(prog string, kind any, gv string) string {
	return prog + "." + fmt.Sprint(kind) + "." + gv + ".pprof"
}

// threadcreateSynthetic is a threadcreate profile of 120 threads under runtime.newm, the case of detector/conc/threads_test.go (R6), which
// no recording covers: make record writes no threadcreate profile.
func threadcreateSynthetic() analysis.Input {
	return analysistest.Profile("threadcreate", report.KindThreadCreate, "threadcreate", "count",
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "runtime.newm", File: "/usr/local/go/src/runtime/proc.go", Line: 2000}}, Value: 120})
}

// emission is one pair the detectors emitted, with whether any of its evidence carried a non-zero Threshold.
type emission struct{ threshold bool }

// evidenceFile is one entry of MANIFEST.json as the list test reads it.
type evidenceFile struct{ File, Prog, Kind, Go, Unavailable string }

// manifestMinors returns the go1.X forms of the available entries of the manifest, sorted: the minors the list is checked against.
func manifestMinors(files []evidenceFile) []string {
	set := map[string]bool{}
	for _, f := range files {
		if p := strings.SplitN(f.Go, ".", 3); f.Unavailable == "" && len(p) >= 2 {
			set[p[0]+"."+p[1]] = true
		}
	}
	return sortedKeys(set)
}

// emitted runs the default detectors, with the default thresholds and with every threshold at 0, on the recorded profiles of every Go minor
// of the manifest (one bundle per program and minor), on the recorded traces of each minor (one bundle per trace, GOMAXPROCS 8, as the rt
// tests) and on the synthetic threadcreate profile (GOMAXPROCS 8), and returns the pairs (code, metric, unit) they emitted. The list is one
// for every version, so it is checked against the union of the minors: go1.27 emits what go1.26 cannot (goroutineleak).
func emitted(t *testing.T) map[[3]string]emission {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testprog", "MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files []evidenceFile
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	opts := analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"}
	var bundles []*analysis.Bundle
	for _, gv := range manifestMinors(m.Files) {
		bundles = append(bundles, minorBundles(t, m.Files, gv, opts)...)
	}
	b, err := analysis.Load([]analysis.Input{threadcreateSynthetic()}, analysis.Meta{Uptime: time.Hour, GOMAXPROCS: 8}, opts)
	if err != nil {
		t.Fatalf("analysis.Load(threadcreate): %v", err)
	}
	bundles = append(bundles, b)

	out := map[[3]string]emission{}
	for _, b := range bundles {
		def := detector.DefaultThresholds()
		zero := detector.DefaultThresholds()
		for k := range zero {
			zero[k] = 0
		}
		for _, th := range []detector.Thresholds{def, zero} {
			fs, _, err := detector.Run(context.Background(), detector.Default(), b, th)
			if err != nil {
				t.Fatalf("detector.Run: %v", err)
			}
			for _, f := range fs {
				for _, e := range f.Evidence {
					k := [3]string{f.Code, e.Metric, e.Unit}
					em := out[k]
					em.threshold = em.threshold || e.Threshold != 0
					out[k] = em
				}
			}
		}
	}
	return out
}

// minorBundles loads the bundles of one Go minor gv: the recorded profiles of each program, with the instants of the calibration and of the
// goroutine pair, and the recorded traces. An unavailable entry has no file, so it is skipped, as the other manifest readers skip it (ADR-0008 §5).
func minorBundles(t *testing.T, files []evidenceFile, gv string, opts analysis.Options) []*analysis.Bundle {
	t.Helper()
	// have holds the recorded profile names of gv: a glob of the module tree is slow on some checkouts.
	have := map[string]bool{}
	progs := map[string]bool{}
	traces := map[string]string{}
	for _, f := range files {
		if !strings.HasPrefix(f.Go, gv+".") || f.Unavailable != "" {
			continue
		}
		name := f.Prog
		if strings.HasPrefix(f.Kind, "fixed.") || strings.HasSuffix(f.Kind, ".fixed") {
			name += ".fixed"
		}
		switch f.Kind {
		case "trace", "trace.fixed":
			traces[name] = filepath.Join("..", "..", f.File)
			continue
		}
		have[filepath.Base(f.File)] = true
		progs[name] = true
	}
	var bundles []*analysis.Bundle
	for _, name := range sortedKeys(progs) {
		in := recordedInputs(t, name, gv, have)
		if len(in) == 0 {
			continue
		}
		b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour, GoVersion: gv}, opts)
		if err != nil {
			t.Fatalf("analysis.Load(%s): %v", name, err)
		}
		bundles = append(bundles, b)
	}
	for _, name := range sortedKeys(traces) {
		data, err := os.ReadFile(traces[name])
		if err != nil {
			t.Fatalf("trace %s: %v", name, err)
		}
		b, err := analysis.Load([]analysis.Input{{Kind: report.KindTrace, Name: "trace", Data: data}}, analysis.Meta{GOMAXPROCS: 8}, opts)
		if err != nil {
			t.Fatalf("analysis.Load(trace %s): %v", name, err)
		}
		bundles = append(bundles, b)
	}
	return bundles
}

// sortedKeys returns the keys of m in order, so that the runs are the same each time.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestEvidenceListComplete (RFC-0014 §5 R14 regra 1, (i) and (ii)): the list and the detectors agree in both directions. A pair the detectors
// emit must be in the list with the same unit, and a non-zero threshold needs the threshold flag. An entry the recordings do not emit needs
// its "unverified:" reason, and an entry that they emit must not carry one.
func TestEvidenceListComplete(t *testing.T) {
	list := readEvidenceList(t)
	got := emitted(t)
	known := map[[3]string]evidenceListEntry{}
	for _, e := range list {
		known[[3]string{e.code, e.metric, e.unit}] = e
	}
	for k, em := range got {
		e, ok := known[k]
		if !ok {
			t.Errorf("par emitido fora da lista: code=%s metric=%s unit=%s", k[0], k[1], k[2])
			continue
		}
		if em.threshold && !e.threshold {
			t.Errorf("par %s/%s emite Threshold diferente de 0 e a lista (linha %d) não tem threshold", k[0], k[1], e.line)
		}
	}
	for _, e := range list {
		_, emittedNow := got[[3]string{e.code, e.metric, e.unit}]
		switch {
		case !emittedNow && !e.unverified:
			t.Errorf("entrada da lista (linha %d) %s/%s não é emitida por nenhum perfil gravado: falta // unverified: <motivo>", e.line, e.code, e.metric)
		case emittedNow && e.unverified:
			t.Errorf("entrada da lista (linha %d) %s/%s é emitida e não deve ter // unverified:", e.line, e.code, e.metric)
		}
	}
}

// TestEvidenceMetricsInList (RFC-0014 §5 R14 regra 1, (iii)): every metric literal and every metric constant of detector/**, in the
// non-test files, is the metric of some entry of the list. A param metric (cpu/hotpath.go hotFinding) is covered by TestEvidenceListComplete.
func TestEvidenceMetricsInList(t *testing.T) {
	inList := map[string]bool{}
	for _, e := range readEvidenceList(t) {
		inList[e.metric] = true
	}
	fset := token.NewFileSet()
	err := filepath.Walk(filepath.Join("..", "..", "detector"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", p, err)
		}
		consts := map[string]string{}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, sp := range g.Specs {
				vs := sp.(*ast.ValueSpec)
				for i, n := range vs.Names {
					if i < len(vs.Values) {
						if b, ok := vs.Values[i].(*ast.BasicLit); ok && b.Kind == token.STRING {
							consts[n.Name], _ = strconv.Unquote(b.Value)
						}
					}
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			if id, ok := kv.Key.(*ast.Ident); !ok || id.Name != "Metric" {
				return true
			}
			var name string
			switch v := kv.Value.(type) {
			case *ast.BasicLit:
				name, _ = strconv.Unquote(v.Value)
			case *ast.Ident:
				c, ok := consts[v.Name]
				if !ok {
					return true // a parameter: covered by the emission check
				}
				name = c
			}
			if name != "" && !inList[name] {
				t.Errorf("%s: métrica %q de Metric: fora da lista de evidence_names.go", fset.Position(kv.Pos()), name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
