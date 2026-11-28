// File docx.go is the DOCX exporter of RFC-0011 §5 R4, R6 and R8 (ADR-0010): a ZIP package of the parts of parts.go, built with the
// standard library only, whose document has a title, the internal-use notice, a summary, one block per finding and the top table of
// each profile.

package docx

import (
	"archive/zip"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// catalogFS holds the labels and the notice of each language, one JSON file per language.
//
//go:embed i18n/*.json
var catalogFS embed.FS

// fixedTime is the modification time of every entry of the ZIP, so the same report always gives the same bytes (RFC-0011 T3, R8).
var fixedTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// topRows is how many functions a top table lists (RFC-0010 §5 R5).
const topRows = 20

// severities is the order of the summary, from the most severe (ADR-0010 keeps the output stable: the maps are not ranged).
var severities = []string{"critical", "high", "medium", "low", "info"}

// part is one file of the package.
type part struct{ name, body string }

// exporter is the DOCX format of report.Exporter.
type exporter struct{}

// New returns the DOCX exporter, which the HTTP layer serves as report.docx (RFC-0011 §4.1).
func New() report.Exporter { return exporter{} }

// Format returns "docx", which is the extension of the route.
func (exporter) Format() string { return "docx" }

// ContentType returns the media type of a WordprocessingML document (RFC-0011 §5 R4).
func (exporter) ContentType() string {
	return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
}

// Export writes the package of r to w in one write, after building it in memory (R4, R8: the format needs the whole package to be
// valid). With opts.Lang set, the texts of the findings and the labels are of that language, rendered from a copy of r, so the report
// of the caller is not changed (RFC-0015 §3.1). An unknown language falls back to pt-BR. It stops with the error of ctx when the
// context is done, before any byte is written.
func (exporter) Export(ctx context.Context, w io.Writer, r *report.Report, opts report.ExportOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lang := resolve(opts.Lang)
	if opts.Lang != "" {
		r = localized(r, opts.Lang)
	}
	doc, err := document(r, lang)
	if err != nil {
		return err
	}
	parts := []part{
		{"[Content_Types].xml", contentTypesXML},
		{"_rels/.rels", relsXML},
		{"word/_rels/document.xml.rels", documentRelsXML},
		{"word/document.xml", doc},
		{"word/styles.xml", stylesXML},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range parts {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: fixedTime})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, p.body); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	_, err = w.Write(buf.Bytes())
	return err
}

// document returns word/document.xml of r in lang: the title, the notice, the summary, the findings and the top tables (RFC-0011 §9
// T3, R6).
func document(r *report.Report, lang string) (string, error) {
	c := catalog(lang)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	b.WriteString(para("Title", c["report"]+": "+r.Session.Service))
	b.WriteString(para("", c["service"]+": "+r.Session.Service+" · "+c["date"]+": "+sessionDate(r.Session.FinishedAt)))
	b.WriteString(para("", c["notice"]))
	b.WriteString(para("Heading1", c["summary"]))
	b.WriteString(para("", c["counts"]))
	for _, s := range severities {
		b.WriteString(para("", c["severity."+s]+": "+strconv.FormatInt(r.Summary.Counts[s], 10)))
	}
	b.WriteString(para("Heading1", c["findings"]))
	if len(r.Findings) == 0 {
		b.WriteString(para("", c["empty"]))
	}
	for i := range r.Findings {
		f := &r.Findings[i]
		if err := finding(&b, c, lang, f); err != nil {
			return "", err
		}
	}
	b.WriteString(para("Heading1", c["profiles"]))
	if len(r.Profiles) == 0 {
		b.WriteString(para("", c["profiles_none"]))
	}
	for _, ps := range r.Profiles {
		b.WriteString(para("Heading2", string(ps.Kind)))
		if len(ps.TopFlat) == 0 {
			b.WriteString(para("", c["no_table"]))
			continue
		}
		b.WriteString(table([]string{c["function"], c["own"], c["own_pct"], c["cum"], c["cum_pct"], c["origin"]}, topRowsOf(lang, ps)))
		b.WriteString(para("", "")) // a paragraph after each table: Word always keeps one, and two tables in a row would merge into one
	}
	b.WriteString(`</w:body></w:document>`)
	return b.String(), nil
}

// finding writes the block of one problem: title, code, severity, confidence, function, file and line, evidence, why, fix and stack.
// It fails when an evidence value has no format in lang.
func finding(b *strings.Builder, c map[string]string, lang string, f *report.Finding) error {
	b.WriteString(para("Heading2", f.Title))
	b.WriteString(para("", c["code"]+": "+f.Code))
	b.WriteString(para("", c["severity"]+": "+c["severity."+string(f.Severity)]+" · "+c["confidence"]+": "+c["confidence."+string(f.Confidence)]))
	b.WriteString(para("", c["function"]+": "+f.Location.Function))
	b.WriteString(para("", c["location"]+": "+f.Location.File+":"+strconv.Itoa(f.Location.Line)))
	for _, e := range f.Evidence {
		v, err := report.FormatValue(lang, e)
		if err != nil {
			return err
		}
		th := e
		th.Value = e.Threshold
		t, err := report.FormatValue(lang, th)
		if err != nil {
			return err
		}
		b.WriteString(para("", c["evidence"]+": "+e.Metric+" = "+v+" · "+c["threshold"]+": "+t))
	}
	b.WriteString(para("", c["why"]+": "+f.Why))
	b.WriteString(para("", c["fix"]+": "+f.Fix))
	if len(f.Stack) > 0 {
		b.WriteString(para("Heading3", c["stack"]))
		for _, fr := range f.Stack {
			b.WriteString(para("Code", fmt.Sprintf("%s  %s:%d", fr.Function, fr.File, fr.Line)))
		}
	}
	return nil
}

// topRowsOf returns the rows of the top table of ps in lang, as the page shows them (render/html/top.go): the first functions by their
// own value, each value in human units of the default sample type and each share by report.FormatPercent. A function that is not in
// TopCum leaves its cumulative cells empty (RFC-0011 §5 R2, RFC-0010 §5 R5).
func topRowsOf(lang string, ps report.ProfileSummary) [][]string {
	unit, total := defaultUnit(ps), sampleTotal(ps)
	cum := make(map[string]report.FuncStat, len(ps.TopCum))
	for _, x := range ps.TopCum {
		if _, ok := cum[x.Function]; !ok {
			cum[x.Function] = x
		}
	}
	rows := make([][]string, 0, topRows)
	for _, f := range ps.TopFlat[:min(len(ps.TopFlat), topRows)] {
		own, ownPct := measuredShare(lang, unit, f.Value, total)
		cv, cp := "", ""
		if x, ok := cum[f.Function]; ok {
			cv, cp = measuredShare(lang, unit, x.Value, total)
		}
		rows = append(rows, []string{f.Function, own, ownPct, cv, cp, string(f.Origin)})
	}
	return rows
}

// measuredShare returns v in human units of unit and its share of total in lang. A total that is not positive gives a share of zero,
// and a value without a text format in unit is written raw.
func measuredShare(lang, unit string, v, total int64) (string, string) {
	share := 0.0
	if total > 0 {
		share = float64(v) / float64(total)
	}
	return measured(lang, report.Evidence{Value: float64(v), Unit: unit}), report.FormatPercent(lang, share)
}

// measured formats e in lang, or writes its value raw with its unit when the unit has no text format.
func measured(lang string, e report.Evidence) string {
	if s, err := report.FormatValue(lang, e); err == nil {
		return s
	}
	return strconv.FormatFloat(e.Value, 'g', -1, 64) + " " + e.Unit
}

// defaultUnit returns the unit of the default sample type of ps, which is the last one, or "" without sample types.
func defaultUnit(ps report.ProfileSummary) string {
	if len(ps.SampleTypes) == 0 {
		return ""
	}
	return ps.SampleTypes[len(ps.SampleTypes)-1].Unit
}

// sessionDate returns the end of the session in UTC, ISO-like; a session without an end time shows a dash, not the zero time.
func sessionDate(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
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

// resolve returns lang when the package has its labels, and pt-BR otherwise.
func resolve(lang string) string {
	if slices.Contains([]string{"pt-BR", "en-US", "es-ES"}, lang) {
		return lang
	}
	return "pt-BR"
}

// catalog returns the labels and the notice of lang. The files are embedded and their keys are checked by the tests, so a parse
// failure cannot happen at run time.
func catalog(lang string) map[string]string {
	src, _ := catalogFS.ReadFile("i18n/" + resolve(lang) + ".json")
	c := map[string]string{}
	_ = json.Unmarshal(src, &c)
	return c
}

// localized returns a copy of r whose findings carry the texts of lang: the texts are cleared and rendered again, as the page does
// (RFC-0015 §4.1). r itself is not changed.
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
