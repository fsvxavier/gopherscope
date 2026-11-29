// File render.go builds the HTML report page of RFC-0010 from a Report: Render fills the view of each section and the
// templates of templates/ write it with html/template, which escapes every value that comes from the profile (§7).
// The texts of the problems come from the humanized catalog of report (RFC-0015); the numbers follow §5 R3.

package html

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"math"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// maxExemplars is how many exemplars a card shows; the rest stay in the JSON (RFC-0014 §5 R12).
const maxExemplars = 5

// defaultMaxBytes is the size a page may not pass when the Report carries no threshold of it (RFC-0010 §5 R9): 5 MiB.
const defaultMaxBytes = 5 << 20

// readBuildInfo is debug.ReadBuildInfo; a variable so that the tests can stub the dependencies of the binary.
var readBuildInfo = debug.ReadBuildInfo

// init declares the threshold of the page size (ADR-0013 §1), so the appendix lists it and a session can change it.
func init() {
	detector.DeclareThreshold("html.max_html_bytes", defaultMaxBytes, "bytes", detector.Domain{Min: 1, Max: math.Inf(1)})
}

// Options are the choices of Render.
type Options struct {
	// Lang is the language of the page: "pt-BR" (the default), "en-US" or "es-ES". Any other value falls back to pt-BR.
	Lang string
	// BasePath is the public prefix the page is served under. The export links do not carry it: they are relative to the
	// page, and the page sits under the prefix already (RFC-0010 §10.1, BE-F2-004 review A1).
	BasePath string
	// Formats lists the export extensions the page links to, besides json, which is always served. A format with no
	// registered exporter is not listed here, so nil gives json alone.
	Formats []string
	// Compare is the reference session of RFC-0010 R8: the page marks each finding as new, worse or better against it, and
	// lists the problems it resolved. nil gives the page with no comparison.
	Compare *report.Report
}

// Langs returns the languages the page is written in, the default first. It is report.Langs, the one list (ADR-0025).
func Langs() []string { return report.Langs() }

// T returns the page text of key in lang. An unknown key returns the key itself.
func T(lang, key string) string {
	if v, ok := catalogs[resolve(lang)][key]; ok {
		return v
	}
	return key
}

// catalogs holds the page texts of both languages, read from the embedded files once at init. A file that does not
// parse is a defect of the build, so loadCatalogs panics; TestCatalogsEqual parses the same files.
var catalogs = loadCatalogs()

// loadCatalogs reads the catalog of every language in Langs.
func loadCatalogs() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, lang := range Langs() {
		m := map[string]string{}
		data, err := i18nFS.ReadFile("i18n/" + lang + ".json")
		if err == nil {
			err = json.Unmarshal(data, &m)
		}
		if err != nil {
			panic(fmt.Errorf("html: catalog %s: %w", lang, err))
		}
		out[lang] = m
	}
	return out
}

// pageTemplates parses the embedded templates at init, with the static functions in place. A template that does not parse
// is a defect of the build, as for catalogs.
var pageTemplates = template.Must(template.New("page").Funcs(staticFuncs()).Funcs(template.FuncMap{"num": formatNum}).ParseFS(templatesFS, "templates/*.tmpl"))

// Render writes the HTML page of r to w. The Report is not changed: the texts of the problems are filled in a copy, in the
// language of the page. The page is built in memory first. When it is larger than the threshold html.max_html_bytes (RFC-0010
// §5 R9), it is built again with the top tables cut to cutRows rows and a warning that says so, and that page is written.
// It returns an error when the page cannot be built or written.
func Render(w io.Writer, r *report.Report, opts Options) error {
	lang := resolve(opts.Lang)
	page, err := build(lang, r, opts, false)
	if err != nil {
		return err
	}
	if int64(len(page)) > maxBytes(r) {
		if page, err = build(lang, r, opts, true); err != nil {
			return err
		}
	}
	_, err = w.Write(page)
	return err
}

// build renders the layout of r in lang into memory. cut makes the reduced page of RFC-0010 §5 R9. With Options.Compare, the page
// shows the marks of r against that reference (RFC-0010 §5 R8); the marks are on a copy, so r is not changed.
func build(lang string, r *report.Report, opts Options, cut bool) ([]byte, error) {
	src, diff := r, (*report.Diff)(nil)
	if opts.Compare != nil {
		src, diff = Compare(opts.Compare, r)
	}
	rc := *src
	rc.Findings = slices.Clone(src.Findings)
	rc.Suppressed = slices.Clone(src.Suppressed)
	rc.Warnings = slices.Clone(src.Warnings)
	rc.Localize(lang)
	if cut {
		rc.Warnings = append(rc.Warnings, T(lang, "limits.reduced"))
		if anyFlame(r) {
			rc.Warnings = append(rc.Warnings, T(lang, "flame.reduced"))
		}
	}
	p := newPage(lang, &rc, opts, cut)
	if diff != nil {
		p.Compare = compareData(lang, opts.Compare, r, diff)
		// Card i is the finding i of the marked copy: newPage keeps the order of the findings.
		for i := range p.Cards {
			f := rc.Findings[i]
			if f.Compare == "" {
				continue
			}
			c := &p.Cards[i]
			c.Mark, c.MarkLabel, c.MarkIcon = string(f.Compare), markLabel(lang, f.Compare), markIcon[f.Compare]
			c.Previous = previousValue(lang, opts.Compare, f)
		}
	}
	var buf bytes.Buffer
	if err := executeLayout(&buf, p); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// executeLayout writes the layout of the page to w. It is a variable only so that a test can make the render fail, as
// renderReport does in httpapi (RFC-0009 §10.1).
var executeLayout = func(w io.Writer, data any) error {
	return pageTemplates.ExecuteTemplate(w, "layout.tmpl", data)
}

// maxBytes returns the largest page r may give: the value of html.max_html_bytes in r.Thresholds, or the declared default when
// the Report does not carry it.
func maxBytes(r *report.Report) int64 {
	if v, ok := r.Thresholds["html.max_html_bytes"]; ok {
		return int64(v)
	}
	return defaultMaxBytes
}

// resolve returns lang when the page has it, and pt-BR otherwise.
func resolve(lang string) string {
	if slices.Contains(Langs(), lang) {
		return lang
	}
	return "pt-BR"
}

// severities is the order of the severity counts and filter options, from the most to the least severe.
var severities = []report.Severity{report.SeverityCritical, report.SeverityHigh, report.SeverityMedium, report.SeverityLow, report.SeverityInfo}

// severityIcon is drawn next to the severity text, so the severity does not depend on color alone (RFC-0010 R3).
var severityIcon = map[report.Severity]string{
	report.SeverityCritical: "‼",
	report.SeverityHigh:     "▲",
	report.SeverityMedium:   "■",
	report.SeverityLow:      "▼",
	report.SeverityInfo:     "●",
}

// page is the data of the layout template.
type page struct {
	Lang, Service, Instance, GoVersion, Date, Recipe, Duration string
	Error                                                      string
	T                                                          func(string) string
	Exports                                                    []link
	Counts                                                     []countRow
	Top, Cards                                                 []card
	Profiles                                                   []string
	Views                                                      []profileView
	Skipped                                                    []skipRow
	Warnings                                                   []string
	Warmup                                                     bool
	Thresholds                                                 []thresholdRow
	Suppressed                                                 []suppressRow
	Deps                                                       []dep
	// Compare is the comparison view, nil outside a comparison (RFC-0010 §5 R8).
	Compare *compareView
}

// link is an export link of the header.
type link struct{ Href, Label string }

// countRow is one line of the severity counts.
type countRow struct {
	Severity, Label string
	N               int64
}

// skipRow is a profile that was not taken, with the reason.
type skipRow struct{ Kind, Reason string }

// card is one problem, ready for the finding template.
type card struct {
	Index                        int
	Code, Title, Why, Fix, Guide string
	Severity, SevLabel, SevIcon  string
	SevRank                      int
	ConfLabel                    string
	Function, Where              string
	Nearest                      bool
	// Mark, MarkLabel, MarkIcon and Previous are the comparison of the card (RFC-0010 §5 R8); empty outside a comparison.
	Mark, MarkLabel, MarkIcon, Previous string
	Metric, Value, Threshold, Note      string
	Stack                               []frameRow
	Exemplars                           []exemplarRow
}

// frameRow is one frame of the stack; User marks the frame of the user code.
type frameRow struct {
	Function, Where string
	User            bool
}

// exemplarRow is one exemplar of a card.
type exemplarRow struct{ Label, Value, Share string }

// thresholdRow is one line of the appendix: a declared threshold, its value in use and its default, with the unit and the
// domain. Changed is true when the value in use is not the default.
type thresholdRow struct {
	Name, Value, Default, Unit, Domain string
	Changed                            bool
}

// dep is one dependency of the binary, as the build information gives it.
type dep struct{ Module, Version string }

// newPage fills the view of the page from r, which already has its texts in lang. With cut, the tables keep cutRows rows and
// the graphs are reduced.
func newPage(lang string, r *report.Report, opts Options, cut bool) page {
	s := r.Session
	p := page{
		Lang:       lang,
		T:          func(key string) string { return T(lang, key) },
		Service:    s.Service,
		Instance:   s.Instance,
		GoVersion:  s.GoVersion,
		Date:       s.StartedAt.UTC().Format(time.RFC3339),
		Recipe:     s.Recipe,
		Duration:   report.FormatDuration(lang, s.FinishedAt.Sub(s.StartedAt).Nanoseconds()),
		Error:      s.Error,
		Exports:    exportLinks(opts.Formats),
		Warnings:   r.Warnings,
		Warmup:     s.Warmup,
		Thresholds: thresholdRows(lang, r.Thresholds),
		Deps:       depRows(),
	}
	for _, sev := range severities {
		p.Counts = append(p.Counts, countRow{Severity: string(sev), Label: T(lang, "severity."+string(sev)), N: r.Summary.Counts[string(sev)]})
	}
	for i, f := range r.Findings {
		p.Cards = append(p.Cards, newCard(lang, i, f))
	}
	p.Top = p.Cards[:min(3, len(p.Cards))]
	for _, pr := range r.Profiles {
		p.Profiles = append(p.Profiles, string(pr.Kind))
	}
	p.Views = profileViews(lang, r.Profiles, cut)
	for i, pr := range r.Profiles {
		p.Views[i].Flame = flameFor(lang, r, pr, cut)
	}
	for _, st := range s.Steps {
		if st.Skipped != "" {
			p.Skipped = append(p.Skipped, skipRow{Kind: string(st.Kind), Reason: st.Skipped})
		}
	}
	for _, f := range r.Suppressed {
		p.Suppressed = append(p.Suppressed, suppressRow{Code: f.Code, Where: f.Location.Function, Reason: f.SuppressReason, Rule: f.SuppressRule})
	}
	return p
}

// suppressRow is one problem silenced by configuration in the appendix: its code, its function, the reason and the rule (BE-F4-002).
type suppressRow struct{ Code, Where, Reason, Rule string }

// thresholdRows lists every declared threshold in the order of detector.Declared, with the value in use: the one in in, or the
// default when in does not carry it.
func thresholdRows(lang string, in map[string]float64) []thresholdRow {
	var out []thresholdRow
	for _, ti := range detector.Declared() {
		v, ok := in[ti.Name]
		if !ok {
			v = ti.Default
		}
		out = append(out, thresholdRow{
			Name:    ti.Name,
			Value:   measured(lang, report.Evidence{Value: v, Unit: ti.Unit}),
			Default: measured(lang, report.Evidence{Value: ti.Default, Unit: ti.Unit}),
			Unit:    ti.Unit,
			Domain:  domainText(ti.Domain),
			Changed: v != ti.Default,
		})
	}
	return out
}

// domainText writes the domain of a threshold as an interval, with an infinite bound written as ∞.
func domainText(d detector.Domain) string {
	bound := func(x float64) string {
		if math.IsInf(x, 0) {
			return "∞"
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	}
	return "[" + bound(d.Min) + ", " + bound(d.Max) + "]"
}

// depRows lists the dependencies of the running binary, with their module and version. Without build information the list is
// empty (RFC-0010 §3, row 6).
func depRows() []dep {
	bi, ok := readBuildInfo()
	if !ok {
		return nil
	}
	out := make([]dep, 0, len(bi.Deps))
	for _, d := range bi.Deps {
		out = append(out, dep{Module: d.Path, Version: d.Version})
	}
	return out
}

// exportLinks returns the links of json and of the formats in formats, in the order json, csv, docx, pdf. The links are
// relative to the page and carry no prefix (RFC-0010 §3, row 1).
func exportLinks(formats []string) []link {
	var out []link
	for _, ext := range []string{"json", "csv", "docx", "pdf"} {
		if ext == "json" || slices.Contains(formats, ext) {
			out = append(out, link{Href: "report." + ext, Label: strings.ToUpper(ext)})
		}
	}
	return out
}

// newCard builds the card of the finding at index i. Only the first evidence is shown, as RFC-0010 §3 asks; the
// stack keeps its order from the leaf to the caller.
func newCard(lang string, i int, f report.Finding) card {
	c := card{
		Index:     i,
		Code:      f.Code,
		Title:     f.Title,
		Why:       f.Why,
		Fix:       f.Fix,
		Guide:     f.Runbook,
		Severity:  string(f.Severity),
		SevLabel:  T(lang, "severity."+string(f.Severity)),
		SevIcon:   severityIcon[f.Severity],
		SevRank:   f.Severity.Rank(),
		ConfLabel: T(lang, "confidence."+string(f.Confidence)),
		Function:  f.Location.Function,
		Where:     where(f.Location.File, f.Location.Line),
		Nearest:   f.Attribution == report.AttributionNearest,
	}
	if len(f.Evidence) > 0 {
		e := f.Evidence[0]
		c.Metric = e.Metric
		c.Value = measured(lang, e)
		c.Threshold = measured(lang, report.Evidence{Unit: e.Unit, Value: e.Threshold})
		c.Note = e.Note
	}
	for _, fr := range f.Stack {
		c.Stack = append(c.Stack, frameRow{Function: fr.Function, Where: where(fr.File, fr.Line), User: fr.Origin == report.OriginUser})
	}
	for j, ex := range f.Exemplars {
		if j == maxExemplars {
			break
		}
		c.Exemplars = append(c.Exemplars, exemplarRow{Label: ex.Label, Value: ex.Value, Share: report.FormatPercent(lang, float64(ex.Share))})
	}
	return c
}

// where joins a file and a line, and drops the line when the profile does not carry it (report.Location).
func where(file string, line int) string {
	if line == 0 {
		return file
	}
	return file + ":" + strconv.Itoa(line)
}

// measured formats the measurement e with the report formats (RFC-0015 §5 R3). A value that report cannot format is
// written raw with its unit, so the card still shows the number.
func measured(lang string, e report.Evidence) string {
	if s, err := report.FormatValue(lang, e); err == nil {
		return s
	}
	return strconv.FormatFloat(e.Value, 'g', -1, 64) + " " + e.Unit
}
