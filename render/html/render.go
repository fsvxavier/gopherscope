// File render.go builds the HTML report page of RFC-0010 from a Report: Render fills the view of each section and the
// templates of templates/ write it with html/template, which escapes every value that comes from the profile (§7).
// The texts of the problems come from the humanized catalog of report (RFC-0015); the numbers follow §5 R3.

package html

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// maxExemplars is how many exemplars a card shows; the rest stay in the JSON (RFC-0014 §5 R12).
const maxExemplars = 5

// Options are the choices of Render.
type Options struct {
	// Lang is the language of the page: "pt-BR" (the default) or "en-US". Any other value falls back to pt-BR.
	Lang string
	// BasePath is the public prefix the page is served under. The export links do not carry it: they are relative to the
	// page, and the page sits under the prefix already (RFC-0010 §10.1, BE-F2-004 review A1).
	BasePath string
	// Formats lists the export extensions the page links to, besides json, which is always served. A format with no
	// registered exporter is not listed here, so nil gives json alone.
	Formats []string
	// Compare is the reference session of RFC-0010 R8. It is ignored until BE-F4.
	Compare *report.Report
}

// Langs returns the languages the page is written in, the default first.
func Langs() []string { return []string{"pt-BR", "en-US"} }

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
var pageTemplates = template.Must(template.New("page").Funcs(staticFuncs()).ParseFS(templatesFS, "templates/*.tmpl"))

// Render writes the HTML page of r to w. The Report is not changed: the texts of the problems are filled in a copy,
// in the language of the page. It returns an error when the page cannot be written.
func Render(w io.Writer, r *report.Report, opts Options) error {
	lang := resolve(opts.Lang)
	rc := *r
	rc.Findings = slices.Clone(r.Findings)
	rc.Suppressed = slices.Clone(r.Suppressed)
	rc.Warnings = slices.Clone(r.Warnings)
	rc.Localize(lang)
	return pageTemplates.ExecuteTemplate(w, "layout.tmpl", newPage(lang, &rc, opts))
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
	T                                                          func(string) string
	Exports                                                    []link
	Counts                                                     []countRow
	Top, Cards                                                 []card
	Profiles                                                   []string
	Skipped                                                    []skipRow
	Warnings                                                   []string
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
	Index                          int
	Code, Title, Why, Fix, Guide   string
	Severity, SevLabel, SevIcon    string
	SevRank                        int
	ConfLabel                      string
	Function, Where                string
	Nearest                        bool
	Metric, Value, Threshold, Note string
	Stack                          []frameRow
	Exemplars                      []exemplarRow
}

// frameRow is one frame of the stack; User marks the frame of the user code.
type frameRow struct {
	Function, Where string
	User            bool
}

// exemplarRow is one exemplar of a card.
type exemplarRow struct{ Label, Value, Share string }

// newPage fills the view of the page from r, which already has its texts in lang.
func newPage(lang string, r *report.Report, opts Options) page {
	s := r.Session
	p := page{
		Lang:      lang,
		T:         func(key string) string { return T(lang, key) },
		Service:   s.Service,
		Instance:  s.Instance,
		GoVersion: s.GoVersion,
		Date:      s.StartedAt.UTC().Format(time.RFC3339),
		Recipe:    s.Recipe,
		Duration:  report.FormatDuration(lang, s.FinishedAt.Sub(s.StartedAt).Nanoseconds()),
		Exports:   exportLinks(opts.Formats),
		Warnings:  r.Warnings,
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
	for _, st := range s.Steps {
		if st.Skipped != "" {
			p.Skipped = append(p.Skipped, skipRow{Kind: string(st.Kind), Reason: st.Skipped})
		}
	}
	return p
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
