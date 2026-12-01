// File names_test.go tests the derivation of the names that the dashboards may cite (RFC-0017 §4.2): the names come from the constants and
// the instruments of integrations/otel, and the table of RFC-0014 §3 must match the constants of catalog.go (RFC-0017 T3).

package dashboards

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rfcCatalogFile is the catalogue table of RFC-0014 §3, which must list the same names as the constants of catalog.go.
const rfcCatalogFile = "../../Arch/RFC/RFC-0014-integracao-opentelemetry.md"

// rfcOnlyNames are the names that RFC-0014 §3 lists and the module does not emit. Each entry cites the revision that records it; the test
// fails when the name shows up in the code, or when the revision no longer lists it, so a stale exception does not stay.
var rfcOnlyNames = map[string]string{
	"gopherscope.detectors.count": "RFC-0014 §10.1, 2026-11-28 (BE-F3-010), desvio 2: não emitido (traces.go:73), pendência do RFC",
}

// nonCatalogueConsts are the constants of catalog.go that are not names of the RFC-0014 §3 table: the scope, its version, the role
// values of an evidence point and the label of an exemplar.
var nonCatalogueConsts = map[string]bool{
	"ScopeName":            true,
	"ScopeVersion":         true,
	"roleValue":            true,
	"roleThreshold":        true,
	"exemplarLabelTraceID": true,
}

// backtickName matches a name written between backticks in a table cell.
var backtickName = regexp.MustCompile("`([^`]+)`")

// TestAllowedNamesFromCatalog checks RFC-0017 §4.2 (T3) on the real catalogue: the derived names exist and an invented one does not.
func TestAllowedNamesFromCatalog(t *testing.T) {
	names := allowedNames()
	for _, want := range []string{
		"gopherscope_sessions_total",
		"gopherscope_session_duration_seconds_bucket",
		"gopherscope_session_duration_seconds_sum",
		"gopherscope_session_duration_seconds_count",
		"gopherscope_findings_total",
		"gopherscope_denied_total",
		"gopherscope_finding_evidence_size_bytes",
		"gopherscope_finding_evidence_duration_seconds",
		"gopherscope_finding_evidence_count",
		"gopherscope_finding_evidence_ratio",
		"gopherscope_finding_code",
		"gopherscope_evidence_metric",
		"gopherscope_finding_exemplar_trace_id",
		"span.gopherscope.step.skipped",
		"gopherscope.collect",
		"traces_span_metrics_calls_total",
	} {
		if !names[want] {
			t.Errorf("%s ausente de allowedNames", want)
		}
	}
	if names["gopherscope_bogus_total"] {
		t.Error("gopherscope_bogus_total não é emitido e entrou em allowedNames")
	}
}

// TestNamesFromFakeCatalog proves that the set is computed from the files: a fixture with one counter yields exactly that counter.
func TestNamesFromFakeCatalog(t *testing.T) {
	names, err := namesFrom(filepath.Join("testdata", "fake", "catalog.go"), filepath.Join("testdata", "fake", "metrics.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !names["gopherscope_bogus_total"] {
		t.Error("o contador do catálogo falso não entrou no conjunto")
	}
	if names["gopherscope_sessions_total"] {
		t.Error("o conjunto lido do arquivo falso contém um nome do catálogo real: o conjunto não vem dos arquivos")
	}
	if names["literal_total"] {
		t.Error("a chamada com nome literal não é métrica do catálogo e não deveria entrar")
	}
}

// TestNamesFromErrors checks that a source that does not parse or does not give a metric its name or unit fails, instead of passing
// over an empty or partial list.
func TestNamesFromErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cat := write("cat.go", "package otelscope\n\nconst metricX = \"gopherscope.x\"\n")
	for _, tc := range []struct {
		name            string
		catalog, metric string
	}{
		{"catálogo ausente", filepath.Join(dir, "nao-existe.go"), metricsPath},
		{"catálogo com erro de sintaxe", write("bad.go", "package otelscope\nconst ("), metricsPath},
		{"catálogo com constante sem valor literal", write("lit.go",
			"package otelscope\nfunc h() {}\nconst a, b = \"x\"\nconst n = 1\nconst f = g()\n"), metricsPath},
		{"métricas com erro de sintaxe", cat, write("m0.go", "package x\nfunc (")},
		{"métricas ausentes", cat, filepath.Join(dir, "nao-existe.go")},
		{"métrica sem valor no catálogo", cat, write("m1.go",
			"package otelscope\nfunc f(m metric.Meter) { _, _ = m.Int64Counter(metricMissing, metric.WithUnit(\"{x}\")) }\n")},
		{"métrica sem unidade", cat, write("m2.go",
			"package otelscope\nfunc f(m metric.Meter) { _, _ = m.Int64Counter(metricX) }\n")},
		{"unidade numérica, não texto", cat, write("m4.go",
			"package otelscope\nfunc f(m metric.Meter) { _, _ = m.Int64Counter(metricX, metric.WithUnit(1)) }\n")},
		{"unidade que não é literal", cat, write("m3.go",
			"package otelscope\nfunc f(m metric.Meter, u string) { _, _ = m.Int64Counter(metricX, metric.WithUnit(u)) }\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := namesFrom(tc.catalog, tc.metric); err == nil {
				t.Error("erro esperado, veio nil")
			}
		})
	}
}

// TestAllowedNamesPanics checks that allowedNames fails loudly when its sources cannot be read, instead of returning an empty list.
func TestAllowedNamesPanics(t *testing.T) {
	old := catalogPath
	t.Cleanup(func() { catalogPath = old })
	catalogPath = filepath.Join(t.TempDir(), "nao-existe.go")
	defer func() {
		if recover() == nil {
			t.Error("allowedNames não entrou em pânico com o catálogo ausente")
		}
	}()
	allowedNames()
}

// TestUnitOptionIsFound checks that metric.WithUnit is found among other options of a constructor, and that the unit it gives is the one
// of the name: a counter in By gives gopherscope_x_bytes_total.
func TestUnitOptionIsFound(t *testing.T) {
	dir := t.TempDir()
	cat := filepath.Join(dir, "cat.go")
	if err := os.WriteFile(cat, []byte("package otelscope\nconst metricX = \"gopherscope.x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := filepath.Join(dir, "m.go")
	src := "package otelscope\nfunc f(m metric.Meter) { _, _ = m.Int64Counter(metricX, metric.WithDescription(\"d\"), metric.WithUnit(\"By\")) }\n"
	if err := os.WriteFile(m, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	names, err := namesFrom(cat, m)
	if err != nil {
		t.Fatal(err)
	}
	if !names["gopherscope_x_bytes_total"] {
		t.Errorf("contador em By entre outras opções não gerou gopherscope_x_bytes_total: %v", names)
	}
}

// TestPromNames checks the rules of RFC-0017 §4.2 on one instrument of each kind and unit.
func TestPromNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   instrument
		want []string
	}{
		{"contador sem unidade de medida", instrument{"gopherscope.sessions", "counter", "{session}"}, []string{"gopherscope_sessions_total"}},
		{"contador com unidade 1", instrument{"gopherscope.x", "counter", "1"}, []string{"gopherscope_x_total"}},
		{"histograma em segundos", instrument{"gopherscope.session.duration", "histogram", "s"},
			[]string{"gopherscope_session_duration_seconds_bucket", "gopherscope_session_duration_seconds_sum", "gopherscope_session_duration_seconds_count"}},
		{"gauge em bytes", instrument{"gopherscope.finding.evidence.size", "gauge", "By"}, []string{"gopherscope_finding_evidence_size_bytes"}},
		{"gauge em segundos", instrument{"gopherscope.finding.evidence.duration", "gauge", "s"}, []string{"gopherscope_finding_evidence_duration_seconds"}},
		{"gauge com contagem", instrument{"gopherscope.finding.evidence.count", "gauge", "{item}"}, []string{"gopherscope_finding_evidence_count"}},
		{"gauge de razão", instrument{"gopherscope.finding.evidence.ratio", "gauge", "1"}, []string{"gopherscope_finding_evidence_ratio"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := promNames(tc.in)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("promNames(%+v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// rfcNames returns the names written between backticks in the Nome and Atributos columns of the RFC-0014 §3 table, keeping only the
// dotted names (the label trace_id of R7 is not a catalogue name).
func rfcNames(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(rfcCatalogFile)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	inTable := false
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "| Tipo | Nome | Unidade ou tipo | Atributos |") {
			inTable = true
			continue
		}
		if !inTable {
			continue
		}
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(line, "|")
		if len(cells) < 5 || strings.Contains(cells[1], "---") {
			continue
		}
		for _, col := range []string{cells[2], cells[4]} {
			for _, m := range backtickName.FindAllStringSubmatch(col, -1) {
				if strings.Contains(m[1], ".") {
					out[m[1]] = true
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("tabela de RFC-0014 §3 não encontrada")
	}
	return out
}

// TestRFCCatalogMatchesCode checks RFC-0017 T3 for the catalogue: the names of the RFC-0014 §3 table equal, as a set, the constants of
// catalog.go, except the exceptions of rfcOnlyNames, which are checked against the code and the revision that records them.
func TestRFCCatalogMatchesCode(t *testing.T) {
	doc := rfcNames(t)
	consts, err := catalogConsts(catalogPath)
	if err != nil {
		t.Fatal(err)
	}
	code := map[string]bool{}
	for id, v := range consts {
		if !nonCatalogueConsts[id] {
			code[v] = true
		}
	}
	for n, why := range rfcOnlyNames {
		if code[n] {
			t.Errorf("%s está no código e em rfcOnlyNames (%s): remova a exceção", n, why)
		}
		if !doc[n] {
			t.Errorf("%s está em rfcOnlyNames mas não na tabela de RFC-0014 §3: a exceção está velha", n)
		}
		delete(doc, n)
	}
	for n := range doc {
		if !code[n] {
			t.Errorf("%s está na tabela de RFC-0014 §3 e não no código", n)
		}
	}
	for n := range code {
		if !doc[n] {
			t.Errorf("%s está no código e não na tabela de RFC-0014 §3", n)
		}
	}
}
