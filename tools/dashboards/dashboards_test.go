// File dashboards_test.go checks the Grafana dashboards of examples/dashboards/dashboards without starting Grafana (RFC-0017 §9 T1, T2, T3,
// T5 and T8). The JSON is read with the standard library, into the types below. Each check returns the problems it finds, so the
// negative fixtures of testdata prove that every check fails for its own reason and only for that one.

package dashboards

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	{"O8", []string{`histogram_quantile(0.95, sum by (le, span_name, gopherscope_profile_kind) (rate(traces_span_metrics_duration_seconds_bucket{span_name=~"gopherscope.collect|gopherscope.analyze"}[$__rate_interval])))`}},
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
	Title      string   `json:"title"`
	Type       string   `json:"type"`
	Datasource *dsRef   `json:"datasource"`
	Targets    []target `json:"targets"`
	Links      []link   `json:"links"`
	Panels     []panel  `json:"panels"`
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
