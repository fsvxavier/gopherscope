// File catalog_test.go checks the text catalog of RFC-0015 §9: the 22 codes of PRJ-04 §3 in both languages, the
// golden files of T1, the length and certainty rules, the render errors, the messages and Localize.

package report

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// update rewrites the golden files of testdata/text from the current output. Review them by hand before committing.
var update = flag.Bool("update", false, "rewrite the golden files in testdata/text")

// langs lists the catalog languages: the default first (ADR-0025). TestLangs checks that Langs gives the same list.
var langs = []string{"pt-BR", "en-US", "es-ES"}

// TestLangs checks that Langs is the one list of languages, with the default first (ADR-0025).
func TestLangs(t *testing.T) {
	if got := Langs(); !slices.Equal(got, langs) {
		t.Errorf("Langs() = %v, want %v", got, langs)
	}
}

// prj04Codes lists the 22 codes of PRJ-04 §3, sorted.
var prj04Codes = []string{
	"conc.channel_block", "conc.deadlock", "conc.goroutine_leak", "conc.low_parallelism",
	"conc.mutex_contention", "conc.thread_creation", "cpu.busy_loop", "cpu.gc_pressure",
	"cpu.hot_path", "cpu.logging", "cpu.regex_compile", "cpu.serialization",
	"io.conn_pool_starvation", "io.n_plus_one", "io.slow_external_call", "mem.alloc_churn",
	"mem.heap_escape", "mem.leak", "mem.read_all", "mem.string_concat", "rt.gc_latency", "rt.sched_latency",
}

// typical is the typical confidence of each code (PRJ-04 §3). conc.goroutine_leak mixes high and medium; it is
// recorded as medium, so no certainty word may appear in its text (RFC-0015 R4).
var typical = map[string]Confidence{
	"conc.channel_block": ConfidenceMedium, "conc.deadlock": ConfidenceMedium,
	"conc.goroutine_leak": ConfidenceMedium, "conc.low_parallelism": ConfidenceLow,
	"conc.mutex_contention": ConfidenceHigh, "conc.thread_creation": ConfidenceMedium,
	"cpu.busy_loop": ConfidenceMedium, "cpu.gc_pressure": ConfidenceHigh,
	"cpu.hot_path": ConfidenceHigh, "cpu.logging": ConfidenceMedium,
	"cpu.regex_compile": ConfidenceHigh, "cpu.serialization": ConfidenceHigh,
	"io.conn_pool_starvation": ConfidenceHigh, "io.n_plus_one": ConfidenceLow,
	"io.slow_external_call": ConfidenceMedium, "mem.alloc_churn": ConfidenceHigh,
	"mem.heap_escape": ConfidenceLow, "mem.leak": ConfidenceMedium,
	"mem.read_all": ConfidenceMedium, "mem.string_concat": ConfidenceHigh,
	"rt.gc_latency": ConfidenceMedium, "rt.sched_latency": ConfidenceMedium,
}

// sample is the primary evidence of a code's synthetic finding: the unit that the detector RFC names for its signal.
type sample struct {
	unit  string
	value float64
}

// samples gives each code a realistic primary evidence for the golden files (T1).
var samples = map[string]sample{
	"conc.channel_block":      {"nanoseconds", 350000000},
	"conc.deadlock":           {"ratio", 0.8},
	"conc.goroutine_leak":     {"count", 2400},
	"conc.low_parallelism":    {"ratio", 0.8},
	"conc.mutex_contention":   {"nanoseconds", 2500000000},
	"conc.thread_creation":    {"count", 300},
	"cpu.busy_loop":           {"ratio", 0.97},
	"cpu.gc_pressure":         {"ratio", 0.27},
	"cpu.hot_path":            {"ratio", 0.4213},
	"cpu.logging":             {"ratio", 0.12},
	"cpu.regex_compile":       {"ratio", 0.08},
	"cpu.serialization":       {"ratio", 0.31},
	"io.conn_pool_starvation": {"count", 64},
	"io.n_plus_one":           {"ratio", 0.85},
	"io.slow_external_call":   {"count", 180},
	"mem.alloc_churn":         {"bytes", 1288490188},
	"mem.heap_escape":         {"count", 52000},
	"mem.leak":                {"bytes", 52428800},
	"mem.read_all":            {"bytes", 524288000},
	"mem.string_concat":       {"count", 5000},
	"rt.gc_latency":           {"ratio", 0.3},
	"rt.sched_latency":        {"nanoseconds", 40000000},
}

// worst gives the largest plausible value of each unit, for the length rules (T3).
var worst = map[string]float64{
	"ratio": 0.999, "nanoseconds": 3.6e12, "bytes": 1 << 50, "count": 1e9,
}

// syntheticFinding builds the Finding of a code with its typical confidence: the input of T1.
func syntheticFinding(code string) Finding {
	s := samples[code]
	return Finding{
		Code:        code,
		Severity:    SeverityHigh,
		Confidence:  typical[code],
		Attribution: AttributionUser,
		Location:    Location{Function: "orders.(*Service).Total", Package: "orders", File: "orders/service.go", Line: 88},
		Evidence: []Evidence{{
			Metric: "primary", Value: s.value, Unit: s.unit, Threshold: s.value / 2, WindowNS: 30000000000,
		}},
	}
}

// worstFinding is syntheticFinding with the worst value of the code's unit and a one-hour window.
func worstFinding(code string, conf Confidence) Finding {
	f := syntheticFinding(code)
	f.Confidence = conf
	f.Evidence[0].Value = worst[samples[code].unit]
	f.Evidence[0].WindowNS = 3600000000000
	return f
}

// TestCatalogCoversPRJ04 checks that the catalog holds exactly the 22 codes of PRJ-04 §3, sorted.
func TestCatalogCoversPRJ04(t *testing.T) {
	if got := Codes(); !slices.Equal(got, prj04Codes) {
		t.Errorf("Codes() = %v, want the 22 codes of PRJ-04 §3 %v", got, prj04Codes)
	}
}

// TestCatalogGolden renders one synthetic finding per code in both languages and compares it with
// testdata/text/<code>.<lang>.golden (RFC-0015 §9 T1). Run with -update to rewrite the files.
func TestCatalogGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range Codes() {
		for _, lang := range langs {
			tx, err := RenderText(syntheticFinding(code), lang)
			if err != nil {
				t.Fatalf("RenderText(%s, %s): %v", code, lang, err)
			}
			text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
			path := filepath.Join(dir, code+"."+lang+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Errorf("read golden %s: %v", path, err)
				continue
			}
			if string(want) != text {
				t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
			}
		}
	}
	if *update {
		return
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if want := len(langs) * len(Codes()); len(files) != want {
		t.Errorf("%d golden files in %s, want %d (22 codes x %d languages)", len(files), dir, want, len(langs))
	}
}

// TestLookup checks the raw templates: a known code is found, an unknown code is not, and an unknown language
// falls back to pt-BR (RFC-0015 §6).
func TestLookup(t *testing.T) {
	pt, ok := Lookup("pt-BR", "cpu.hot_path")
	if !ok {
		t.Fatal("cpu.hot_path not found in pt-BR")
	}
	if _, ok := Lookup("en-US", "cpu.hot_path"); !ok {
		t.Error("cpu.hot_path not found in en-US")
	}
	if _, ok := Lookup("pt-BR", "cpu.unknown"); ok {
		t.Error("an unknown code was found")
	}
	fr, ok := Lookup("fr", "cpu.hot_path")
	if !ok || fr != pt {
		t.Errorf("unknown language returned %+v, want the pt-BR model %+v", fr, pt)
	}
	if !strings.Contains(pt.Title, "{{") {
		t.Errorf("Lookup returned rendered text, want the template: %q", pt.Title)
	}
}

// TestRunbookSlug checks that the runbook identifier replaces "." and "_" with "-" and names an existing guide
// of Arch/Runbooks/Backend (DER-02 §3).
func TestRunbookSlug(t *testing.T) {
	if got := runbookSlug("cpu.hot_path"); got != "cpu-hot-path" {
		t.Errorf("runbookSlug(cpu.hot_path) = %q, want cpu-hot-path", got)
	}
	tx, err := RenderText(syntheticFinding("cpu.hot_path"), "pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	if tx.Runbook != "cpu-hot-path" {
		t.Errorf("Runbook = %q, want cpu-hot-path", tx.Runbook)
	}
	for _, code := range Codes() {
		guide := filepath.Join("..", "Arch", "Runbooks", "Backend", runbookSlug(code)+".md")
		if _, err := os.Stat(guide); err != nil {
			t.Errorf("%s: no guide for the runbook identifier: %v", code, err)
		}
	}
}

// actionRE matches one template action, such as {{value .Primary}}.
var actionRE = regexp.MustCompile(`\{\{[^}]*\}\}`)

// actions returns the template actions of s, in order.
func actions(s string) []string { return actionRE.FindAllString(s, -1) }

// TestCatalogsEqual checks that every language has every code with the same placeholders in title, why and
// fix as the default language (T3, RFC-0015 R9), and that no field is empty.
func TestCatalogsEqual(t *testing.T) {
	def := langs[0]
	for _, lang := range langs[1:] {
		if got, want := codesOf(lang), codesOf(def); !slices.Equal(got, want) {
			t.Errorf("%s lists codes %v, %s lists %v", lang, got, def, want)
		}
	}
	for _, code := range Codes() {
		base, ok := Lookup(def, code)
		if !ok {
			t.Errorf("%s: missing in %s", code, def)
			continue
		}
		for _, lang := range langs[1:] {
			tx, ok := Lookup(lang, code)
			if !ok {
				t.Errorf("%s: missing in %s", code, lang)
				continue
			}
			fields := map[string][2]string{"title": {base.Title, tx.Title}, "why": {base.Why, tx.Why}, "fix": {base.Fix, tx.Fix}}
			for name, pair := range fields {
				if pair[1] == "" {
					t.Errorf("%s %s: empty in %s", code, name, lang)
				}
				if !slices.Equal(actions(pair[0]), actions(pair[1])) {
					t.Errorf("%s %s: placeholders differ: %s %v, %s %v", code, name, def, actions(pair[0]), lang, actions(pair[1]))
				}
			}
		}
	}
}

// sentenceEnd matches a terminal mark followed by a space or the end of the text.
var sentenceEnd = regexp.MustCompile(`[.!?](\s|$)`)

// sentences counts the sentences of s.
func sentences(s string) int { return len(sentenceEnd.FindAllStringIndex(s, -1)) }

// TestLength renders every code with worst-case values and each confidence, and checks the size rules of
// RFC-0015 R8: title up to 80 characters, why up to 3 sentences, fix up to 2 sentences (T3).
func TestLength(t *testing.T) {
	for _, lang := range langs {
		for _, code := range Codes() {
			for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
				for _, attr := range []Attribution{AttributionUser, AttributionNearest} {
					f := worstFinding(code, conf)
					f.Attribution = attr
					tx, err := RenderText(f, lang)
					if err != nil {
						t.Fatalf("%s %s %s %s: %v", code, lang, conf, attr, err)
					}
					if n := utf8.RuneCountInString(tx.Title); n > 80 {
						t.Errorf("%s %s %s: title has %d characters: %q", code, lang, conf, n, tx.Title)
					}
					if n := sentences(tx.Why); n > 3 {
						t.Errorf("%s %s %s: why has %d sentences: %q", code, lang, conf, n, tx.Why)
					}
					if n := sentences(tx.Fix); n > 2 {
						t.Errorf("%s %s %s: fix has %d sentences: %q", code, lang, conf, n, tx.Fix)
					}
				}
			}
		}
	}
}

// certaintyWords are the words of certainty that only a high-confidence text may use (RFC-0015 R4).
var certaintyWords = []string{"certamente", "sempre", "com certeza", "definitely", "always"}

// TestCertaintyWords scans the raw texts of every code whose typical confidence is not high (T4).
func TestCertaintyWords(t *testing.T) {
	for _, code := range Codes() {
		if typical[code] == ConfidenceHigh {
			continue
		}
		for _, lang := range langs {
			tx, _ := Lookup(lang, code)
			for _, s := range []string{tx.Title, tx.Why, tx.Fix} {
				for _, w := range certaintyWords {
					if strings.Contains(strings.ToLower(s), w) {
						t.Errorf("%s %s: certainty word %q in a %s-confidence text: %q", code, lang, w, typical[code], s)
					}
				}
			}
		}
	}
}

// TestEvidenceDeclared checks that every .Ev.<metric> cited by a template is listed for its code in
// evidence.json (RFC-0015 §4.2). In F0 the lists are empty, so no template may cite one.
func TestEvidenceDeclared(t *testing.T) {
	allowed, err := evidenceAllowed()
	if err != nil {
		t.Fatal(err)
	}
	// index .Ev "name" is the guarded form of an optional metric (the map returns the zero Evidence when the key is absent).
	evRE := regexp.MustCompile(`\.Ev\.([A-Za-z_][A-Za-z0-9_]*)|index \.Ev "([A-Za-z_][A-Za-z0-9_]*)"`)
	for _, code := range Codes() {
		if _, ok := allowed[code]; !ok {
			t.Errorf("%s: not listed in evidence.json", code)
		}
		for _, lang := range langs {
			tx, _ := Lookup(lang, code)
			for _, s := range []string{tx.Title, tx.Why, tx.Fix} {
				for _, m := range evRE.FindAllStringSubmatch(s, -1) {
					name := m[1] + m[2]
					if !slices.Contains(allowed[code], name) {
						t.Errorf("%s %s: cites .Ev.%s, which evidence.json does not declare", code, lang, name)
					}
				}
			}
		}
	}
}

// TestGCHintBranch checks the fix of cpu.gc_pressure with and without the hint (RFC-0015 R2, RFC-0004 §5 R4). With an
// alloc_space_top_share the text starts with the biggest allocator and gives its share as a percentage; without it the text is the
// advice that was there before. The function name never reaches the text: the hint is only the metric.
func TestGCHintBranch(t *testing.T) {
	base := syntheticFinding("cpu.gc_pressure")
	with := base
	with.Evidence = append(slices.Clone(base.Evidence), Evidence{Metric: "alloc_space_top_share", Value: 0.62, Unit: "ratio"})
	cases := []struct {
		lang, start, pct string
		f                Finding
	}{
		{"pt-BR", "Comece pelo maior alocador", "62%", with},
		{"en-US", "Start with the biggest allocator", "62%", with},
		{"pt-BR", "Corrija os maiores alocadores", "", base},
		{"en-US", "Fix the biggest allocators", "", base},
	}
	for _, c := range cases {
		tx, err := RenderText(c.f, c.lang)
		if err != nil {
			t.Fatalf("RenderText(%s): %v", c.lang, err)
		}
		if !strings.HasPrefix(tx.Fix, c.start) || (c.pct != "" && !strings.Contains(tx.Fix, c.pct)) {
			t.Errorf("%s fix = %q; quer início %q e %q", c.lang, tx.Fix, c.start, c.pct)
		}
		if strings.Contains(tx.Fix, "main.") || strings.Contains(tx.Fix, ".go:") {
			t.Errorf("%s fix = %q: a função ou o arquivo chegou ao texto (R2)", c.lang, tx.Fix)
		}
	}
}

// TestMissingKey checks that a placeholder without data is an error, never "<no value>" (RFC-0015 R1, T5).
// The second template is the one that proves missingkey=error: .Ev is a map and the key is absent.
func TestMissingKey(t *testing.T) {
	f := syntheticFinding("cpu.hot_path")
	for _, src := range []string{"{{.Missing}}", "{{.Ev.flat_share.Value}}"} {
		tmpl, err := compileText("pt-BR", "probe", src)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := renderWith(tmpl, f); err == nil {
			t.Errorf("%q rendered %q, want an error", src, out)
		}
	}
}

// TestDeterministic renders the whole catalog 100 times and compares the outputs (RFC-0015 R1, T6).
func TestDeterministic(t *testing.T) {
	renderAll := func() []string {
		var out []string
		for _, code := range Codes() {
			for _, lang := range langs {
				tx, err := RenderText(syntheticFinding(code), lang)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, tx.Title, tx.Why, tx.Fix)
			}
		}
		return out
	}
	first := renderAll()
	for i := 0; i < 100; i++ {
		if got := renderAll(); !slices.Equal(got, first) {
			t.Fatalf("run %d differs from the first run", i)
		}
	}
}

// TestMessages checks that the messages block has the same keys in both languages, that every key has text, and
// that the warning keys of DER-02 §1 and the render error key exist (RFC-0015 R10).
func TestMessages(t *testing.T) {
	pt, err := rawMessages("pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	en, err := rawMessages("en-US")
	if err != nil {
		t.Fatal(err)
	}
	es, err := rawMessages("es-ES")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"warmup", "symbols_missing", "partial_read", "render_failed"} {
		if pt[key] == "" || en[key] == "" || es[key] == "" {
			t.Errorf("message %q is empty in one language", key)
		}
	}
	if len(pt) != len(en) || len(pt) != len(es) {
		t.Errorf("pt-BR has %d messages, en-US %d, es-ES %d", len(pt), len(en), len(es))
	}
	for key := range pt {
		for lang, m := range map[string]map[string]string{"en-US": en, "es-ES": es} {
			if _, ok := m[key]; !ok {
				t.Errorf("message %q is missing in %s", key, lang)
				continue
			}
			if !slices.Equal(actions(pt[key]), actions(m[key])) {
				t.Errorf("message %q: placeholders differ: pt-BR %v, %s %v", key, actions(pt[key]), lang, actions(m[key]))
			}
		}
	}
	msg, err := message("en-US", "render_failed", map[string]string{"Code": "cpu.hot_path", "Lang": "en-US"})
	if err != nil || !strings.Contains(msg, "cpu.hot_path") {
		t.Errorf("render_failed = %q, %v; want the code in the text", msg, err)
	}
}

// TestLocalize checks that Localize fills the missing fields, keeps a Fix that a finding already carries, and turns
// a render error into a warning (RFC-0015 §4.1, §6).
func TestLocalize(t *testing.T) {
	kept := syntheticFinding("cpu.hot_path")
	kept.Fix = "Texto próprio"
	unknown := syntheticFinding("cpu.hot_path")
	unknown.Code = "mem.unknown"
	r := &Report{
		Findings:   []Finding{syntheticFinding("cpu.hot_path"), kept, unknown},
		Suppressed: []Finding{syntheticFinding("mem.leak")},
	}

	r.Localize("pt-BR")
	if s := r.Suppressed[0]; s.Title == "" || s.Fix == "" || s.Runbook != "mem-leak" {
		t.Errorf("Localize left a suppressed finding without text: %+v", s)
	}

	f := r.Findings[0]
	if f.Title == "" || f.Why == "" || f.Fix == "" || f.Runbook != "cpu-hot-path" {
		t.Errorf("Localize left a field empty: %+v", f)
	}
	if got := r.Findings[1].Fix; got != "Texto próprio Local: orders.(*Service).Total (service.go:88)." {
		t.Errorf("Localize did not keep the Fix the finding already had and add the location: %q", got)
	}
	bad := r.Findings[2]
	if bad.Title != "mem.unknown" || bad.Why != "" || bad.Fix != "" {
		t.Errorf("failed finding = %+v, want title = code and empty why and fix", bad)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "mem.unknown") {
		t.Errorf("Warnings = %q, want one warning that names mem.unknown", r.Warnings)
	}
}

// TestCatalogErrors checks the failure paths of the catalog: a malformed file or template is reported by every
// API, and the good catalog loads again afterwards. It swaps the embedded inputs, so it must not run in parallel.
func TestCatalogErrors(t *testing.T) {
	goodPT, goodEN, goodEv := ptBRCatalog, enUSCatalog, evidenceCatalog
	reload := func() { loadOnce, loaded, loadErr = sync.Once{}, nil, nil }
	defer func() {
		ptBRCatalog, enUSCatalog, evidenceCatalog = goodPT, goodEN, goodEv
		reload()
	}()

	for _, src := range []string{
		`{`,
		`{"x": 3}`,
		`{"messages": 3}`,
		`{"x": {"title": "{{", "why": "a", "fix": "b"}}`,
		`{"x": {"title": "a", "why": "{{", "fix": "b"}}`,
		`{"x": {"title": "a", "why": "b", "fix": "{{"}}`,
	} {
		if _, err := parseCatalog("pt-BR", []byte(src)); err == nil {
			t.Errorf("parseCatalog(%s) returned no error", src)
		}
	}

	ptBRCatalog, enUSCatalog, evidenceCatalog = []byte(`{`), goodEN, goodEv
	reload()
	if _, ok := Lookup("pt-BR", "cpu.hot_path"); ok {
		t.Error("Lookup found a code in a catalog that does not load")
	}
	if got := Codes(); got != nil {
		t.Errorf("Codes() = %v with a catalog that does not load, want nil", got)
	}
	if _, err := RenderText(syntheticFinding("cpu.hot_path"), "pt-BR"); err == nil {
		t.Error("RenderText returned no error with a catalog that does not load")
	}
	r := &Report{Findings: []Finding{syntheticFinding("cpu.hot_path")}}
	r.Localize("pt-BR")
	if len(r.Warnings) != 1 {
		t.Errorf("Localize with a catalog that does not load gave %d warnings, want 1", len(r.Warnings))
	}
	if _, err := rawMessages("pt-BR"); err == nil {
		t.Error("rawMessages returned no error with a catalog that does not load")
	}
	if _, err := evidenceAllowed(); err == nil {
		t.Error("evidenceAllowed returned no error with a catalog that does not load")
	}
	if _, err := loadCatalogs(); err == nil {
		t.Error("loadCatalogs accepted a broken catalog")
	}

	ptBRCatalog, enUSCatalog, evidenceCatalog = goodPT, goodEN, []byte(`{`)
	if _, err := loadCatalogs(); err == nil {
		t.Error("loadCatalogs accepted a broken evidence list")
	}
	ptBRCatalog, enUSCatalog, evidenceCatalog = goodPT, goodEN, goodEv
	reload()

	if _, err := message("pt-BR", "no_such_key", nil); err == nil {
		t.Error("message accepted an unknown key")
	}
	if _, err := message("pt-BR", "render_failed", map[string]string{}); err == nil {
		t.Error("message rendered with the placeholder data missing")
	}
	set, err := catalogs()
	if err != nil {
		t.Fatal(err)
	}
	set.langs["pt-BR"].messages["broken"] = "{{"
	if _, err := message("pt-BR", "broken", nil); err == nil {
		t.Error("message accepted a template that does not parse")
	}
	delete(set.langs["pt-BR"].messages, "broken")

	if _, err := RenderText(Finding{Code: "cpu.hot_path"}, "pt-BR"); err == nil {
		t.Error("RenderText accepted a finding without evidence")
	}
	if _, err := RenderText(Finding{Code: "cpu.unknown", Evidence: []Evidence{{Unit: "ratio", Value: 0.1}}}, "pt-BR"); err == nil {
		t.Error("RenderText accepted a code outside the catalog")
	}

	// A template that fails at execution, in each of the three fields, must fail RenderText.
	orig := set.langs["pt-BR"].compiled["cpu.hot_path"]
	bad, err := compileText("pt-BR", "bad", "{{.Ev.none.Value}}")
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"title", "why", "fix"} {
		ce := orig
		switch field {
		case "title":
			ce.title = bad
		case "why":
			ce.why = bad
		case "fix":
			ce.fix = bad
		}
		set.langs["pt-BR"].compiled["cpu.hot_path"] = ce
		if _, err := RenderText(syntheticFinding("cpu.hot_path"), "pt-BR"); err == nil {
			t.Errorf("RenderText accepted a failing %s template", field)
		}
	}
	set.langs["pt-BR"].compiled["cpu.hot_path"] = orig
}

// codesOf returns the codes of one language, sorted, read straight from the catalog of that language.
func codesOf(lang string) []string {
	set, err := catalogs()
	if err != nil {
		return nil
	}
	var codes []string
	for code := range set.langs[resolveLang(lang)].raw {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes
}

// TestNearest checks R6 (ADR-0005): the nearest sentence appears only when the attribution is nearest, in both
// languages, and the why text keeps at most three sentences in both cases.
func TestNearest(t *testing.T) {
	markers := map[string]string{"pt-BR": "ponto mais próximo do código do serviço", "en-US": "closest service frame", "es-ES": "punto más cercano al código del servicio"}
	for _, lang := range langs {
		for _, code := range Codes() {
			near := syntheticFinding(code)
			near.Attribution = AttributionNearest
			user := syntheticFinding(code)
			nt, err := RenderText(near, lang)
			if err != nil {
				t.Fatal(err)
			}
			ut, err := RenderText(user, lang)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(nt.Why, markers[lang]) {
				t.Errorf("%s %s: nearest why lacks the nearest sentence: %q", code, lang, nt.Why)
			}
			if strings.Contains(ut.Why, markers[lang]) {
				t.Errorf("%s %s: user why carries the nearest sentence: %q", code, lang, ut.Why)
			}
		}
	}
}

// nearestMark is the sentence that R6 requires when the attribution is nearest, as each language writes it.
var nearestMark = map[string]string{
	"pt-BR": "código que não é do serviço",
	"en-US": "code that is not the service's",
	"es-ES": "código que no es del servicio",
}

// caveatLow is the warning of R4 that a low finding keeps, as each language writes it, after the semicolon of its
// cost sentence. The explanation of a medium finding is code-specific, so TestConfidenceWithNearest reads it from the
// text instead of listing it here.
var caveatLow = map[string]string{
	"pt-BR": "confira no código antes de mudar",
	"en-US": "check the code before changing it",
	"es-ES": "revise el código antes de cambiar nada",
}

// explanation returns the second sentence of a why, without its final mark: the legitimate explanation that a
// medium finding carries (RFC-0004 §5 R6). It returns "" when the why has fewer than two sentences.
func explanation(why string) string {
	loc := sentenceEnd.FindAllStringIndex(why, -1)
	if len(loc) < 2 {
		return ""
	}
	return why[loc[0][1]:loc[1][0]]
}

// TestConfidenceWithNearest renders every code with each confidence and attribution in both languages. The nearest
// sentence (RFC-0015 R6), the explanation of a medium finding and the warning of a low one (R4, R9) must all appear
// when they apply, so one never replaces another (review M1).
func TestConfidenceWithNearest(t *testing.T) {
	for _, lang := range langs {
		for _, code := range Codes() {
			for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
				for _, attr := range []Attribution{AttributionUser, AttributionNearest} {
					f := syntheticFinding(code)
					f.Confidence, f.Attribution = conf, attr
					tx, err := RenderText(f, lang)
					if err != nil {
						t.Fatalf("%s %s %s %s: %v", code, lang, conf, attr, err)
					}
					if has := strings.Contains(tx.Why, nearestMark[lang]); has != (attr == AttributionNearest) {
						t.Errorf("%s %s %s %s: nearest sentence present = %v, want %v: %q",
							code, lang, conf, attr, has, attr == AttributionNearest, tx.Why)
					}
					if has := strings.Contains(tx.Why, caveatLow[lang]); has != (conf == ConfidenceLow) {
						t.Errorf("%s %s %s %s: low caveat present = %v, want %v: %q",
							code, lang, conf, attr, has, conf == ConfidenceLow, tx.Why)
					}
					if conf == ConfidenceMedium {
						base := syntheticFinding(code)
						base.Confidence = conf
						btx, err := RenderText(base, lang)
						if err != nil {
							t.Fatalf("%s %s %s: %v", code, lang, conf, err)
						}
						if e := explanation(btx.Why); e == "" || !strings.Contains(tx.Why, e) {
							t.Errorf("%s %s %s %s: explanation %q missing: %q", code, lang, conf, attr, e, tx.Why)
						}
					}
				}
			}
		}
	}
}

// absoluteOnly lists the codes whose Primary has no base in the evidence, so their text gives only the absolute
// value. Each reason is recorded in RFC-0015 §10.1 (2026-11-26). Every other code states a relative figure first.
var absoluteOnly = map[string]bool{
	"conc.goroutine_leak": true, "conc.thread_creation": true, "io.conn_pool_starvation": true,
	"io.slow_external_call": true, "mem.alloc_churn": true, "mem.heap_escape": true, "mem.leak": true,
	"mem.read_all": true, "mem.string_concat": true, "rt.sched_latency": true,
}

// TestRelativeFirst checks R5 (review M2): every code outside absoluteOnly writes a percentage in its why, and when
// its Primary is not already a ratio, the percentage comes before the absolute value.
func TestRelativeFirst(t *testing.T) {
	for _, lang := range langs {
		for _, code := range Codes() {
			if absoluteOnly[code] {
				continue
			}
			f := syntheticFinding(code)
			tx, err := RenderText(f, lang)
			if err != nil {
				t.Fatalf("%s %s: %v", code, lang, err)
			}
			rel := strings.Index(tx.Why, "%")
			if rel < 0 {
				t.Errorf("%s %s: why has no relative figure: %q", code, lang, tx.Why)
				continue
			}
			if samples[code].unit == "ratio" {
				continue
			}
			abs, err := newNumberFormat(lang).value(f.Evidence[0])
			if err != nil {
				t.Fatalf("%s %s: %v", code, lang, err)
			}
			if i := strings.Index(tx.Why, abs); i >= 0 && i < rel {
				t.Errorf("%s %s: absolute %q comes before the relative figure: %q", code, lang, abs, tx.Why)
			}
		}
	}
}

// variantCodes lists one code per area, so the nearest variants of the medium and low confidences have golden files
// in every area (review B3).
var variantCodes = []string{"conc.mutex_contention", "cpu.hot_path", "io.slow_external_call", "mem.leak", "rt.gc_latency"}

// TestCatalogVariantGolden renders the nearest attribution with medium and low confidence for variantCodes in both
// languages and compares it with testdata/text/variants/<code>.<lang>.<confidence>.nearest.golden. Run with -update
// to rewrite the files, and review them by hand before committing.
func TestCatalogVariantGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text", "variants")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range variantCodes {
		for _, lang := range langs {
			for _, conf := range []Confidence{ConfidenceMedium, ConfidenceLow} {
				f := syntheticFinding(code)
				f.Confidence, f.Attribution = conf, AttributionNearest
				tx, err := RenderText(f, lang)
				if err != nil {
					t.Fatalf("%s %s %s: %v", code, lang, conf, err)
				}
				text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
				path := filepath.Join(dir, code+"."+lang+"."+string(conf)+".nearest.golden")
				if *update {
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Errorf("read golden %s: %v", path, err)
					continue
				}
				if string(want) != text {
					t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
				}
			}
		}
	}
}
