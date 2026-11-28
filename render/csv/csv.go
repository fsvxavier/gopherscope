// File csv.go is the CSV exporter of RFC-0011 §5 R2, R3 and R8 (ADR-0010): one row per Finding in the columns of DER-02 §5, UTF-8 with
// a byte order mark, written as it goes so that the whole file is never held in memory, and the top table of one profile.

package csv

import (
	"context"
	stdcsv "encoding/csv"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/fsvxavier/gopherscope/report"
)

// bom is the UTF-8 byte order mark that lets Excel read the accents (RFC-0011 R2).
const bom = "\xEF\xBB\xBF"

// flushEvery is how many rows are written between two flushes; the context is checked at the same points (R8).
const flushEvery = 256

// topRows is how many functions a top table lists (RFC-0010 §5 R5).
const topRows = 20

// Columns is the header of the findings CSV, in the order and with the names of DER-02 §5. Both are a contract (ADR-0010): a new
// column is a new schema, not an edit here.
var Columns = [18]string{
	"session_id", "service", "finished_at", "code", "subtype", "severity", "confidence", "function", "file", "line",
	"attribution", "profile", "metric", "value", "unit", "threshold", "title", "fix",
}

// topColumns is the header of the top table of one profile (RFC-0011 §5 R2).
var topColumns = [6]string{"function", "flat", "flat_pct", "cum", "cum_pct", "origin"}

// exporter is the CSV format of report.Exporter.
type exporter struct{}

// New returns the CSV exporter, which the HTTP layer serves as report.csv (RFC-0011 §4.1).
func New() report.Exporter { return exporter{} }

// Format returns "csv", which is the extension of the route.
func (exporter) Format() string { return "csv" }

// ContentType returns the media type of the file, with its charset.
func (exporter) ContentType() string { return "text/csv; charset=utf-8" }

// Export writes the BOM, the header and one row per finding of r to w, in the order of r.Findings. With opts.Lang set, title and
// fix are the texts of that language, rendered from a copy of r, so the report of the caller is not changed (RFC-0015 §3.1).
// It stops with the error of ctx when the context is done.
func (exporter) Export(ctx context.Context, w io.Writer, r *report.Report, opts report.ExportOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.Lang != "" {
		r = localized(r, opts.Lang)
	}
	if _, err := io.WriteString(w, bom); err != nil {
		return err
	}
	cw := stdcsv.NewWriter(w)
	if err := cw.Write(Columns[:]); err != nil {
		return err
	}
	for i := range r.Findings {
		if i%flushEvery == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			cw.Flush()
			if err := cw.Error(); err != nil {
				return err
			}
		}
		if err := cw.Write(row(r, &r.Findings[i])); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteTop writes the top table of ps as CSV: the first functions by their own value (RFC-0011 §5 R2, RFC-0010 §5 R5), with the BOM
// and the header function, flat, flat_pct, cum, cum_pct and origin. The percentages are of the total of the default sample type,
// with two decimals. A function that is not in the cumulative table leaves its cum cells empty.
func WriteTop(w io.Writer, ps report.ProfileSummary) error {
	if _, err := io.WriteString(w, bom); err != nil {
		return err
	}
	cw := stdcsv.NewWriter(w)
	if err := cw.Write(topColumns[:]); err != nil {
		return err
	}
	total := sampleTotal(ps)
	cum := make(map[string]report.FuncStat, len(ps.TopCum))
	for _, c := range ps.TopCum {
		if _, ok := cum[c.Function]; !ok {
			cum[c.Function] = c
		}
	}
	for _, f := range ps.TopFlat[:min(len(ps.TopFlat), topRows)] {
		cumValue, cumPct := "", ""
		if c, ok := cum[f.Function]; ok {
			cumValue, cumPct = strconv.FormatInt(c.Value, 10), pct(c.Value, total)
		}
		cells := []string{
			safeCell(f.Function),
			strconv.FormatInt(f.Value, 10),
			pct(f.Value, total),
			cumValue,
			cumPct,
			safeCell(string(f.Origin)),
		}
		if err := cw.Write(cells); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// row returns the cells of f in the order of Columns. The text cells go through safeCell (R3); the numbers are written by num and
// never carry text from the profile.
func row(r *report.Report, f *report.Finding) []string {
	var metric, value, unit, threshold string
	if len(f.Evidence) > 0 {
		e := f.Evidence[0]
		metric, value, unit, threshold = safeCell(e.Metric), num(e.Value), safeCell(e.Unit), num(e.Threshold)
	}
	return []string{
		safeCell(r.Session.ID),
		safeCell(r.Session.Service),
		r.Session.FinishedAt.UTC().Format(time.RFC3339),
		safeCell(f.Code),
		safeCell(f.Subtype),
		safeCell(string(f.Severity)),
		safeCell(string(f.Confidence)),
		safeCell(f.Location.Function),
		safeCell(f.Location.File),
		strconv.Itoa(f.Location.Line),
		safeCell(string(f.Attribution)),
		safeCell(f.Profile),
		metric,
		value,
		unit,
		threshold,
		safeCell(f.Title),
		safeCell(f.Fix),
	}
}

// safeCell puts an apostrophe in front of a text cell that a spreadsheet would read as a formula: its first character, after any blank
// or control character, is one of = + - @ (RFC-0011 R3, PRJ-07 §4). The blanks are skipped only to decide; the cell keeps its
// content otherwise, so "a=b" is written as it is.
func safeCell(s string) string {
	t := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
	if t != "" && strings.IndexByte("=+-@", t[0]) >= 0 {
		return "'" + s
	}
	return s
}

// num writes a measured number without exponent, as strconv gives it with the shortest exact form. A value that is not finite
// is an empty cell, since "+Inf" would be read as a formula.
func num(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// pct returns v as a percentage of total with two decimals; a total that is not positive gives "0.00".
func pct(v, total int64) string {
	if total <= 0 {
		return "0.00"
	}
	return strconv.FormatFloat(100*float64(v)/float64(total), 'f', 2, 64)
}

// sampleTotal returns the total of the default sample type of ps, which is the last one (the analysis ranks by it).
func sampleTotal(ps report.ProfileSummary) int64 {
	if len(ps.SampleTypes) == 0 {
		return 0
	}
	def := ps.SampleTypes[len(ps.SampleTypes)-1]
	if t, ok := ps.Totals[def.Name]; ok {
		return t
	}
	return ps.Totals[def.Name+"/"+def.Unit]
}

// localized returns a copy of r whose findings carry the texts of lang: the texts are cleared and rendered again, as the page does
// (RFC-0015 §4.1). r itself is not changed, so the report kept by the Scope keeps its own texts.
func localized(r *report.Report, lang string) *report.Report {
	c := *r
	c.Findings = cleared(r.Findings)
	c.Suppressed = cleared(r.Suppressed)
	c.Warnings = slices.Clone(r.Warnings)
	c.Localize(lang)
	return &c
}

// cleared returns a copy of fs whose title, why, fix and runbook are empty, so that Localize fills them again.
func cleared(fs []report.Finding) []report.Finding {
	out := slices.Clone(fs)
	for i := range out {
		out[i].Title, out[i].Why, out[i].Fix, out[i].Runbook = "", "", "", ""
	}
	return out
}
