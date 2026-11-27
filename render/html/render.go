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
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// maxExemplars is how many exemplars a card shows; the rest stay in the JSON (RFC-0014 §5 R12).
const maxExemplars = 5

// Options are the choices of Render.
type Options struct {
	// Lang is the language of the page: "pt-BR" (the default) or "en-US". Any other value falls back to pt-BR.
	Lang string
	// BasePath is the prefix of the export links. A leading or trailing slash is dropped, so the links stay relative.
	BasePath string
	// Compare is the reference session of RFC-0010 R8. It is ignored until BE-F4.
	Compare *report.Report
}

// Langs returns the languages the page is written in, the default first.
func Langs() []string { return []string{"pt-BR", "en-US"} }

// T returns the page text of key in lang. An unknown key, or a catalog that cannot be read, returns the key itself.
func T(lang, key string) string {
	cat, err := catalogs()
	if err != nil {
		return key
	}
	if v, ok := cat[resolve(lang)][key]; ok {
		return v
	}
	return key
}

// catalogs reads the embedded catalogs once; both languages are kept in the same map.
var catalogs = sync.OnceValues(func() (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	for _, lang := range Langs() {
		data, err := i18nFS.ReadFile("i18n/" + lang + ".json")
		if err != nil {
			return nil, err
		}
		m := map[string]string{}
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("html: catalog %s: %w", lang, err)
		}
		out[lang] = m
	}
	return out, nil
})

// pageTemplates parses the embedded templates once, with the static functions in place.
var pageTemplates = sync.OnceValues(func() (*template.Template, error) {
	return template.New("page").Funcs(staticFuncs()).ParseFS(templatesFS, "templates/*.tmpl")
})

// Render writes the HTML page of r to w. The Report is not changed: the texts of the problems are filled in a copy,
// in the language of the page. It returns an error when the page cannot be written.
func Render(w io.Writer, r *report.Report, opts Options) error {
	t, err := pageTemplates()
	if err != nil {
		return fmt.Errorf("html: templates: %w", err)
	}
	lang := resolve(opts.Lang)
	rc := *r
	rc.Findings = slices.Clone(r.Findings)
	rc.Suppressed = slices.Clone(r.Suppressed)
	rc.Warnings = slices.Clone(r.Warnings)
	rc.Localize(lang)
	return t.ExecuteTemplate(w, "layout.tmpl", newPage(lang, &rc, opts))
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
	Index                        int
	Code, Title, Why, Fix, Guide string
	Severity, SevLabel, SevIcon  string
	SevRank                      int
	ConfLabel                    string
	Function, Where              string
	Nearest                      bool
	Metric, Value, Threshold     string
	Stack                        []frameRow
	Exemplars                    []exemplarRow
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
		Duration:  durText(lang, s.FinishedAt.Sub(s.StartedAt).Nanoseconds()),
		Exports:   exportLinks(opts.BasePath),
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

// exportLinks returns the links of the four formats, relative to the page (RFC-0010 §3, row 1).
func exportLinks(basePath string) []link {
	prefix := ""
	if bp := strings.Trim(basePath, "/"); bp != "" {
		prefix = bp + "/"
	}
	var out []link
	for _, ext := range []string{"json", "csv", "docx", "pdf"} {
		out = append(out, link{Href: prefix + "report." + ext, Label: strings.ToUpper(ext)})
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
		c.Value = valueText(lang, e)
		c.Threshold = valueText(lang, report.Evidence{Unit: e.Unit, Value: e.Threshold})
	}
	for _, fr := range f.Stack {
		c.Stack = append(c.Stack, frameRow{Function: fr.Function, Where: where(fr.File, fr.Line), User: fr.Origin == report.OriginUser})
	}
	for j, ex := range f.Exemplars {
		if j == maxExemplars {
			break
		}
		c.Exemplars = append(c.Exemplars, exemplarRow{Label: ex.Label, Value: ex.Value, Share: pctText(lang, float64(ex.Share))})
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

// valueText formats the measurement e by its unit (RFC-0015 §5 R3).
func valueText(lang string, e report.Evidence) string {
	switch e.Unit {
	case "ratio":
		return pctText(lang, e.Value)
	case "nanoseconds":
		return durText(lang, int64(e.Value))
	case "bytes":
		return bytesText(lang, int64(e.Value))
	case "count":
		return countText(lang, int64(e.Value))
	}
	return scaled(lang, e.Value, e.Unit)
}

// num writes v with dec decimal places, with the decimal separator of lang.
func num(lang string, v float64, dec int) string {
	s := strconv.FormatFloat(v, 'f', dec, 64)
	if lang == "en-US" {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}

// scaled writes v with one decimal place below 10 and none from 10 on, followed by unit.
func scaled(lang string, v float64, unit string) string {
	dec := 0
	if v < 10 {
		dec = 1
	}
	return num(lang, v, dec) + " " + unit
}

// pctText writes a fraction as a percentage: an integer from 10% on, one decimal below, "< 0,1%" below that.
func pctText(lang string, r float64) string {
	p := r * 100
	switch {
	case p < 0.1:
		return "< " + num(lang, 0.1, 1) + "%"
	case p < 10:
		return num(lang, p, 1) + "%"
	default:
		return num(lang, p, 0) + "%"
	}
}

// durText writes a duration in the largest unit that gives a value of at least 1.
func durText(lang string, ns int64) string {
	for _, u := range []struct {
		name string
		ns   float64
	}{{"min", 60e9}, {"s", 1e9}, {"ms", 1e6}, {"µs", 1e3}} {
		if v := float64(ns) / u.ns; v >= 1 {
			return scaled(lang, v, u.name)
		}
	}
	return strconv.FormatInt(ns, 10) + " ns"
}

// bytesText writes a byte count with the IEC units (KiB, MiB, ...), from 1024 bytes on.
func bytesText(lang string, n int64) string {
	if n < 1024 {
		return strconv.FormatInt(n, 10) + " B"
	}
	v, unit := float64(n), ""
	for _, u := range []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		v /= 1024
		unit = u
		if v < 1024 {
			break
		}
	}
	return scaled(lang, v, unit)
}

// countText writes an integer with the thousands separator of lang.
func countText(lang string, n int64) string {
	sep := "."
	if lang == "en-US" {
		sep = ","
	}
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(c)
	}
	return sign + b.String()
}
