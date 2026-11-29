//go:build integration

// File calibration_integration_test.go checks the default thresholds of the detectors against the RFC tables (RFC-0004 to RFC-0008
// §5) and against the recorded samples of make record (BE-F4-006; ADR-0013; PRJ-11). It reads recorded profiles only, never a live
// run, so that it fits -timeout 30s with -race. It runs with -tags=integration.

package detector_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"regexp"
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
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/churn"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcpressure"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/jsonheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/logspam"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/nplus"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/reference"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/regexloop"
	"github.com/fsvxavier/gopherscope/report"
)

// minMargin is the margin each side must keep (ADR-0013 §4; BE-F4-006 Lacuna 1).
const minMargin = 1.5

// calWindow is the length of a recorded session of a cpu sample; the mem samples use 1,5 s with a heap pair (detector/mem).
const calWindow = 2 * time.Second

// sample is a cobaia pair of one threshold: the code it must produce, the threshold, the evidence metric the threshold judges, the kinds
// it is recorded with, and the gap of PRJ-11 when its margins cannot be met by any value of the threshold.
type sample struct {
	prog   string
	code   string
	thr    string
	metric string
	cpu    bool // the cpu profile
	allocs bool // the allocs profile (cpu.gc_pressure)
	pair   bool // the heap pair of mem.alloc_churn
	gap    string
}

// samples are the thresholds calibrated in BE-F4-006: the cpu rules, mem.alloc_churn and io.n_plus_one, each with its sample pair.
var samples = []sample{
	{prog: "hotpath", code: "cpu.hot_path", thr: "cpu.hot_flat_share", metric: "flat_share", cpu: true},
	{prog: "jsonheavy", code: "cpu.serialization", thr: "cpu.serialization_share", metric: "share", cpu: true,
		gap: "a referência codifica JSON em cada chamada, e a fração de serialização dela fica perto da do defeito; nenhum padrão dá 1,5 dos dois lados (PRJ-11)"},
	{prog: "regexloop", code: "cpu.regex_compile", thr: "cpu.regex_share", metric: "share", cpu: true},
	{prog: "logspam", code: "cpu.logging", thr: "cpu.logging_share", metric: "share", cpu: true},
	{prog: "gcpressure", code: "cpu.gc_pressure", thr: "cpu.gc_share", metric: "gc_share", cpu: true, allocs: true},
	{prog: "churn", code: "mem.alloc_churn", thr: "mem.churn_share", metric: "alloc_share", cpu: true, pair: true,
		gap: "a referência tem um sítio de alocação com fração perto da do defeito e retenção zero; nenhum padrão dá 1,5 dos dois lados (PRJ-11)"},
	{prog: "nplus", code: "io.n_plus_one", thr: "io.nplus_share", metric: "sql_share", cpu: true},
}

// goMinor is the go1.X form of the running toolchain, the form of the recorded file names (make record).
func goMinor(t *testing.T) string {
	t.Helper()
	parts := strings.Split(strings.TrimPrefix(runtime.Version(), "go"), ".")
	if len(parts) < 2 {
		t.Skipf("versão do Go sem a forma go1.X: %s", runtime.Version())
	}
	return "go" + parts[0] + "." + parts[1]
}

// t0 is the instant given to the recorded inputs; only the order of the portraits matters to the analysis.
var t0 = time.Date(2026, time.November, 29, 10, 0, 0, 0, time.UTC)

// inputs loads the recorded inputs of prog (a name such as hotpath or churn.fixed) for the kinds of s, with the instants and windows of
// the capture of the samples (detector/mem/recorded_test.go, make record).
func inputs(t *testing.T, prog string, s sample, gv string) []analysis.Input {
	t.Helper()
	var in []analysis.Input
	if s.cpu {
		c := testprog.LoadRecorded(t, prog, report.KindCPU, gv)
		c.TakenAt, c.Duration = t0, calWindow
		in = append(in, c)
	}
	if s.allocs {
		a := testprog.LoadRecorded(t, prog, report.KindAllocs, gv)
		a.TakenAt, a.Duration = t0, calWindow
		in = append(in, a)
	}
	if s.pair {
		first := testprog.LoadRecorded(t, prog, report.Kind("heap.first"), gv)
		second := testprog.LoadRecorded(t, prog, report.KindHeap, gv)
		first.Kind, first.TakenAt = report.KindHeap, t0
		second.Kind, second.TakenAt = report.KindHeap, t0.Add(time.Second)
		in = append(in, first, second)
	}
	return in
}

// findings runs every default detector on in with thresholds th and returns the findings and the rules that were not evaluated.
func findings(t *testing.T, in []analysis.Input, th detector.Thresholds) []report.Finding {
	t.Helper()
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	fs, _, err := detector.Run(context.Background(), detector.Default(), b, th)
	if err != nil {
		t.Fatalf("detector.Run: %v", err)
	}
	return fs
}

// measured returns the largest value of the evidence metric of code, read with the threshold set to 0 so that every site is reported.
// With atMark set, only the findings at the marked line of the sample (or process-level ones, with no location) count.
func measured(t *testing.T, in []analysis.Input, s sample, source string, atMark bool) (float64, bool) {
	t.Helper()
	th := detector.DefaultThresholds()
	th[s.thr] = 0
	line := 0
	if atMark {
		marks, err := testprog.Expectations(source)
		if err != nil {
			t.Fatalf("Expectations: %v", err)
		}
		for _, m := range marks {
			if m.Code == s.code {
				line = m.Line
			}
		}
	}
	best, found := 0.0, false
	for _, f := range findings(t, in, th) {
		if f.Code != s.code {
			continue
		}
		atLine := f.Location.Line == line && strings.HasSuffix(f.Location.File, source)
		processLevel := f.Location.File == "" && f.Location.Line == 0
		if atMark && !atLine && !processLevel {
			continue
		}
		for _, e := range f.Evidence {
			if e.Metric == s.metric && e.Threshold == 0 && (!found || e.Value > best) {
				best, found = e.Value, true
			}
		}
	}
	return best, found
}

// source returns the repository path of the sample's source, from the registry.
func source(t *testing.T, prog string) string {
	t.Helper()
	p, ok := testprog.Get(prog)
	if !ok {
		t.Fatalf("cobaia %s não registrado", prog)
	}
	return p.Source
}

// TestMargins checks, for every calibrated threshold, that the defective sample's value at its marked line is at least 1,5 times the
// default, and that the largest value of the corrected sample and of the reference is at most the default divided by 1,5 (BE-F4-006
// Passo 1; ADR-0013 §4). The values come from the recorded profiles of make record. A gap of PRJ-11 is logged with its numbers and
// skipped with its reason. Every declared threshold that is not calibrated here is listed as not calibrated, with the reason.
func TestMargins(t *testing.T) {
	gv := goMinor(t)
	calibrated := map[string]bool{}
	for _, s := range samples {
		calibrated[s.thr] = true
		t.Run(s.thr, func(t *testing.T) {
			def := detector.DefaultThresholds()[s.thr]
			src := source(t, s.prog)
			defect, ok := measured(t, inputs(t, s.prog, s, gv), s, src, true)
			if !ok {
				t.Fatalf("o trecho marcado de %s não disparou %s no perfil gravado", s.prog, s.code)
			}
			fixed, fixedFound := measured(t, inputs(t, s.prog+".fixed", s, gv), s, src, false)
			ref, _ := measured(t, inputs(t, "reference", s, gv), s, source(t, "reference"), false)
			t.Logf("%s: padrão %g; defeito %.4g (margem %.2f); corrigida %.4g (com evidência: %v); referência %.4g (margem %s)",
				s.thr, def, defect, defect/def, fixed, fixedFound, ref, marginOf(def, ref))
			if defect < minMargin*def {
				t.Errorf("defeito %.4g a menos de %.1f vezes o padrão %g", defect, minMargin, def)
			}
			// A corrected sample without evidence at threshold 0 has no site of the metric at all: its value is 0, which is the
			// quiet side by construction, not a measured margin (RFC-0004 §10.1 2026-11-29).
			if fixed > def/minMargin {
				t.Errorf("versão corrigida %.4g acima de %g (padrão dividido por %.1f)", fixed, def, minMargin)
			}
			// A gap of PRJ-11 fails only on the reference side; the defect and corrected sides above stay checked.
			if s.gap != "" {
				t.Skipf("lacuna PRJ-11 (só o lado da referência): %s", s.gap)
			}
			if ref > def/minMargin {
				t.Errorf("referência %.4g acima de %g (padrão dividido por %.1f)", ref, def, minMargin)
			}
		})
	}
	// Every other declared threshold is listed: not calibrated in this round, with the reason. None is omitted in silence.
	for _, info := range detector.Declared() {
		if calibrated[info.Name] {
			continue
		}
		t.Run(info.Name, func(t *testing.T) {
			t.Skipf("não calibrado nesta rodada (BE-F4-006): %s", notCalibratedReason(info.Name))
		})
	}
}

// marginOf is the margin of the reference below the default, or ∞ when the reference has no value above zero.
func marginOf(def, ref float64) string {
	if ref <= 0 {
		return "∞"
	}
	return strconv.FormatFloat(def/ref, 'f', 2, 64)
}

// notCalibratedReason says why a declared threshold is not measured in BE-F4-006: a gate, a rule with several thresholds, or a rule
// with a recorded profile whose metric is not mapped to a single threshold yet.
func notCalibratedReason(name string) string {
	switch {
	case strings.HasSuffix(name, "min_cpu_total") || strings.HasSuffix(name, "_min_samples") ||
		strings.HasSuffix(name, "kind_min_cpu_samples") || strings.HasSuffix(name, "_min_bytes") || strings.HasSuffix(name, "_min_objects") ||
		strings.HasSuffix(name, "_min_growth") || strings.HasSuffix(name, "_min_count") || strings.HasSuffix(name, "_min_waiters") ||
		strings.HasSuffix(name, "_min_minutes") || strings.HasSuffix(name, "_min_goroutines") || strings.HasSuffix(name, "_min_share") ||
		strings.HasSuffix(name, "_min_util") || strings.HasSuffix(name, "_min_bytes"):
		return "é um piso (gate) de sessão, não um limiar de disparo; o piso é medido só quando a regra que ele protege for calibrada"
	case strings.HasPrefix(name, "conc.") || strings.HasPrefix(name, "io.") || strings.HasPrefix(name, "rt.") || strings.HasPrefix(name, "mem.") || strings.HasPrefix(name, "cpu."):
		return "a regra tem mais de um limiar ou lê perfil diferente do par medido; há cobaia gravada (ver make record), mas a métrica do limiar não foi mapeada a um par nesta rodada"
	default:
		return "limiar de outra área (render, análise ou relatório), fora dos RFC-0004 a RFC-0008"
	}
}

// TestFixedStaysQuiet checks that the corrected sample of each calibrated threshold does not produce its code at the default threshold,
// and that the reference recorded profiles give no finding of high or critical severity under the defaults (RFC-0003; PRJ-01 §6).
func TestFixedStaysQuiet(t *testing.T) {
	gv := goMinor(t)
	for _, s := range samples {
		t.Run(s.thr, func(t *testing.T) {
			for _, f := range findings(t, inputs(t, s.prog+".fixed", s, gv), detector.DefaultThresholds()) {
				if f.Code == s.code {
					t.Errorf("versão corrigida de %s gerou %s em %s:%d", s.prog, s.code, f.Location.File, f.Location.Line)
				}
			}
		})
	}
	t.Run("referencia", func(t *testing.T) {
		in := inputs(t, "reference", sample{cpu: true, allocs: true, pair: true}, gv)
		for _, f := range findings(t, in, detector.DefaultThresholds()) {
			if f.Severity == report.SeverityHigh || f.Severity == report.SeverityCritical {
				t.Errorf("referência gerou %s de severidade %s", f.Code, f.Severity)
			}
		}
	})
}

// TestNegativeProofHealthy is the negative proof of the healthy check (BE-F4-006 Passo 8). Lowering cpu.hot_flat_share to 0,005 and
// cpu.hot_high_share to 0,005 (the threshold that sets the severity high, detector/cpu/hotpath.go severity) makes the recorded reference
// give a cpu.hot_path of severity high, so the check that no high finding exists on the reference fails. Lowering only the flat share
// does not do it: the reference's largest flat share is about 0,008, below 0,05, and its severity stays medium below hot_high_share.
func TestNegativeProofHealthy(t *testing.T) {
	gv := goMinor(t)
	th := detector.DefaultThresholds()
	th["cpu.hot_flat_share"] = 0.005
	th["cpu.hot_high_share"] = 0.005
	in := inputs(t, "reference", sample{cpu: true}, gv)
	for _, f := range findings(t, in, th) {
		if f.Code == "cpu.hot_path" && f.Severity == report.SeverityHigh {
			return
		}
	}
	t.Fatal("a prova negativa não produziu cpu.hot_path de severidade high no serviço de referência")
}

// rfcFile is one RFC whose §5 table holds the defaults of a set of detectors, with the areas its names may take.
type rfcFile struct {
	name  string
	areas []string
}

// rfcs are the RFCs whose §5 tables hold the default thresholds (ADR-0013). RFC-0008 also covers conc.parallel_* (conc.low_parallelism).
var rfcs = []rfcFile{
	{"RFC-0004-detectores-de-cpu.md", []string{"cpu"}},
	{"RFC-0005-detectores-de-memoria.md", []string{"mem"}},
	{"RFC-0006-detectores-de-concorrencia.md", []string{"conc"}},
	{"RFC-0007-detectores-de-io-e-integracao.md", []string{"io"}},
	{"RFC-0008-execution-trace.md", []string{"rt", "conc"}},
}

// rfcUndeclared lists the names of an RFC table that are not thresholds of a detector: the trace size limit of RFC-0008 is enforced by
// the trace reader (tracex), not declared with ADR-0013 §1. They are listed here, not skipped in silence.
var rfcUndeclared = map[string]string{
	"max_trace_bytes": "limite de gravação do trace (tracex), não declarado como limiar de detector (ADR-0013 §1); fora desta calibração",
}

// tableRow is one row of a "Limiar | Padrão" table: the threshold name and its value text.
type tableRow struct {
	name, value string
}

// readTable returns the rows of the "Limiar | Padrão" table of the RFC file, in order.
func readTable(t *testing.T, file string) []tableRow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "Arch", "RFC", file))
	if err != nil {
		t.Fatal(err)
	}
	var out []tableRow
	in := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "| Limiar | Padrão |") {
			in = true
			continue
		}
		if !in {
			continue
		}
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) < 2 || !strings.HasPrefix(strings.TrimSpace(cells[0]), "`") {
			continue
		}
		out = append(out, tableRow{name: strings.Trim(strings.TrimSpace(cells[0]), "`"), value: strings.TrimSpace(cells[1])})
	}
	return out
}

// numberRE reads the number at the start of a table value, with the thousands spaces and the decimal comma of the RFCs, and its unit.
var numberRE = regexp.MustCompile(`^(\d{1,3}(?: \d{3})+|\d+)(?:,(\d+))?\s*(?:(%|GiB|MiB|KiB|ms|s|B)(?:$|[^\p{L}]))?`)

// parseValue turns a table value into the unit of the declared default: percentages become ratios, byte sizes are bytes, and times
// are nanoseconds, as the detectors declare them (ADR-0013 §1). ok is false when the text has no number.
func parseValue(value string) (float64, bool) {
	if i := strings.Index(value, "("); i >= 0 {
		value = value[:i]
	}
	m := numberRE.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], " ", "")+"."+zeroIfEmpty(m[2]), 64)
	if err != nil {
		return 0, false
	}
	switch m[3] {
	case "%":
		v /= 100
	case "KiB":
		v *= 1 << 10
	case "MiB":
		v *= 1 << 20
	case "GiB":
		v *= 1 << 30
	case "ms":
		v *= 1e6
	case "s":
		v *= 1e9
	}
	return v, true
}

// zeroIfEmpty gives "0" for an empty decimal part, so that "1" and "0,9" parse the same way.
func zeroIfEmpty(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

// areaOf returns the area of a declared name, the part before the dot.
func areaOf(name string) string {
	area, _, _ := strings.Cut(name, ".")
	return area
}

// TestDefaultsMatchRFC checks that every row of the §5 table of RFC-0004 to RFC-0008 names one declared threshold, and that its value is
// the declared default (ADR-0013). Rows that name no declared threshold fail, except the ones in rfcUndeclared.
//
// Limits: only the "| Limiar | Padrão |" table is read, not the §10.1 revisions, so a revision that changes a value without updating
// the table is not caught here; the rule of the acervo is that a revision updates the table too (AGENTS.md §3).
func TestDefaultsMatchRFC(t *testing.T) {
	defaults := detector.DefaultThresholds()
	declared := detector.Declared()
	for _, rf := range rfcs {
		t.Run(rf.name, func(t *testing.T) {
			rows := readTable(t, rf.name)
			if len(rows) == 0 {
				t.Fatal("tabela Limiar | Padrão não encontrada")
			}
			for _, row := range rows {
				if why, ok := rfcUndeclared[row.name]; ok {
					t.Logf("%s: %s sem limiar declarado (%s)", rf.name, row.name, why)
					continue
				}
				var names []string
				for _, d := range declared {
					if strings.HasSuffix(d.Name, "."+row.name) && contains(rf.areas, areaOf(d.Name)) {
						names = append(names, d.Name)
					}
				}
				if len(names) != 1 {
					t.Errorf("%s: `%s` não nomeia um limiar declarado (candidatos %v)", rf.name, row.name, names)
					continue
				}
				want, ok := parseValue(row.value)
				if !ok {
					t.Errorf("%s: valor de `%s` não lido: %q", rf.name, row.name, row.value)
					continue
				}
				got := defaults[names[0]]
				if !close(got, want) {
					t.Errorf("%s: padrão de %s é %v; a tabela diz %v (%q)", rf.name, names[0], got, want, row.value)
				}
			}
		})
	}
}

// TestEveryThresholdDocumented checks both directions: every declared threshold of a detector area has its name in some RFC (as a
// backticked name in the text or a table), and every RFC table row names a declared threshold (TestDefaultsMatchRFC).
//
// Limits: only the thresholds of the detector areas (conc, cpu, ioint, mem, rt) are checked, not those of render, analysis or report,
// and a mention anywhere in any RFC counts, prose included.
func TestEveryThresholdDocumented(t *testing.T) {
	var text strings.Builder
	entries, err := os.ReadDir(filepath.Join("..", "Arch", "RFC"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") {
			data, err := os.ReadFile(filepath.Join("..", "Arch", "RFC", e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			text.Write(data)
		}
	}
	doc := text.String()
	for _, d := range detector.Declared() {
		bare := d.Name[strings.Index(d.Name, ".")+1:]
		if !strings.Contains(doc, "`"+bare+"`") && !strings.Contains(doc, "`"+d.Name+"`") {
			t.Errorf("limiar %s declarado e sem linha em nenhum RFC", d.Name)
		}
	}
}

// contains reports whether s is one of list.
func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// close reports whether a and b agree to 1e-9 of their size, so that a value of 0,15 and 15% compare equal.
func close(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}
