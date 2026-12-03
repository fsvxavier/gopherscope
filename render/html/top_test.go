// File top_test.go checks the profile sections, the limits and the appendix of RFC-0010 §3 (sections 4 to 6), the top
// tables of R5 against go tool pprof, the size rule of R9 and the failed page of §6.

package html

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// recordedSummary loads the recorded CPU profile at path with analysis and returns its summary as report.ProfileSummary has
// it: the sample types, the totals by name, and the first twenty rows of each top table (DER-02 §4).
func recordedSummary(t *testing.T, path string) report.ProfileSummary {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := analysis.Load([]analysis.Input{{Kind: report.KindCPU, Data: data}}, analysis.Meta{},
		analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatal(err)
	}
	v, found := b.View(report.KindCPU)
	if !found {
		t.Fatal("no cpu view")
	}
	ps := report.ProfileSummary{Kind: report.KindCPU, Totals: map[string]int64{}}
	values := v.Values()
	for _, vt := range values {
		ps.SampleTypes = append(ps.SampleTypes, report.SampleType{Name: vt.Name, Unit: vt.Unit})
		total, err := v.Total(vt.Name)
		if err != nil {
			t.Fatal(err)
		}
		ps.Totals[vt.Name] = total
	}
	def := values[len(values)-1].Name
	if ps.TopFlat, err = v.TopFlat(def, 20); err != nil {
		t.Fatal(err)
	}
	if ps.TopCum, err = v.TopCum(def, 20); err != nil {
		t.Fatal(err)
	}
	return ps
}

// TestTopRows is R5: thirty functions give twenty rows per table, in the order of the profile, with the function, the value,
// the share, and the origin of each row.
func TestTopRows(t *testing.T) {
	ps := report.ProfileSummary{
		Kind:        report.KindCPU,
		SampleTypes: []report.SampleType{{Name: "cpu", Unit: "nanoseconds"}},
		Totals:      map[string]int64{"cpu": 1000},
	}
	for i := range 30 {
		row := report.FuncStat{Function: fmt.Sprintf("example.com/app.F%02d", i), Value: int64(1000 - i), Origin: report.OriginUser}
		ps.TopFlat = append(ps.TopFlat, row)
		ps.TopCum = append(ps.TopCum, report.FuncStat{Function: row.Function, Value: row.Value * 2, Origin: report.OriginDependency})
	}
	flat, cum := topRows("pt-BR", ps)
	if len(flat) != 20 || len(cum) != 20 {
		t.Fatalf("rows = %d flat and %d cum, want 20 and 20", len(flat), len(cum))
	}
	first := flat[0]
	if first.Function != "example.com/app.F00" || first.Origin != "user" {
		t.Errorf("first flat row = %+v", first)
	}
	if want := measured("pt-BR", report.Evidence{Value: 1000, Unit: "nanoseconds"}); first.Value != want {
		t.Errorf("value = %q, want %q", first.Value, want)
	}
	if want := report.FormatPercent("pt-BR", 1); first.Share != want {
		t.Errorf("share = %q, want %q (the value over the total)", first.Share, want)
	}
	// Each row has its own share, so a formula that is right only for the first row fails here.
	if want := report.FormatPercent("pt-BR", 981.0/1000); flat[19].Share != want {
		t.Errorf("share of row 19 = %q, want %q", flat[19].Share, want)
	}
	if cum[0].Origin != "dependency" {
		t.Errorf("cum origin = %q, want dependency", cum[0].Origin)
	}
}

// TestTopRowsEmpty checks that a profile with no sample type gives no rows, and that a zero total gives a zero share.
func TestTopRowsEmpty(t *testing.T) {
	if flat, cum := topRows("pt-BR", report.ProfileSummary{}); flat != nil || cum != nil {
		t.Errorf("rows of an empty profile = %v, %v", flat, cum)
	}
	ps := report.ProfileSummary{SampleTypes: []report.SampleType{{Name: "n", Unit: "count"}}, TopFlat: []report.FuncStat{{Function: "f", Value: 3}}}
	flat, _ := topRows("en-US", ps)
	if want := report.FormatPercent("en-US", 0); len(flat) != 1 || flat[0].Share != want {
		t.Errorf("share with no total = %+v, want %q", flat, want)
	}
}

// TestTopMatchesPprof is R5 against go tool pprof: for the recorded CPU profile of regexloop, the first five functions by their own
// value are the same, with the same value in nanoseconds, as `go tool pprof -top -unit=ns` prints (Go 1.27.4, the recording of
// BE-F4-007). The binary does not run here: the values are fixed. The values are not all distinct: mallocgc and memclrNoHeapPointers
// tie at 90 ms, and pprof puts them in name order, so a table sorted by name would put the regexp rows first and fail.
func TestTopMatchesPprof(t *testing.T) {
	ps := recordedSummary(t, "../../detector/cpu/testdata/regexloop.cpu.go1.27.pprof")
	flat, _ := topRows("pt-BR", ps)
	want := []report.FuncStat{
		{Function: "regexp.makeOnePass.func1", Value: 180_000_000, Origin: report.OriginStdlib},
		{Function: "runtime.mallocgcTinySC2", Value: 100_000_000, Origin: report.OriginRuntime},
		{Function: "runtime.mallocgc", Value: 90_000_000, Origin: report.OriginRuntime},
		{Function: "runtime.memclrNoHeapPointers", Value: 90_000_000, Origin: report.OriginRuntime},
		{Function: "regexp.onePassCopy", Value: 80_000_000, Origin: report.OriginStdlib},
	}
	if len(flat) < len(want) {
		t.Fatalf("flat rows = %d, want at least %d", len(flat), len(want))
	}
	for i, w := range want {
		if flat[i].Function != w.Function || flat[i].Origin != string(w.Origin) {
			t.Errorf("row %d = %s (%s), want %s (%s)", i, flat[i].Function, flat[i].Origin, w.Function, w.Origin)
		}
		// The share is the value over the 2,63 s total of the profile, as the flat% column of pprof (6.84% for the first row).
		if sh := report.FormatPercent("pt-BR", float64(w.Value)/2_630_000_000); flat[i].Share != sh {
			t.Errorf("row %d share = %q, want %q", i, flat[i].Share, sh)
		}
		if v := measured("pt-BR", report.Evidence{Value: float64(w.Value), Unit: "nanoseconds"}); flat[i].Value != v {
			t.Errorf("row %d value = %q, want %q (pprof gives %d ns)", i, flat[i].Value, v, w.Value)
		}
	}
}

// TestProfilesSection is §4: one subsection per profile with its type, unit and total, the mark "delta" when is_delta, a skipped
// profile with its reason and no table, and the empty flame graph placeholder of BE-F3-004.
func TestProfilesSection(t *testing.T) {
	r := fullReport(t)
	r.Profiles = []report.ProfileSummary{
		{Kind: report.KindCPU, SampleTypes: []report.SampleType{{Name: "cpu", Unit: "nanoseconds"}}, Totals: map[string]int64{"cpu": 2_000_000_000},
			TopFlat: []report.FuncStat{{Function: "example.com/app.Hot", Value: 1_500_000_000, Origin: report.OriginUser}}},
		{Kind: report.KindHeap, SampleTypes: []report.SampleType{{Name: "inuse_space", Unit: "bytes"}}, Totals: map[string]int64{"inuse_space": 1 << 20}, IsDelta: true},
	}
	r.Session.Steps = append(r.Session.Steps, report.Step{Kind: report.KindBlock, Skipped: "BlockRate nao configurado"})
	b := body(render(t, r, "pt-BR"))
	if n := strings.Count(b, `class="gs-profile"`); n != 2 {
		t.Errorf("profile subsections = %d, want 2", n)
	}
	for _, want := range []string{`data-kind="cpu"`, `data-kind="heap"`, "example.com/app.Hot", "1,5 s", `<span class="tag">delta</span>`, "BlockRate nao configurado"} {
		if !strings.Contains(b, want) {
			t.Errorf("profiles section lacks %q", want)
		}
	}
	if strings.Contains(b, `id="gs-p-block"`) {
		t.Error("a skipped profile has a table")
	}
	if !strings.Contains(b, `class="gs-flame" data-kind="heap"`) {
		t.Error("the flame placeholder of heap is missing")
	}
}

// TestLimitsSection is §5: the four limits of PRJ-04 §5, the warnings of the session, and the warm-up mark.
func TestLimitsSection(t *testing.T) {
	r := fullReport(t)
	r.Session.Warmup = true
	r.Warnings = []string{"aviso de teste"}
	b := body(render(t, r, "pt-BR"))
	for _, want := range []string{"OpenTelemetry", "processo", "goroutineleak", "versões do Go", "aquecimento", "aviso de teste"} {
		if !strings.Contains(b, want) {
			t.Errorf("limits section lacks %q", want)
		}
	}
	r.Session.Warmup = false
	r.Warnings = nil
	if b := body(render(t, r, "en-US")); strings.Contains(b, "Warm-up") || !strings.Contains(b, "No warnings.") {
		t.Error("the warm-up mark or the no-warning text is wrong in en-US")
	}
}

// TestAppendix is §6: the thresholds in use with the name, the value, the default, the unit, the domain and whether the value
// was changed; the silenced problems (none until F4); and the dependencies of the binary with module and version.
func TestAppendix(t *testing.T) {
	r := fullReport(t)
	r.Thresholds = map[string]float64{"html.max_html_bytes": 1 << 20}
	b := body(render(t, r, "pt-BR"))
	for _, want := range []string{"html.max_html_bytes", "1 MiB", "alterado", "[1, ∞]", "Nenhum. A supressão chega na F4.", "github.com/google/pprof", "v0.0.0-fixo"} {
		if !strings.Contains(b, want) {
			t.Errorf("appendix lacks %q", want)
		}
	}
	// With the default value the threshold is marked padrão.
	r.Thresholds = nil
	if b := body(render(t, r, "pt-BR")); !strings.Contains(b, "padrão") || strings.Contains(b, "alterado") {
		t.Error("a threshold at its default is not marked padrão")
	}
}

// TestAppendixNoBuildInfo is §6 without build information: the appendix says so instead of listing nothing.
func TestAppendixNoBuildInfo(t *testing.T) {
	old := readBuildInfo
	defer func() { readBuildInfo = old }()
	readBuildInfo = func() (*debug.BuildInfo, bool) { return nil, false }
	if b := body(render(t, fullReport(t), "pt-BR")); !strings.Contains(b, "Sem informação de build.") {
		t.Error("the appendix does not say that the build information is missing")
	}
}

// TestMaxBytes is R9: a page larger than the threshold is written again with the top tables cut to five rows, and the page says
// so. The rows are long names, because the top tables hold twenty rows at most (R5).
func TestMaxBytes(t *testing.T) {
	r := fullReport(t)
	long := strings.Repeat("x", 1000)
	r.Profiles = nil
	for range 3 {
		var flat []report.FuncStat
		for i := range 20 {
			flat = append(flat, report.FuncStat{Function: fmt.Sprintf("example.com/app.%s%02d", long, i), Value: int64(100 - i)})
		}
		r.Profiles = append(r.Profiles, report.ProfileSummary{Kind: report.KindCPU, SampleTypes: []report.SampleType{{Name: "cpu", Unit: "nanoseconds"}},
			Totals: map[string]int64{"cpu": 10_000}, TopFlat: flat, TopCum: flat})
	}
	r.Thresholds = map[string]float64{"html.max_html_bytes": 64 << 10}
	var buf strings.Builder
	if err := Render(&buf, r, Options{Lang: "pt-BR"}); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > 64<<10 {
		t.Errorf("page = %d bytes, want at most 64 KiB", buf.Len())
	}
	if !strings.Contains(buf.String(), "relatório reduzido") {
		t.Error("the reduced page does not say so")
	}
	if n := strings.Count(buf.String(), `<tr><td><code>example.com/app.`+long[:10]); n != 3*2*5 {
		t.Errorf("rows in the reduced page = %d, want %d (five per table, two tables, three profiles)", n, 3*2*5)
	}
}

// TestFailedPage is §6: a failed session shows its error and the profiles collected before the failure, and no card.
func TestFailedPage(t *testing.T) {
	r := fullReport(t)
	r.Session.Error = "perfil heap falhou"
	r.Findings = nil
	r.Profiles = []report.ProfileSummary{{Kind: report.KindCPU}}
	b := body(render(t, r, "pt-BR"))
	for _, want := range []string{"A sessão falhou", "perfil heap falhou", `id="gs-p-cpu"`} {
		if !strings.Contains(b, want) {
			t.Errorf("failed page lacks %q", want)
		}
	}
	if strings.Contains(b, `class="card gs-card"`) || strings.Contains(b, `id="gs-summary"`) {
		t.Error("a failed page shows cards or the summary")
	}
}

// TestRenderFailures is the failure of the render: a layout that does not execute is an error of Render, both for the first
// build and for the reduced one, and no partial page is written.
func TestRenderFailures(t *testing.T) {
	old := executeLayout
	defer func() { executeLayout = old }()
	executeLayout = func(io.Writer, any) error { return errors.New("layout") }
	var buf bytes.Buffer
	if err := Render(&buf, fullReport(t), Options{}); err == nil || buf.Len() != 0 {
		t.Errorf("first build failure: err = %v, %d bytes written", err, buf.Len())
	}
	calls := 0
	executeLayout = func(w io.Writer, d any) error {
		calls++
		if calls == 2 {
			return errors.New("reduced")
		}
		return old(w, d)
	}
	r := fullReport(t)
	r.Thresholds = map[string]float64{"html.max_html_bytes": 1000}
	buf.Reset()
	if err := Render(&buf, r, Options{}); err == nil || buf.Len() != 0 {
		t.Errorf("reduced build failure: err = %v, %d bytes written", err, buf.Len())
	}
}

// TestLimitRows keeps the first cutRows rows of a table and leaves a shorter one as it is.
func TestLimitRows(t *testing.T) {
	short := []TopRow{{Function: "a"}, {Function: "b"}}
	if got := limitRows(short); len(got) != 2 {
		t.Errorf("limitRows of 2 rows = %d", len(got))
	}
	long := make([]TopRow, 9)
	if got := limitRows(long); len(got) != cutRows {
		t.Errorf("limitRows of 9 rows = %d, want %d", len(got), cutRows)
	}
}

// TestSuppressedCodes is §6: the problems silenced by a rule are listed in the appendix by their code.
func TestSuppressedCodes(t *testing.T) {
	r := fullReport(t)
	r.Suppressed = []report.Finding{{Code: "cpu.hot_flat_share"}}
	if b := body(render(t, r, "pt-BR")); !strings.Contains(b, "<code>cpu.hot_flat_share</code>") {
		t.Error("the silenced problem is not listed in the appendix")
	}
}

// TestAppendixListsSuppressed (BE-F4-002): the appendix lists the code, the function, the justification and the rule of each silenced
// problem, and the justification is escaped like the other text of the page.
func TestAppendixListsSuppressed(t *testing.T) {
	r := fullReport(t)
	r.Suppressed = []report.Finding{{Code: "mem.alloc_churn", Location: report.Location{Function: "cache.Fill"},
		SuppressReason: "cache <aquecido>", SuppressRule: "regra 1: mem.alloc_churn cache."}}
	b := body(render(t, r, "pt-BR"))
	for _, want := range []string{"<code>mem.alloc_churn</code>", "cache.Fill", "cache &lt;aquecido&gt;", "regra 1: mem.alloc_churn cache."} {
		if !strings.Contains(b, want) {
			t.Errorf("appendix lacks %q", want)
		}
	}
}
