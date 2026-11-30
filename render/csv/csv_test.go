// File csv_test.go tests the CSV exporter against RFC-0011 §9 T1, T2 and T6 and against the contract of DER-02 §5.

package csv

import (
	"bytes"
	"context"
	stdcsv "encoding/csv"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// contractColumns is DER-02 §5 written out: the header must match it exactly.
var contractColumns = []string{
	"session_id", "service", "finished_at", "code", "subtype", "severity", "confidence", "function", "file", "line",
	"attribution", "profile", "metric", "value", "unit", "threshold", "title", "fix",
}

// session is a report header with a fixed end, so the finished_at cell is known.
func session() report.Session {
	return report.Session{ID: "s-1", Service: "pay", FinishedAt: time.Date(2026, 11, 23, 10, 20, 30, 0, time.UTC)}
}

// export runs Export on r with ctx and returns the bytes written.
func export(t *testing.T, r *report.Report, lang string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := New().Export(context.Background(), &buf, r, report.ExportOptions{Lang: lang}); err != nil {
		t.Fatalf("Export: %v", err)
	}
	return buf.Bytes()
}

// rows reads the output back with encoding/csv, after the BOM (T1).
func rows(t *testing.T, out []byte) [][]string {
	t.Helper()
	got, err := stdcsv.NewReader(bytes.NewReader(bytes.TrimPrefix(out, []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil {
		t.Fatalf("encoding/csv cannot read the output: %v", err)
	}
	return got
}

// one returns a report with one finding whose function, file and fix are f, text-free otherwise.
func one(f report.Finding) *report.Report {
	return &report.Report{Session: session(), Findings: []report.Finding{f}}
}

// TestColumnsContract: the header is the list of DER-02 §5, in that order.
func TestColumnsContract(t *testing.T) {
	got := rows(t, export(t, &report.Report{Session: session()}, ""))
	if len(got) != 1 {
		t.Fatalf("rows = %d, want 1 (the header)", len(got))
	}
	if strings.Join(got[0], ",") != strings.Join(contractColumns, ",") {
		t.Errorf("header = %v\nwant %v", got[0], contractColumns)
	}
	if len(Columns) != len(contractColumns) {
		t.Fatalf("Columns has %d entries, want %d", len(Columns), len(contractColumns))
	}
	for i := range Columns {
		if Columns[i] != contractColumns[i] {
			t.Errorf("Columns[%d] = %q, want %q", i, Columns[i], contractColumns[i])
		}
	}
}

// TestRoundTrip (T1): fields with a comma, quotes, a line break and "ação" come back equal, one row per finding, in order.
func TestRoundTrip(t *testing.T) {
	tricky := "a, \"b\"\nação"
	r := &report.Report{Session: session(), Findings: []report.Finding{
		{Code: "cpu.hot_path", Title: tricky, Fix: "primeiro"},
		{Code: "cpu.busy_loop", Title: "segundo, ok", Fix: tricky},
	}}
	got := rows(t, export(t, r, ""))
	if len(got) != 3 {
		t.Fatalf("rows = %d, want 3 (header and two findings)", len(got))
	}
	if got[1][16] != tricky || got[1][17] != "primeiro" {
		t.Errorf("row 1 title/fix = %q/%q", got[1][16], got[1][17])
	}
	if got[2][3] != "cpu.busy_loop" || got[2][16] != "segundo, ok" || got[2][17] != tricky {
		t.Errorf("row 2 = %v", got[2])
	}
}

// TestBOM: the output starts with the UTF-8 byte order mark, so Excel reads the accents (RFC-0011 R2).
func TestBOM(t *testing.T) {
	out := export(t, &report.Report{Session: session()}, "")
	if !bytes.HasPrefix(out, []byte{0xEF, 0xBB, 0xBF}) {
		t.Errorf("first bytes = % x, want EF BB BF", out[:min(3, len(out))])
	}
}

// TestFirstEvidence: metric, value, unit and threshold come from the first evidence; without evidence the four cells are empty.
func TestFirstEvidence(t *testing.T) {
	f := report.Finding{Code: "cpu.hot_path", Evidence: []report.Evidence{
		{Metric: "flat_share", Value: 0.5, Unit: "ratio", Threshold: 0.3},
		{Metric: "other", Value: 9, Unit: "count", Threshold: 1},
	}}
	got := rows(t, export(t, one(f), ""))[1]
	if want := []string{"flat_share", "0.5", "ratio", "0.3"}; !equal(got[12:16], want) {
		t.Errorf("evidence cells = %v, want %v", got[12:16], want)
	}
	empty := rows(t, export(t, one(report.Finding{Code: "cpu.hot_path"}), ""))[1]
	if !equal(empty[12:16], []string{"", "", "", ""}) {
		t.Errorf("cells without evidence = %v, want four empty", empty[12:16])
	}
}

// TestFormulaInjection (T2, R3): a text cell that starts with = + - @ or with a blank and then one of them gets an apostrophe.
func TestFormulaInjection(t *testing.T) {
	cases := map[string]string{
		"=cmd|' /C calc'!A0": "'=cmd|' /C calc'!A0",
		"+1":                 "'+1",
		"-1":                 "'-1",
		"@SUM(A1)":           "'@SUM(A1)",
		"\t=1":               "'\t=1",
		"\r=1":               "'\r=1",
		" =1":                "' =1",
		"a=b":                "a=b",
		"":                   "",
	}
	for in, want := range cases {
		if got := safeCell(in); got != want {
			t.Errorf("safeCell(%q) = %q, want %q", in, got, want)
		}
	}
	// The same guard reaches the file and the fix cells of the output.
	f := report.Finding{Code: "cpu.hot_path", Fix: "=1+1", Location: report.Location{Function: "=cmd", File: "+x.go"}}
	got := rows(t, export(t, one(f), ""))[1]
	if got[7] != "'=cmd" || got[8] != "'+x.go" || got[17] != "'=1+1" {
		t.Errorf("function/file/fix = %q/%q/%q", got[7], got[8], got[17])
	}
}

// TestNegativeNumberKept: a negative number in value is a number, so it keeps its sign and gets no apostrophe.
func TestNegativeNumberKept(t *testing.T) {
	f := report.Finding{Code: "cpu.hot_path", Evidence: []report.Evidence{{Metric: "m", Value: -3.5, Unit: "count", Threshold: -1}}}
	got := rows(t, export(t, one(f), ""))[1]
	if got[13] != "-3.5" || got[15] != "-1" {
		t.Errorf("value/threshold = %q/%q, want -3.5/-1", got[13], got[15])
	}
}

// TestEmptyReport (T6): no finding gives the BOM and the header, and encoding/csv reads one row.
func TestEmptyReport(t *testing.T) {
	out := export(t, &report.Report{Session: session()}, "")
	if got := rows(t, out); len(got) != 1 {
		t.Errorf("rows = %d, want 1", len(got))
	}
}

// TestLang: with Lang "en-US" the title is the English text of the catalog, as RenderText gives it.
func TestLang(t *testing.T) {
	f := report.Finding{Code: "cpu.busy_loop", Severity: report.SeverityHigh, Evidence: []report.Evidence{
		{Metric: "flat_share", Value: 0.5, Unit: "ratio", Threshold: 0.3},
	}}
	want, err := report.RenderText(f, "en-US")
	if err != nil {
		t.Fatalf("RenderText: %v", err)
	}
	got := rows(t, export(t, one(f), "en-US"))[1]
	if got[16] != want.Title {
		t.Errorf("title = %q, want %q", got[16], want.Title)
	}
	if !strings.HasPrefix(got[17], want.Fix) {
		t.Errorf("fix = %q does not start with the English text %q", got[17], want.Fix)
	}
}

// countWriter counts the calls to Write.
type countWriter struct {
	calls int
	bytes int
}

// Write implements io.Writer and counts the call.
func (c *countWriter) Write(p []byte) (int, error) {
	c.calls++
	c.bytes += len(p)
	return len(p), nil
}

// bigReport returns a report with n findings of the same code.
func bigReport(n int) *report.Report {
	fs := make([]report.Finding, n)
	for i := range fs {
		fs[i] = report.Finding{Code: "cpu.hot_path", Severity: report.SeverityMedium, Profile: "cpu",
			Location: report.Location{Function: "main.f", File: "main.go", Line: i}}
	}
	return &report.Report{Session: session(), Findings: fs}
}

// TestStreams (R8): the output is written in parts, not in one call, and the allocations per row do not grow with the total.
func TestStreams(t *testing.T) {
	cw := &countWriter{}
	if err := New().Export(context.Background(), cw, bigReport(10000), report.ExportOptions{}); err != nil {
		t.Fatalf("Export: %v", err)
	}
	if cw.calls < 10000/flushEvery {
		t.Errorf("Write calls = %d for 10000 findings, want at least %d (a flush every %d rows)", cw.calls, 10000/flushEvery, flushEvery)
	}
	exp := New()
	small := bigReport(100)
	big := bigReport(10000)
	a := testing.AllocsPerRun(3, func() { _ = exp.Export(context.Background(), io.Discard, small, report.ExportOptions{}) })
	b := testing.AllocsPerRun(3, func() { _ = exp.Export(context.Background(), io.Discard, big, report.ExportOptions{}) })
	perRow := (b - a) / float64(10000-100)
	if perRow > 10 {
		t.Errorf("allocations per row = %.1f, want at most 10 (the total must not change the cost of a row)", perRow)
	}
}

// TestWriteTop: the top table of a profile has the six columns, one row per top_flat entry (at most 20), and a malicious
// function name is neutralized.
func TestWriteTop(t *testing.T) {
	var fs []report.FuncStat
	for i := range 20 {
		fs = append(fs, report.FuncStat{Function: "pkg.F" + string(rune('a'+i)), Value: int64(100 - i), Origin: report.OriginUser})
	}
	fs[0].Function = "=HYPERLINK(\"x\")"
	ps := report.ProfileSummary{
		Kind:        report.KindCPU,
		SampleTypes: []report.SampleType{{Name: "cpu", Unit: "nanoseconds"}},
		Totals:      map[string]int64{"cpu": 1000},
		TopFlat:     fs,
		TopCum:      []report.FuncStat{{Function: fs[1].Function, Value: 300}},
	}
	var buf bytes.Buffer
	if err := WriteTop(&buf, ps); err != nil {
		t.Fatalf("WriteTop: %v", err)
	}
	got := rows(t, buf.Bytes())
	if len(got) != 21 {
		t.Fatalf("rows = %d, want 21 (header and 20 functions)", len(got))
	}
	if strings.Join(got[0], ",") != "function,flat,flat_pct,cum,cum_pct,origin" {
		t.Errorf("header = %v", got[0])
	}
	for i, r := range got {
		if len(r) != 6 {
			t.Errorf("row %d has %d cells, want 6", i, len(r))
		}
	}
	if got[1][0] != "'=HYPERLINK(\"x\")" || got[1][1] != "100" || got[1][2] != "10.00" || got[1][5] != "user" {
		t.Errorf("first row = %v", got[1])
	}
	if got[2][3] != "300" || got[2][4] != "30.00" {
		t.Errorf("cum cells of a function in top_cum = %v", got[2])
	}
	if got[3][3] != "" || got[3][4] != "" {
		t.Errorf("cum cells of a function not in top_cum = %v, want empty", got[3])
	}
}

// TestCtxCanceled: a context canceled before or during the export makes Export return its error.
func TestCtxCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := New().Export(ctx, io.Discard, bigReport(10), report.ExportOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Export with a canceled context = %v, want context.Canceled", err)
	}
}

// TestFormatAndType: the exporter is registered as "csv" with the media type of RFC-0011 R2.
func TestFormatAndType(t *testing.T) {
	e := New()
	if e.Format() != "csv" || e.ContentType() != "text/csv; charset=utf-8" {
		t.Errorf("Format/ContentType = %q/%q", e.Format(), e.ContentType())
	}
}

// equal reports whether two slices hold the same strings.
func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// failWriter accepts left bytes and then fails, so that each error branch of the writers runs.
type failWriter struct{ left int }

// Write implements io.Writer: it takes at most the bytes left, and fails with the bytes it took short.
func (f *failWriter) Write(p []byte) (int, error) {
	if len(p) > f.left {
		n := f.left
		f.left = 0
		return n, errors.New("disk full")
	}
	f.left -= len(p)
	return len(p), nil
}

// TestWriteErrors: a writer that fails at any point makes Export and WriteTop return the error (the BOM, the header, a flush in
// the middle of the rows and the last flush are all covered by the points of the sweep).
func TestWriteErrors(t *testing.T) {
	r := bigReport(600)
	full := export(t, r, "")
	for k := 0; k < 60; k++ {
		n := k * len(full) / 60
		if err := New().Export(context.Background(), &failWriter{left: n}, r, report.ExportOptions{}); err == nil {
			t.Errorf("Export with a writer that fails after %d of %d bytes: no error", n, len(full))
		}
	}
	ps := report.ProfileSummary{TopFlat: []report.FuncStat{{Function: "f", Value: 1}}}
	var buf bytes.Buffer
	if err := WriteTop(&buf, ps); err != nil {
		t.Fatalf("WriteTop: %v", err)
	}
	for n := 0; n < buf.Len(); n++ {
		if err := WriteTop(&failWriter{left: n}, ps); err == nil {
			t.Errorf("WriteTop with a writer that fails after %d bytes: no error", n)
		}
	}
}

// TestNonFiniteValue: a value that is not finite is an empty cell, so "+Inf" never reaches a spreadsheet as a formula.
func TestNonFiniteValue(t *testing.T) {
	f := report.Finding{Code: "cpu.hot_path", Evidence: []report.Evidence{{Metric: "m", Value: math.Inf(1), Unit: "count", Threshold: math.NaN()}}}
	got := rows(t, export(t, one(f), ""))[1]
	if got[13] != "" || got[15] != "" {
		t.Errorf("value/threshold = %q/%q, want empty cells", got[13], got[15])
	}
}

// TestWriteTopTotals: the total is the last sample type, read by name or by name and unit; without a sample type or a total the
// percentage is "0.00".
func TestWriteTopTotals(t *testing.T) {
	flat := []report.FuncStat{{Function: "f", Value: 50, Origin: report.OriginUser}}
	cases := map[string]report.ProfileSummary{
		"by name":          {SampleTypes: []report.SampleType{{Name: "a", Unit: "u"}, {Name: "cpu", Unit: "nanoseconds"}}, Totals: map[string]int64{"cpu": 200}, TopFlat: flat},
		"by name and unit": {SampleTypes: []report.SampleType{{Name: "cpu", Unit: "nanoseconds"}}, Totals: map[string]int64{"cpu/nanoseconds": 200}, TopFlat: flat},
		"no sample type":   {TopFlat: flat},
		"no total":         {SampleTypes: []report.SampleType{{Name: "cpu", Unit: "nanoseconds"}}, TopFlat: flat},
	}
	want := map[string]string{"by name": "25.00", "by name and unit": "25.00", "no sample type": "0.00", "no total": "0.00"}
	for name, ps := range cases {
		var buf bytes.Buffer
		if err := WriteTop(&buf, ps); err != nil {
			t.Fatalf("%s: WriteTop: %v", name, err)
		}
		if got := rows(t, buf.Bytes())[1][2]; got != want[name] {
			t.Errorf("%s: flat_pct = %q, want %q", name, got, want[name])
		}
	}
}

// cancelWriter cancels the context on its first write, so the cancellation lands between the BOM and the rows.
type cancelWriter struct {
	cancel context.CancelFunc
	done   bool
}

// Write implements io.Writer: it cancels once and keeps the bytes.
func (c *cancelWriter) Write(p []byte) (int, error) {
	if !c.done {
		c.done = true
		c.cancel()
	}
	return len(p), nil
}

// TestCancelMidStream: a context canceled while the rows are written stops Export at the next check, with the context error.
func TestCancelMidStream(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := New().Export(ctx, &cancelWriter{cancel: cancel}, bigReport(600), report.ExportOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Export canceled mid-stream = %v, want context.Canceled", err)
	}
}
