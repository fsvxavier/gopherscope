// File evidence_list_test.go checks the hand-written closed list of the evidence gauges (RFC-0014 §5 R14 regra 1,
// integrations/otel/evidence_names.go) against the detectors: every pair the detectors emit on the recorded profiles of make record is in
// the list, every entry is emitted or carries an "unverified" reason, and every metric literal of detector/** is in the list for some code.
// The list is read with go/parser only, because the root module cannot import the integrations/otel module.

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
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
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

// readList parses integrations/otel/evidence_names.go and returns its entries in order. An entry is unverified when a comment that starts
// with "unverified:" ends on the line above it.
func readList(t *testing.T) []evidenceListEntry {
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

// emission is one pair the detectors emitted, with whether any of its evidence carried a non-zero Threshold.
type emission struct{ threshold bool }

// emitted runs the default detectors, with the default thresholds and with every threshold at 0, on every recorded profile of the running
// Go minor (make record) and returns the pairs (code, metric, unit) they emitted.
func emitted(t *testing.T) map[[3]string]emission {
	t.Helper()
	gv := evidenceGoMinor(t)
	raw, err := os.ReadFile(filepath.Join("..", "testprog", "MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files []struct{ File, Prog, Kind, Go string }
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	// have holds the recorded files of the running Go minor, by name: a glob of the module tree is slow on some checkouts.
	have := map[string]bool{}
	progs := map[string]bool{}
	for _, f := range m.Files {
		if !strings.HasPrefix(f.Go, gv+".") {
			continue
		}
		have[filepath.Base(f.File)] = true
		name := f.Prog
		if strings.HasPrefix(f.Kind, "fixed.") {
			name += ".fixed"
		}
		progs[name] = true
	}
	out := map[[3]string]emission{}
	for name := range progs {
		in := recordedInputs(t, name, gv, have)
		if len(in) == 0 {
			continue
		}
		b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
		if err != nil {
			t.Fatalf("analysis.Load(%s): %v", name, err)
		}
		def := detector.DefaultThresholds()
		zero := detector.DefaultThresholds()
		for k := range zero {
			zero[k] = 0
		}
		for _, th := range []detector.Thresholds{def, zero} {
			fs, _, err := detector.Run(context.Background(), detector.Default(), b, th)
			if err != nil {
				t.Fatalf("detector.Run(%s): %v", name, err)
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

// recordedInputs loads every recorded kind of prog for gv with the instants of the calibration (detector/calibration_integration_test.go):
// the first of a pair is the earlier portrait, and the cpu and allocs profiles take the 2 s window.
func recordedInputs(t *testing.T, prog, gv string, have map[string]bool) []analysis.Input {
	t.Helper()
	t0 := time.Date(2026, time.November, 29, 10, 0, 0, 0, time.UTC)
	kinds := []report.Kind{report.KindCPU, report.KindAllocs, report.KindBlock, report.KindMutex}
	var in []analysis.Input
	for _, k := range kinds {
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
	return in
}

// recordedName is the file name make record gives <prog>.<kind> for gv.
func recordedName(prog string, kind any, gv string) string {
	return prog + "." + fmt.Sprint(kind) + "." + gv + ".pprof"
}

// evidenceGoMinor is the go1.X form of the running toolchain, the form of the recorded file names.
func evidenceGoMinor(t *testing.T) string {
	t.Helper()
	parts := strings.Split(strings.TrimPrefix(runtime.Version(), "go"), ".")
	if len(parts) < 2 {
		t.Skipf("versão do Go sem a forma go1.X: %s", runtime.Version())
	}
	return "go" + parts[0] + "." + parts[1]
}

// TestEvidenceListComplete (RFC-0014 §5 R14 regra 1, option c): the list and the detectors agree in both directions. A pair the detectors
// emit must be in the list with the same unit, and a non-zero threshold needs the threshold flag; an entry the recorded profiles do not
// emit needs its "unverified:" reason.
func TestEvidenceListComplete(t *testing.T) {
	list := readList(t)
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
		if _, ok := got[[3]string{e.code, e.metric, e.unit}]; ok {
			continue
		}
		if !e.unverified {
			t.Errorf("entrada da lista (linha %d) %s/%s não é emitida por nenhum perfil gravado: falta // unverified: <motivo>", e.line, e.code, e.metric)
		}
	}
}

// TestEvidenceMetricsInList (RFC-0014 §5 R14 regra 1, prova barata): every metric literal and every metric constant of detector/**, in the
// non-test files, is the metric of some entry of the list. A param metric (cpu/hotpath.go hotFinding) is covered by TestEvidenceListComplete.
func TestEvidenceMetricsInList(t *testing.T) {
	inList := map[string]bool{}
	for _, e := range readList(t) {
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
