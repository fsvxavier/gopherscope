// File dashboards_test.go checks the Grafana dashboards of examples/dashboards/dashboards without starting Grafana (RFC-0017 §9 T1, T2, T3,
// T5 and T8). The JSON is read with the standard library, into the types below. Each check returns the problems it finds, so the
// negative fixtures of testdata prove that every check fails for its own reason and only for that one.

package dashboards

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// dashboardFolder holds the dashboards provisioned by compose.yaml (RFC-0017 §4.4); overviewUID is the uid of the overview (RFC-0017 §3).
const (
	dashboardFolder = "../../examples/dashboards/dashboards"
	overviewUID     = "gopherscope-overview"
)

// wantUIDs is the table of RFC-0017 §3: each dashboard file with its uid. The five area files come with BE-F5-007; a file outside the
// table fails the shape check.
var wantUIDs = map[string]string{
	"gopherscope-overview.json": "gopherscope-overview",
	"gopherscope-cpu.json":      "gopherscope-cpu",
	"gopherscope-mem.json":      "gopherscope-mem",
	"gopherscope-conc.json":     "gopherscope-conc",
	"gopherscope-io.json":       "gopherscope-io",
	"gopherscope-rt.json":       "gopherscope-rt",
}

// wantVariables is the set of template variables of RFC-0017 §3: the three datasource variables, and service, which lists the jobs of
// the sessions metric (the rest of its definition is checked by checkShape).
var wantVariables = []struct{ name, typ, query string }{
	{"DS_PROMETHEUS", "datasource", "prometheus"},
	{"DS_LOKI", "datasource", "loki"},
	{"DS_TEMPO", "datasource", "tempo"},
	{"service", "query", "label_values(gopherscope_sessions_total, job)"},
}

// dsTypeOfUID maps each datasource variable to the type it selects (RFC-0017 R1): a panel or a target with another uid, or with the
// type of another backend, fails.
var dsTypeOfUID = map[string]string{
	"${DS_PROMETHEUS}": "prometheus",
	"${DS_LOKI}":       "loki",
	"${DS_TEMPO}":      "tempo",
}

// areaUIDs are the five area dashboards that the overview links to (RFC-0017 R2, O7).
var areaUIDs = []string{"gopherscope-cpu", "gopherscope-mem", "gopherscope-conc", "gopherscope-io", "gopherscope-rt"}

// wantOverview is RFC-0017 R2: the panels O1 to O10 in this order, each with the expressions of its targets in order. A PromQL or LogQL
// expression is in expr; a TraceQL one is in query (O9).
var wantOverview = []struct {
	id    string
	exprs []string
}{
	{"O1", []string{
		`sum by (gopherscope_session_state) (gopherscope_sessions_total{job=~"$service"})`,
		`sum by (gopherscope_session_state) (increase(gopherscope_sessions_total{job=~"$service"}[$__rate_interval]))`,
	}},
	{"O2", []string{`sum by (gopherscope_recipe, gopherscope_trigger) (gopherscope_sessions_total{job=~"$service"})`}},
	{"O3", []string{`sum by (gopherscope_denied_reason) (gopherscope_denied_total{job=~"$service"})`}},
	{"O4", []string{
		`histogram_quantile(0.5, sum by (le, gopherscope_recipe) (rate(gopherscope_session_duration_seconds_bucket{job=~"$service"}[$__rate_interval])))`,
		`histogram_quantile(0.95, sum by (le, gopherscope_recipe) (rate(gopherscope_session_duration_seconds_bucket{job=~"$service"}[$__rate_interval])))`,
	}},
	{"O5", []string{`sum by (gopherscope_finding_severity) (gopherscope_findings_total{job=~"$service"})`}},
	{"O6", []string{`sum by (area) (label_replace(gopherscope_findings_total{job=~"$service"}, "area", "$1", "gopherscope_finding_code", "([a-z]+)\\..*"))`}},
	{"O7", []string{`sum by (gopherscope_finding_code, gopherscope_finding_severity) (gopherscope_findings_total{job=~"$service"})`}},
	{"O8", []string{`histogram_quantile(0.95, sum by (le, span_name, gopherscope_profile_kind) (rate(traces_span_metrics_duration_seconds_bucket{span_name=~"gopherscope.collect|gopherscope.analyze",service_name=~"$service"}[$__rate_interval])))`}},
	{"O9", []string{`{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }`}},
	{"O10", []string{`{service_name=~"$service"} | gopherscope_finding_code != ""`}},
}

var (
	overviewID   = regexp.MustCompile(`^O\d+$`)
	metricToken  = regexp.MustCompile(`[A-Za-z_:][A-Za-z0-9_:]*`)
	traceAttr    = regexp.MustCompile(`span\.gopherscope\.[A-Za-z0-9_.]+`)
	traceSpanKey = regexp.MustCompile(`name\s*=\s*"([^"]+)"`)
)

// dashboard is the part of a Grafana dashboard (classic model) that the checks read. file is the name of the JSON file.
type dashboard struct {
	file       string
	UID        string `json:"uid"`
	Title      string `json:"title"`
	Templating struct {
		List []variable `json:"list"`
	} `json:"templating"`
	Panels []panel `json:"panels"`
}

// variable is a template variable. Query is a string in some models and an object with a query key in others (queryText reads both).
type variable struct {
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	Query      json.RawMessage `json:"query"`
	Multi      bool            `json:"multi"`
	IncludeAll bool            `json:"includeAll"`
	AllValue   string          `json:"allValue"`
	Datasource *dsRef          `json:"datasource"`
}

// dsRef is a datasource reference: the type of the backend and the uid, which must be one of the variables.
type dsRef struct {
	Type string `json:"type"`
	UID  string `json:"uid"`
}

// panel is a panel of the dashboard; a row holds its panels in Panels.
type panel struct {
	Title       string      `json:"title"`
	Type        string      `json:"type"`
	Datasource  *dsRef      `json:"datasource"`
	Targets     []target    `json:"targets"`
	Links       []link      `json:"links"`
	Panels      []panel     `json:"panels"`
	FieldConfig fieldConfig `json:"fieldConfig"`
}

// fieldConfig is the part of a panel's fieldConfig that T4 and R4 read: the unit and decimals of the panel, and the overrides whose
// properties carry the links of the L1 columns.
type fieldConfig struct {
	Defaults struct {
		Unit     string `json:"unit"`
		Decimals *int   `json:"decimals"`
	} `json:"defaults"`
	Overrides []struct {
		Matcher struct {
			Options string `json:"options"`
		} `json:"matcher"`
		Properties []struct {
			ID    string          `json:"id"`
			Value json.RawMessage `json:"value"`
		} `json:"properties"`
	} `json:"overrides"`
}

// target is a query of a panel. Expr holds PromQL and LogQL; Query holds TraceQL.
type target struct {
	RefID      string `json:"refId"`
	Datasource *dsRef `json:"datasource"`
	Expr       string `json:"expr"`
	Query      string `json:"query"`
}

// link is a panel link; the overview links to the area dashboards by their path /d/<uid>.
type link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// loadDashboards reads every .json file of dir and returns the dashboards in file-name order. A directory whose name ends in .json or a
// file that does not parse fails the load, so a broken fixture never passes as a missing one.
func loadDashboards(dir string) ([]dashboard, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []dashboard
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var d dashboard
		if err := json.Unmarshal(raw, &d); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		d.file = e.Name()
		out = append(out, d)
	}
	return out, nil
}

// queryText returns the query of a template variable, whether the JSON holds it as a string or as an object with a query key.
func queryText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var q struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal(raw, &q)
	return q.Query
}

// targetText returns the query of a target: the TraceQL in query, or the PromQL or LogQL in expr.
func targetText(t target) string {
	if t.Query != "" {
		return t.Query
	}
	return t.Expr
}

// flatPanels returns the panels in document order, the panels nested in a row included.
func flatPanels(ps []panel) []panel {
	var out []panel
	for _, p := range ps {
		out = append(out, p)
		out = append(out, flatPanels(p.Panels)...)
	}
	return out
}

// findVariable returns the template variable with the given name.
func findVariable(d dashboard, name string) (variable, bool) {
	for _, v := range d.Templating.List {
		if v.Name == name {
			return v, true
		}
	}
	return variable{}, false
}

// checkShape checks RFC-0017 T1 for one dashboard: the title, the uid of its file in the table of §3, and the template variables.
func checkShape(d dashboard) []string {
	var bad []string
	if d.Title == "" {
		bad = append(bad, d.file+": sem título")
	}
	if want, ok := wantUIDs[d.file]; !ok {
		bad = append(bad, d.file+": arquivo fora da tabela de RFC-0017 §3")
	} else if d.UID != want {
		bad = append(bad, fmt.Sprintf("%s: uid %q, RFC-0017 §3 pede %q", d.file, d.UID, want))
	}
	for _, w := range wantVariables {
		v, ok := findVariable(d, w.name)
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: variável %s ausente", d.file, w.name))
			continue
		}
		if v.Type != w.typ {
			bad = append(bad, fmt.Sprintf("%s: variável %s do tipo %q, pede %q", d.file, w.name, v.Type, w.typ))
		}
		if q := queryText(v.Query); q != w.query {
			bad = append(bad, fmt.Sprintf("%s: variável %s com query %q, pede %q", d.file, w.name, q, w.query))
		}
	}
	if v, ok := findVariable(d, "service"); ok && (!v.Multi || !v.IncludeAll || v.AllValue != ".+") {
		bad = append(bad, d.file+": variável service precisa ser múltipla, com All valendo .+ (Loki recusa seletor só com .*)")
	}
	return bad
}

// checkRef returns the problem of one datasource reference (I1 and R1): it must exist, use one of the three variables and the type of
// that variable. It returns "" for a valid reference.
func checkRef(where string, ref *dsRef) string {
	if ref == nil {
		return where + ": sem datasource"
	}
	typ, ok := dsTypeOfUID[ref.UID]
	if !ok {
		return fmt.Sprintf("%s: uid %q não é uma das variáveis DS_* (I1)", where, ref.UID)
	}
	if ref.Type != typ {
		return fmt.Sprintf("%s: type %q com uid %s (R1 pede %q)", where, ref.Type, ref.UID, typ)
	}
	return ""
}

// checkDatasources checks RFC-0017 T2 (I1, R1): the datasource of each panel and each target uses a variable of the table, and so does
// each query variable. The annotations are outside it, as the task of BE-F5-006 defines.
func checkDatasources(ds []dashboard) []string {
	var bad []string
	add := func(msg string) {
		if msg != "" {
			bad = append(bad, msg)
		}
	}
	for _, d := range ds {
		for _, v := range d.Templating.List {
			if v.Type == "query" {
				add(checkRef(d.file+" variável "+v.Name, v.Datasource))
			}
		}
		for _, p := range flatPanels(d.Panels) {
			where := d.file + " painel " + p.Title
			if p.Datasource != nil {
				add(checkRef(where, p.Datasource))
			}
			for _, t := range p.Targets {
				add(checkRef(where+" alvo "+t.RefID, t.Datasource))
			}
		}
	}
	return bad
}

// metricNames returns the problems of one PromQL or LogQL expression (T3): each identifier with the prefix gopherscope_ or
// traces_span_metrics_ must be in allowed. The identifier is taken whole, so gopherscope_findings_total_x is judged as a name.
func metricNames(where, expr string, allowed map[string]bool) []string {
	var bad []string
	for _, tok := range metricToken.FindAllString(expr, -1) {
		if !strings.HasPrefix(tok, "gopherscope_") && !strings.HasPrefix(tok, "traces_span_metrics_") {
			continue
		}
		if !allowed[tok] {
			bad = append(bad, fmt.Sprintf("%s: nome %q não está em allowedNames (RFC-0017 §4.2)", where, tok))
		}
	}
	return bad
}

// traceqlNames returns the problems of one TraceQL query (T3): each span.gopherscope.* attribute and each name = "..." must be in allowed.
func traceqlNames(where, q string, allowed map[string]bool) []string {
	var bad []string
	for _, tok := range traceAttr.FindAllString(q, -1) {
		if !allowed[tok] {
			bad = append(bad, fmt.Sprintf("%s: atributo %q não está em allowedNames (RFC-0017 §4.2)", where, tok))
		}
	}
	for _, m := range traceSpanKey.FindAllStringSubmatch(q, -1) {
		if !allowed[m[1]] {
			bad = append(bad, fmt.Sprintf("%s: nome de span %q não está em allowedNames (RFC-0017 §4.2)", where, m[1]))
		}
	}
	return bad
}

// checkNames checks RFC-0017 T3: every name the queries and the query variables cite is in allowed. A target of a tempo datasource is
// read as TraceQL, the others as PromQL or LogQL.
func checkNames(ds []dashboard, allowed map[string]bool) []string {
	var bad []string
	for _, d := range ds {
		for _, v := range d.Templating.List {
			if v.Type == "query" {
				bad = append(bad, metricNames(d.file+" variável "+v.Name, queryText(v.Query), allowed)...)
			}
		}
		for _, p := range flatPanels(d.Panels) {
			for _, t := range p.Targets {
				where := d.file + " painel " + p.Title + " alvo " + t.RefID
				if t.Datasource != nil && t.Datasource.Type == "tempo" {
					bad = append(bad, traceqlNames(where, t.Query, allowed)...)
				} else {
					bad = append(bad, metricNames(where, t.Expr, allowed)...)
				}
			}
		}
	}
	return bad
}

// checkOverview checks RFC-0017 R2 and T5 on the overview: the panels O1 to O10 in this order, each with the expressions of wantOverview,
// and O7 with a link to each of the five area dashboards. A panel without an id O<n> in its title fails.
func checkOverview(d dashboard) []string {
	var bad []string
	var order []string
	exprs := map[string][]string{}
	links := map[string][]link{}
	for _, p := range flatPanels(d.Panels) {
		id, _, _ := strings.Cut(p.Title, " ")
		if !overviewID.MatchString(id) {
			bad = append(bad, fmt.Sprintf("%s: painel %q sem id O<n> no título", d.file, p.Title))
			continue
		}
		if len(order) == 0 || order[len(order)-1] != id {
			order = append(order, id)
		}
		for _, t := range p.Targets {
			exprs[id] = append(exprs[id], targetText(t))
		}
		links[id] = append(links[id], p.Links...)
	}
	var want []string
	for _, w := range wantOverview {
		want = append(want, w.id)
	}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		bad = append(bad, fmt.Sprintf("%s: ordem dos painéis %v, R2 pede %v", d.file, order, want))
	}
	for _, w := range wantOverview {
		if strings.Join(exprs[w.id], "\n") != strings.Join(w.exprs, "\n") {
			bad = append(bad, fmt.Sprintf("%s: %s com consultas %q, R2 pede %q", d.file, w.id, exprs[w.id], w.exprs))
		}
	}
	for _, uid := range areaUIDs {
		if !hasLink(links["O7"], "/d/"+uid) {
			bad = append(bad, fmt.Sprintf("%s: O7 sem link para /d/%s (R2)", d.file, uid))
		}
	}
	return bad
}

// hasLink reports whether one of the links goes to the given URL.
func hasLink(ls []link, url string) bool {
	for _, l := range ls {
		if l.URL == url {
			return true
		}
	}
	return false
}

// loadFolder loads the dashboards of dir and fails the test when the folder cannot be read.
func loadFolder(t *testing.T, dir string) []dashboard {
	t.Helper()
	ds, err := loadDashboards(dir)
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

// overview returns a fresh copy of the overview dashboard, so that a test can change it without affecting the others.
func overview(t *testing.T) dashboard {
	t.Helper()
	for _, d := range loadFolder(t, dashboardFolder) {
		if d.UID == overviewUID {
			return d
		}
	}
	t.Fatalf("dashboard %s ausente de %s", overviewUID, dashboardFolder)
	return dashboard{}
}

// TestLoadDashboards checks that the loader fails, instead of returning less, when the folder is missing, a file does not parse or a
// .json name is a directory.
func TestLoadDashboards(t *testing.T) {
	if ds := loadFolder(t, "testdata"); len(ds) != 2 {
		t.Errorf("testdata: %d dashboards, want 2 (bad-uid.json and bad-name.json)", len(ds))
	}
	if _, err := loadDashboards("testdata/nao-existe"); err == nil {
		t.Error("pasta ausente: erro esperado")
	}
	if _, err := loadDashboards("testdata/invalid"); err == nil {
		t.Error("JSON inválido: erro esperado")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "x.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := loadDashboards(dir); err == nil {
		t.Error("diretório com nome .json: erro esperado")
	}
}

// TestDashboardsShape checks RFC-0017 T1 on the provisioned folder: every file is valid, has its uid of §3 and the variables, and no uid
// repeats.
func TestDashboardsShape(t *testing.T) {
	ds := loadFolder(t, dashboardFolder)
	if len(ds) == 0 {
		t.Fatalf("nenhum dashboard em %s", dashboardFolder)
	}
	uids := map[string]string{}
	for _, d := range ds {
		for _, p := range checkShape(d) {
			t.Error(p)
		}
		if other, dup := uids[d.UID]; dup {
			t.Errorf("uid %s repetido em %s e %s", d.UID, other, d.file)
		}
		uids[d.UID] = d.file
	}
}

// TestDatasourcesAreVariables checks RFC-0017 T2 (I1, R1) on the provisioned folder.
func TestDatasourcesAreVariables(t *testing.T) {
	for _, p := range checkDatasources(loadFolder(t, dashboardFolder)) {
		t.Error(p)
	}
}

// TestNamesExist checks RFC-0017 T3 on the provisioned folder, against the names derived from integrations/otel.
func TestNamesExist(t *testing.T) {
	allowed := allowedNames()
	for _, p := range checkNames(loadFolder(t, dashboardFolder), allowed) {
		t.Error(p)
	}
}

// TestOverviewPanels checks RFC-0017 R2 and T5 on the overview: O1 to O10 in order, with their expressions, and the links of O7.
func TestOverviewPanels(t *testing.T) {
	for _, p := range checkOverview(overview(t)) {
		t.Error(p)
	}
}

// TestShapeRejects checks that each change to the overview's shape is reported, so that checkShape cannot pass by accident.
func TestShapeRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*dashboard)
	}{
		{"uid trocado", func(d *dashboard) { d.UID = "outro" }},
		{"título vazio", func(d *dashboard) { d.Title = "" }},
		{"arquivo fora da tabela", func(d *dashboard) { d.file = "outro.json" }},
		{"variável ausente", func(d *dashboard) { d.Templating.List = d.Templating.List[:1] }},
		{"service sem All", func(d *dashboard) {
			v, _ := findVariable(*d, "service")
			v.IncludeAll = false
			d.Templating.List[3] = v
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := overview(t)
			tc.mut(&d)
			if len(checkShape(d)) == 0 {
				t.Error("a alteração passou no teste de forma")
			}
		})
	}
}

// TestDatasourceRejects checks that a fixed uid, a wrong type, a missing datasource and a query variable without one are reported.
func TestDatasourceRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*dashboard)
	}{
		{"uid fixo", func(d *dashboard) { d.Panels[0].Targets[0].Datasource.UID = "prometheus" }},
		{"tipo errado", func(d *dashboard) { d.Panels[0].Targets[0].Datasource.Type = "loki" }},
		{"alvo sem datasource", func(d *dashboard) { d.Panels[0].Targets[0].Datasource = nil }},
		{"painel com datasource sem variável", func(d *dashboard) { d.Panels[0].Datasource = &dsRef{Type: "prometheus", UID: "x"} }},
		{"variável de consulta sem datasource", func(d *dashboard) { d.Templating.List[3].Datasource = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := overview(t)
			tc.mut(&d)
			if len(checkDatasources([]dashboard{d})) == 0 {
				t.Error("a alteração passou no teste de datasource")
			}
		})
	}
}

// findPanel returns the top-level panel whose title starts with the given id, for the mutations of TestOverviewRejects.
func findPanel(t *testing.T, d *dashboard, id string) *panel {
	t.Helper()
	for i := range d.Panels {
		if strings.HasPrefix(d.Panels[i].Title, id+" ") {
			return &d.Panels[i]
		}
	}
	t.Fatalf("painel %s ausente", id)
	return nil
}

// TestOverviewRejects checks that each departure from R2 is reported: a panel out of order, a reason as a dimension of O3, a missing
// link of O7, and a title without an id.
func TestOverviewRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*testing.T, *dashboard)
	}{
		{"painel fora de ordem", func(_ *testing.T, d *dashboard) { d.Panels[1], d.Panels[2] = d.Panels[2], d.Panels[1] }},
		{"motivo do pulo como dimensão", func(t *testing.T, d *dashboard) {
			findPanel(t, d, "O3").Targets[0].Expr = `sum by (gopherscope_denied_reason, gopherscope_step_skipped_reason) (gopherscope_denied_total{job=~"$service"})`
		}},
		{"O7 sem link", func(t *testing.T, d *dashboard) { findPanel(t, d, "O7").Links = nil }},
		{"título sem id", func(t *testing.T, d *dashboard) { findPanel(t, d, "O5").Title = "Sem id" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := overview(t)
			tc.mut(t, &d)
			if len(checkOverview(d)) == 0 {
				t.Error("a alteração passou no teste do overview")
			}
		})
	}
}

// anyContains reports whether one of the problems mentions the given text.
func anyContains(problems []string, text string) bool {
	for _, p := range problems {
		if strings.Contains(p, text) {
			return true
		}
	}
	return false
}

// TestNegative checks RFC-0017 T8 on the fixtures of testdata: bad-uid.json fails T2 only, with a fixed uid, and bad-name.json fails T3
// only, with four names that are not in the closed list (an invented one, an extension of a valid one in PromQL and in TraceQL, and a
// span name).
func TestNegative(t *testing.T) {
	ds := loadFolder(t, "testdata")
	uids := checkDatasources(ds)
	if len(uids) != 1 || !strings.Contains(uids[0], "bad-uid.json") {
		t.Errorf("T2 deveria reprovar só bad-uid.json, veio %q", uids)
	}
	names := checkNames(ds, allowedNames())
	for _, want := range []string{
		"gopherscope_bogus_total",
		"gopherscope_findings_total_x",
		"span.gopherscope.step.skipped.bogus",
		"gopherscope.bogus",
	} {
		if !anyContains(names, want) {
			t.Errorf("T3 não reprovou %s", want)
		}
	}
	for _, p := range names {
		if !strings.Contains(p, "bad-name.json") {
			t.Errorf("T3 reprovou fora de bad-name.json: %s", p)
		}
	}
}

// reportCatalog and evidenceFile are the two sources that T4 reads: the catalog of F9 and the closed list of RFC-0014 R14. The test reads
// them itself, not through the generator, so a generator that misses a code cannot pass the check.
const (
	reportCatalog = "../../report/catalog/en-US.json"
	evidenceFile  = "../../integrations/otel/evidence_names.go"
)

// evidencePair is one pair of the closed list of RFC-0014 R14 (evidence_names.go): the finding code, the evidence metric, its unit and
// whether the literal sets Threshold.
type evidencePair struct {
	code, metric, unit string
	threshold          bool
}

// gaugeSpec is the oracle of RFC-0017 R3 for one unit of evidence: the gauge of RFC-0014 §3, the unit of its M3 panel and its decimals.
// A ratio shows "none" with four decimals, never percentunit, because DER-01 gives growth_ratio no ceiling of 1.
type gaugeSpec struct {
	metric, unit string
	decimals     int
}

// wantGauge maps each unit of the evidence list to its gauge (RFC-0017 R3, RFC-0014 §3).
var wantGauge = map[string]gaugeSpec{
	"nanoseconds": {"gopherscope_finding_evidence_duration_seconds", "s", 0},
	"bytes":       {"gopherscope_finding_evidence_size_bytes", "bytes", 0},
	"count":       {"gopherscope_finding_evidence_count", "none", 0},
	"ratio":       {"gopherscope_finding_evidence_ratio", "none", 4},
}

// m3Gauge captures the gauge of an M3 expression: max by (...) (<gauge>{...}).
var m3Gauge = regexp.MustCompile(`^max by \([^)]*\) \((gopherscope_finding_evidence_[a-z_]+)\{`)

// areaFile returns the file of the area of a code (RFC-0017 I4): the prefix before the first dot names the dashboard.
func areaFile(code string) string {
	area, _, _ := strings.Cut(code, ".")
	return "gopherscope-" + area + ".json"
}

// catalogCodes returns the codes of RFC-0017 F9 read from report/catalog/en-US.json: the keys without "/" and without "messages" (22).
func catalogCodes(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(reportCatalog)
	if err != nil {
		t.Fatal(err)
	}
	var cat map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatal(err)
	}
	var out []string
	for k := range cat {
		if k != "messages" && !strings.Contains(k, "/") {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// basicString returns the text of a string literal of the evidence list and fails the test on any other expression.
func basicString(t *testing.T, e ast.Expr) string {
	t.Helper()
	b, ok := e.(*ast.BasicLit)
	if !ok {
		t.Fatalf("evidência com campo que não é texto literal")
	}
	s, err := strconv.Unquote(b.Value)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// evidenceList reads the pairs of evidenceNames from integrations/otel/evidence_names.go with go/parser (RFC-0017 R3, RFC-0014 R14).
func evidenceList(t *testing.T) []evidencePair {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), evidenceFile, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []evidencePair
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "evidenceNames" {
			return true
		}
		if len(vs.Values) != 1 {
			t.Fatal("evidenceNames sem valor único")
		}
		lit, ok := vs.Values[0].(*ast.CompositeLit)
		if !ok {
			t.Fatal("evidenceNames não é um literal")
		}
		for _, el := range lit.Elts {
			e, ok := el.(*ast.CompositeLit)
			if !ok || len(e.Elts) != 4 {
				t.Fatal("elemento de evidenceNames fora do formato (código, métrica, unidade, limiar)")
			}
			id, _ := e.Elts[3].(*ast.Ident)
			out = append(out, evidencePair{
				code:      basicString(t, e.Elts[0]),
				metric:    basicString(t, e.Elts[1]),
				unit:      basicString(t, e.Elts[2]),
				threshold: id != nil && id.Name == "true",
			})
		}
		return false
	})
	if len(out) == 0 {
		t.Fatal("evidenceNames sem pares")
	}
	return out
}

// dashboardByFile returns the dashboard of a file of the folder, and fails the test when the file is missing.
func dashboardByFile(t *testing.T, ds []dashboard, file string) dashboard {
	t.Helper()
	for _, d := range ds {
		if d.file == file {
			return d
		}
	}
	t.Fatalf("dashboard %s ausente de %s", file, dashboardFolder)
	return dashboard{}
}

// rowPanels returns the panels under the row titled code: the panels after it, up to the next row, because the rows of the area files
// are not collapsed (RFC-0017 R3). It reports false when the row is missing.
func rowPanels(d dashboard, code string) ([]panel, bool) {
	var out []panel
	found := false
	for _, p := range d.Panels {
		if p.Type == "row" {
			if found {
				break
			}
			found = p.Title == code
			continue
		}
		if found {
			out = append(out, p)
		}
	}
	return out, found
}

// filtersCode reports whether every target of the panel selects the code by gopherscope_finding_code (RFC-0017 R3).
func filtersCode(p panel, code string) bool {
	if len(p.Targets) == 0 {
		return false
	}
	for _, tg := range p.Targets {
		if !strings.Contains(tg.Expr, `gopherscope_finding_code="`+code+`"`) {
			return false
		}
	}
	return true
}

// targetExpr returns the expression of a panel with one target, and "" for any other shape.
func targetExpr(p panel) string {
	if len(p.Targets) != 1 {
		return ""
	}
	return p.Targets[0].Expr
}

// TestEveryCodeHasPanels checks RFC-0017 T4 (I3, R3): for each code of F9, its row in the dashboard of its area has M1, M2 and L1
// filtering gopherscope_finding_code, and M3 exactly when the code has a pair in the list of RFC-0014 R14.
func TestEveryCodeHasPanels(t *testing.T) {
	ds := loadFolder(t, dashboardFolder)
	pairs := evidenceList(t)
	for _, code := range catalogCodes(t) {
		d := dashboardByFile(t, ds, areaFile(code))
		ps, ok := rowPanels(d, code)
		if !ok {
			t.Errorf("%s: sem row com o código em %s", code, d.file)
			continue
		}
		var m1, m2, l1 bool
		m3 := 0
		for _, p := range ps {
			switch {
			case strings.HasPrefix(p.Title, "M1 "):
				m1 = m1 || filtersCode(p, code)
			case strings.HasPrefix(p.Title, "M2 "):
				m2 = m2 || filtersCode(p, code)
			case strings.HasPrefix(p.Title, "L1 "):
				l1 = l1 || filtersCode(p, code)
			case strings.HasPrefix(p.Title, "M3 "):
				m3++
			}
		}
		if !m1 || !m2 || !l1 {
			t.Errorf("%s: faltam painéis M1 (%t), M2 (%t) ou L1 (%t) filtrando o código", code, m1, m2, l1)
		}
		hasPair := false
		for _, p := range pairs {
			hasPair = hasPair || p.code == code
		}
		if hasPair && m3 == 0 {
			t.Errorf("%s: tem par em RFC-0014 R14 e nenhum painel M3", code)
		}
		if !hasPair && m3 > 0 {
			t.Errorf("%s: sem par em RFC-0014 R14 e com %d painel(is) M3", code, m3)
		}
	}
}

// TestEvidencePanel checks RFC-0017 T4 and R3 (M3): the M3 panels of each code are the gauges of its pairs, one per gauge, with the unit
// of the pair (ratio as "none" with four decimals, never percentunit) and the series split by evidence role, so the threshold series
// only comes from the pairs whose literal sets Threshold (RFC-0014 R14 regra 5).
func TestEvidencePanel(t *testing.T) {
	ds := loadFolder(t, dashboardFolder)
	pairs := evidenceList(t)
	for _, code := range catalogCodes(t) {
		d := dashboardByFile(t, ds, areaFile(code))
		ps, ok := rowPanels(d, code)
		if !ok {
			t.Errorf("%s: sem row", code)
			continue
		}
		want := map[string]gaugeSpec{}
		for _, p := range pairs {
			if p.code != code {
				continue
			}
			w, known := wantGauge[p.unit]
			if !known {
				t.Errorf("%s: unidade %q sem gauge em RFC-0014 §3", code, p.unit)
				continue
			}
			want[w.metric] = w
		}
		seen := map[string]panel{}
		for _, p := range ps {
			if !strings.HasPrefix(p.Title, "M3 ") {
				continue
			}
			expr := targetExpr(p)
			m := m3Gauge.FindStringSubmatch(expr)
			if m == nil {
				t.Errorf("%s: painel M3 %q sem consulta max by de gauge de evidência", code, p.Title)
				continue
			}
			if _, dup := seen[m[1]]; dup {
				t.Errorf("%s: gauge %s repetido em painéis M3", code, m[1])
			}
			seen[m[1]] = p
			if !strings.Contains(expr, `gopherscope_finding_code="`+code+`"`) || !strings.Contains(expr, "gopherscope_evidence_role") {
				t.Errorf("%s: M3 %s sem filtro do código ou sem a separação por papel (série threshold)", code, m[1])
			}
		}
		if len(seen) != len(want) {
			t.Errorf("%s: %d painéis M3 para %d gauges de pares", code, len(seen), len(want))
		}
		for metric, w := range want {
			p, ok := seen[metric]
			if !ok {
				t.Errorf("%s: falta o painel M3 do gauge %s", code, metric)
				continue
			}
			if p.FieldConfig.Defaults.Unit != w.unit {
				t.Errorf("%s: M3 %s com unidade %q, pede %q (RFC-0017 R3)", code, metric, p.FieldConfig.Defaults.Unit, w.unit)
			}
			if w.decimals > 0 && (p.FieldConfig.Defaults.Decimals == nil || *p.FieldConfig.Defaults.Decimals != w.decimals) {
				t.Errorf("%s: M3 %s sem %d casas decimais (RFC-0017 R3)", code, metric, w.decimals)
			}
		}
	}
}

// TestL1Links checks RFC-0017 R4 and T2 on each L1 panel: the trace_id and the exemplar trace id columns link to the Explore of
// ${DS_TEMPO}, so the link never names a datasource outside the three variables.
func TestL1Links(t *testing.T) {
	for _, d := range loadFolder(t, dashboardFolder) {
		for _, p := range flatPanels(d.Panels) {
			if !strings.HasPrefix(p.Title, "L1 ") {
				continue
			}
			linked := map[string]bool{}
			for _, o := range p.FieldConfig.Overrides {
				for _, prop := range o.Properties {
					if prop.ID == "links" && strings.Contains(string(prop.Value), "${DS_TEMPO}") {
						linked[o.Matcher.Options] = true
					}
				}
			}
			for _, column := range []string{"trace_id", "gopherscope_finding_exemplar_trace_id"} {
				if !linked[column] {
					t.Errorf("%s painel %s: coluna %s sem link para ${DS_TEMPO} (RFC-0017 R4)", d.file, p.Title, column)
				}
			}
		}
	}
}
