// File catalog.go holds the humanized text catalog of RFC-0015: the JSON files of each language embedded with
// embed, their templates compiled once, and the functions that turn a Finding into the five answers of §3.1.

package report

import (
	_ "embed" // the catalog files are embedded below
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"unicode"
)

//go:embed catalog/pt-BR.json
var ptBRCatalog []byte

//go:embed catalog/en-US.json
var enUSCatalog []byte

//go:embed catalog/es-ES.json
var esESCatalog []byte

//go:embed catalog/evidence.json
var evidenceCatalog []byte

// defaultLang is the language used when the asked one is not in the catalog (RFC-0015 §6).
const defaultLang = "pt-BR"

// enUS is the English catalog language, used by the OpenTelemetry log (RFC-0014 §5 R7).
const enUS = "en-US"

// esES is the Spanish catalog language (ADR-0025).
const esES = "es-ES"

// catalogLangs is the one list of the languages of the catalog and of the page, the default first (ADR-0025). Options, the
// page and the tests read it, so a language is added here and nowhere else.
var catalogLangs = []string{defaultLang, enUS, esES}

// Langs returns the languages of the humanized text and of the report page, the default first.
func Langs() []string { return slices.Clone(catalogLangs) }

// Text is the human-readable text of a finding in one language. Lookup fills it with the raw templates and
// RenderText with the rendered text. Runbook is the guide identifier in both (DER-02 §3).
type Text struct{ Title, Why, Fix, Runbook string }

// jsonEntry is one code of a catalog file.
type jsonEntry struct {
	Title string `json:"title"`
	Why   string `json:"why"`
	Fix   string `json:"fix"`
}

// compiledEntry holds the parsed templates of one code in one language.
type compiledEntry struct {
	title, why, fix *template.Template
}

// langCatalog is the catalog of one language: the raw templates, the compiled ones and the messages.
type langCatalog struct {
	raw      map[string]Text
	compiled map[string]compiledEntry
	messages map[string]string
}

// catalogSet is the whole catalog: one langCatalog per language and the evidence each code may cite.
type catalogSet struct {
	langs    map[string]*langCatalog
	evidence map[string][]string
}

var (
	loadOnce sync.Once
	loaded   *catalogSet
	loadErr  error
)

// catalogs loads and compiles the embedded catalog once. A malformed catalog is reported by every call.
func catalogs() (*catalogSet, error) {
	loadOnce.Do(func() { loaded, loadErr = loadCatalogs() })
	return loaded, loadErr
}

// loadCatalogs parses the embedded files of both languages and the evidence list.
func loadCatalogs() (*catalogSet, error) {
	set := &catalogSet{langs: map[string]*langCatalog{}}
	src := map[string][]byte{defaultLang: ptBRCatalog, enUS: enUSCatalog, esES: esESCatalog}
	for _, lang := range catalogLangs {
		lc, err := parseCatalog(lang, src[lang])
		if err != nil {
			return nil, err
		}
		set.langs[lang] = lc
	}
	if err := json.Unmarshal(evidenceCatalog, &set.evidence); err != nil {
		return nil, fmt.Errorf("report: catalog/evidence.json: %w", err)
	}
	return set, nil
}

// parseCatalog compiles one language file. Every key is a code, except "messages", which holds the texts of
// warnings and errors (RFC-0015 R10).
func parseCatalog(lang string, src []byte) (*langCatalog, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(src, &doc); err != nil {
		return nil, fmt.Errorf("report: catalog/%s.json: %w", lang, err)
	}
	lc := &langCatalog{raw: map[string]Text{}, compiled: map[string]compiledEntry{}}
	for key, raw := range doc {
		if key == "messages" {
			if err := json.Unmarshal(raw, &lc.messages); err != nil {
				return nil, fmt.Errorf("report: catalog/%s.json messages: %w", lang, err)
			}
			continue
		}
		var e jsonEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, fmt.Errorf("report: catalog/%s.json %s: %w", lang, key, err)
		}
		ce, err := compileEntry(lang, key, e)
		if err != nil {
			return nil, err
		}
		lc.raw[key] = Text{Title: e.Title, Why: e.Why, Fix: e.Fix, Runbook: runbookSlug(baseCode(key))}
		lc.compiled[key] = ce
	}
	return lc, nil
}

// compileEntry parses the three templates of a code.
func compileEntry(lang, code string, e jsonEntry) (compiledEntry, error) {
	var ce compiledEntry
	var err error
	if ce.title, err = compileText(lang, code+".title", e.Title); err != nil {
		return ce, fmt.Errorf("report: catalog %s %s title: %w", lang, code, err)
	}
	if ce.why, err = compileText(lang, code+".why", e.Why); err != nil {
		return ce, fmt.Errorf("report: catalog %s %s why: %w", lang, code, err)
	}
	if ce.fix, err = compileText(lang, code+".fix", e.Fix); err != nil {
		return ce, fmt.Errorf("report: catalog %s %s fix: %w", lang, code, err)
	}
	return ce, nil
}

// compileText parses src with the number functions of lang. missingkey=error makes a placeholder without data an
// error, so "<no value>" can never reach a report (RFC-0015 R1).
func compileText(lang, name, src string) (*template.Template, error) {
	return template.New(name).Option("missingkey=error").Funcs(newNumberFormat(lang).funcs()).Parse(src)
}

// resolveLang returns lang when the catalog has it, and pt-BR otherwise (RFC-0015 §6).
func resolveLang(lang string) string {
	if slices.Contains(catalogLangs, lang) {
		return lang
	}
	return defaultLang
}

// runbookReplacer turns a code into the identifier of its guide: cpu.hot_path becomes cpu-hot-path.
var runbookReplacer = strings.NewReplacer(".", "-", "_", "-")

// runbookNames holds the guides whose file name is not the code slug. PRJ-04 §3 names them in its Runbook column,
// and that column wins over the slug rule.
var runbookNames = map[string]string{"io.conn_pool_starvation": "io-conn-pool"}

// runbookSlug returns the guide identifier of a code (DER-02 §3): the PRJ-04 §3 name when it differs from the slug.
func runbookSlug(code string) string {
	if name, ok := runbookNames[code]; ok {
		return name
	}
	return runbookReplacer.Replace(code)
}

// view is the data the catalog templates see: the primary Evidence and the others by metric (RFC-0015 §4.2). The
// Location is deliberately absent, so a function name never reaches a template (R2, §7).
type view struct {
	Primary    Evidence
	Window     int64
	Ev         map[string]Evidence
	Confidence Confidence
	Severity   Severity
	Nearest    bool
}

// newView builds the template data of a finding. It fails when the finding has no evidence, because every text
// is built from a measurement.
func newView(f Finding) (view, error) {
	if len(f.Evidence) == 0 {
		return view{}, fmt.Errorf("report: finding %s has no evidence", f.Code)
	}
	v := view{
		Primary:    f.Evidence[0],
		Window:     f.Evidence[0].WindowNS,
		Ev:         map[string]Evidence{},
		Confidence: f.Confidence,
		Severity:   f.Severity,
		Nearest:    f.Attribution == AttributionNearest,
	}
	for _, e := range f.Evidence {
		if _, ok := v.Ev[e.Metric]; !ok {
			v.Ev[e.Metric] = e
		}
	}
	return v, nil
}

// renderWith executes t with the data of f.
func renderWith(t *template.Template, f Finding) (string, error) {
	v, err := newView(f)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}

// Lookup returns the raw catalog templates for code in lang (unknown lang falls back to pt-BR). The templates are
// not filled: RenderText fills them with a Finding.
func Lookup(lang, code string) (Text, bool) {
	set, err := catalogs()
	if err != nil {
		return Text{}, false
	}
	t, ok := set.langs[resolveLang(lang)].raw[code]
	return t, ok
}

// baseCode returns the code of a catalog key: the part before the "/" of an entry by subtype, such as cpu.hot_path for
// cpu.hot_path/data_structure (RFC-0015 §10.1, 2026-11-26). A key without a subtype is the code itself.
func baseCode(key string) string {
	code, _, _ := strings.Cut(key, "/")
	return code
}

// Codes returns every code in the catalog, sorted. The entries by subtype are not codes, so they are left out.
func Codes() []string {
	set, err := catalogs()
	if err != nil {
		return nil
	}
	raw := set.langs[defaultLang].raw
	codes := make([]string, 0, len(raw))
	for code := range raw {
		if baseCode(code) == code {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	return codes
}

// RenderText fills the catalog templates for f.Code in lang with the evidence of the finding. It is
// deterministic: the same Finding and lang always give the same Text. It fails when the code is not in the
// catalog or a placeholder has no data.
func RenderText(f Finding, lang string) (Text, error) {
	set, err := catalogs()
	if err != nil {
		return Text{}, err
	}
	lc := set.langs[resolveLang(lang)]
	// An entry by subtype (code/subtype) wins over the entry of the code, which is the fallback (RFC-0015 §10.1, 2026-11-26).
	key := f.Code
	if _, ok := lc.compiled[f.Code+"/"+f.Subtype]; ok && f.Subtype != "" {
		key = f.Code + "/" + f.Subtype
	}
	ce, ok := lc.compiled[key]
	if !ok {
		return Text{}, fmt.Errorf("report: code %q is not in the catalog", f.Code)
	}
	var out Text
	if out.Title, err = renderWith(ce.title, f); err != nil {
		return Text{}, fmt.Errorf("report: render %s title: %w", f.Code, err)
	}
	if out.Why, err = renderWith(ce.why, f); err != nil {
		return Text{}, fmt.Errorf("report: render %s why: %w", f.Code, err)
	}
	if out.Fix, err = renderWith(ce.fix, f); err != nil {
		return Text{}, fmt.Errorf("report: render %s fix: %w", f.Code, err)
	}
	out.Runbook = runbookSlug(f.Code)
	return out, nil
}

// Localize fills title, why, fix and runbook of every finding that lacks them, using RenderText. A render error
// becomes a warning in r.Warnings, and the finding keeps its code as title (RFC-0015 §6). A field the finding
// already carries is kept.
func (r *Report) Localize(lang string) {
	lang = resolveLang(lang)
	for i := range r.Findings {
		r.localizeOne(&r.Findings[i], lang)
	}
	for i := range r.Suppressed {
		r.localizeOne(&r.Suppressed[i], lang)
	}
}

// localizeOne fills the empty fields of one finding. The location is added to the fix after the template (RFC-0015
// §10.1, 2026-11-27), so the function name and the file never reach the catalog templates (R2, §7).
func (r *Report) localizeOne(f *Finding, lang string) {
	if _, known := Lookup(lang, f.Code); !known && f.Title != "" && f.Why != "" && f.Fix != "" {
		// A code of a detector of the user brings its own texts and has no guide: it keeps them, with an empty runbook (BE-F4-002).
		return
	}
	t, err := RenderText(*f, lang)
	if err != nil {
		if f.Title == "" {
			f.Title = f.Code
		}
		if f.Runbook == "" {
			f.Runbook = runbookSlug(f.Code)
		}
		msg, merr := message(lang, "render_failed", map[string]string{"Code": f.Code, "Lang": lang})
		if merr != nil {
			msg = fmt.Sprintf("report: could not render %s in %s", f.Code, lang)
		}
		r.Warnings = append(r.Warnings, msg)
		return
	}
	fill(&f.Title, t.Title)
	fill(&f.Why, t.Why)
	fill(&f.Fix, t.Fix)
	fill(&f.Runbook, t.Runbook)
	// Appended once: a second Localize of the same text ends with the sentence already, so it is not added again.
	if loc := locationText(lang, f.Location); loc != "" && f.Fix != "" && !strings.HasSuffix(f.Fix, loc) {
		f.Fix += " " + loc
	}
}

// maxLocationRunes limits each value of a location (function, file name) written in the text. A longer value ends in "…".
const maxLocationRunes = 200

// locationText returns the location of a finding as one sentence in lang, "Local: {function} ({file}:{line}).", with the
// label from the messages block of the catalog. The function and the file come from the profile, which is untrusted
// data (PRJ-07): they are sanitized by sanitizeLocation, only the base name of the file is written, and the line is
// left out when the profile does not carry it. It returns "" when there is no location to write.
func locationText(lang string, loc Location) string {
	fn := sanitizeLocation(loc.Function)
	file := sanitizeLocation(baseName(loc.File))
	if fn == "" && file == "" {
		return ""
	}
	label, err := message(lang, "location_label", nil)
	if err != nil {
		return ""
	}
	switch {
	case fn != "" && file != "":
		where := file
		if loc.Line > 0 {
			where += ":" + strconv.Itoa(loc.Line)
		}
		return label + " " + fn + " (" + where + ")."
	case fn != "":
		return label + " " + fn + "."
	default:
		return label + " " + file + "."
	}
}

// baseName returns the last element of a file path, with either "/" or "\\" as the separator, so a path of the machine
// that took the profile does not reach the text.
func baseName(file string) string {
	return file[strings.LastIndexAny(file, `/\`)+1:]
}

// sanitizeLocation removes the control and format characters, which include the bidirectional marks and the line and
// paragraph separators, and cuts the value to maxLocationRunes runes, ending it with "…" when it is cut. It returns the
// cleaned value without surrounding spaces.
func sanitizeLocation(s string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, s)
	clean = strings.TrimSpace(clean)
	if rs := []rune(clean); len(rs) > maxLocationRunes {
		clean = string(rs[:maxLocationRunes-1]) + "…"
	}
	return clean
}

// fill sets dst to text when dst is empty.
func fill(dst *string, text string) {
	if *dst == "" {
		*dst = text
	}
}

// message renders the entry key of the messages block in lang with data (RFC-0015 R10).
func message(lang, key string, data map[string]string) (string, error) {
	set, err := catalogs()
	if err != nil {
		return "", err
	}
	l := resolveLang(lang)
	src, ok := set.langs[l].messages[key]
	if !ok {
		return "", fmt.Errorf("report: message %q is not in the catalog", key)
	}
	t, err := compileText(l, key, src)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

// rawMessages returns the messages block of lang, as written in the catalog file.
func rawMessages(lang string) (map[string]string, error) {
	set, err := catalogs()
	if err != nil {
		return nil, err
	}
	return set.langs[resolveLang(lang)].messages, nil
}

// evidenceAllowed returns the metrics each code may cite with .Ev.<metric>, from evidence.json.
func evidenceAllowed() (map[string][]string, error) {
	set, err := catalogs()
	if err != nil {
		return nil, err
	}
	return set.evidence, nil
}

// Message returns the text of the message key in lang (for example "goroutineleak_empty", the warning of an empty leak profile).
// It returns an error when the language or the key is unknown, and the caller then keeps its own fallback.
func Message(lang, key string) (string, error) {
	return message(resolveLang(lang), key, nil)
}
