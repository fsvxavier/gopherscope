// File main.go generates the five area dashboards of examples/dashboards/dashboards (RFC-0017 §3, §5 R3 and §5.1) from the catalog of
// RFC-0017 F9 and the evidence list of RFC-0014 R14. The area files are never edited by hand: go generate rewrites them, and
// TestAreaFilesAreGenerated fails when they differ from the output of this program.

// Package main generates the area dashboards of the local stack. It reads report/catalog/en-US.json as JSON and
// integrations/otel/evidence_names.go with go/parser, so it does not import the module (ADR-0026). go generate runs it from
// tools/dashboards/generate.go.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Paths of the sources and of the output, relative to tools/dashboards, the directory where go generate runs. outDir is a variable so
// that the test of main can write into a temporary directory instead of over the committed files.
const (
	catalogPath  = "../../report/catalog/en-US.json"
	evidencePath = "../../integrations/otel/evidence_names.go"
)

var outDir = "../../examples/dashboards/dashboards"

// gridWidth is the number of columns of a Grafana dashboard.
const gridWidth = 24

// areaTitles are the five area dashboards of RFC-0017 §3. The area of a code is the prefix before its first dot (RFC-0017 I4).
var areaTitles = map[string]string{
	"cpu":  "GopherScope CPU",
	"mem":  "GopherScope memory",
	"conc": "GopherScope concurrency",
	"io":   "GopherScope I/O",
	"rt":   "GopherScope runtime",
}

// gauge is the gauge of RFC-0014 §3 that records one unit of evidence, and the unit its M3 panel shows (RFC-0017 R3). A ratio shows
// "none" with four decimals: DER-01 gives growth_ratio no ceiling of 1, so percentunit would clip it.
type gauge struct {
	metric, unit string
	decimals     int
}

// gauges maps each unit of the evidence list to its gauge. A unit without an entry fails the generation, so a new unit cannot pass
// silently.
var gauges = map[string]gauge{
	"nanoseconds": {"gopherscope_finding_evidence_duration_seconds", "s", 0},
	"bytes":       {"gopherscope_finding_evidence_size_bytes", "bytes", 0},
	"count":       {"gopherscope_finding_evidence_count", "none", 0},
	"ratio":       {"gopherscope_finding_evidence_ratio", "none", 4},
}

// evidence is one pair of the closed list of RFC-0014 R14 (evidence_names.go): the finding code, the evidence metric, its unit and
// whether the literal sets Threshold.
type evidence struct {
	code, metric, unit string
	threshold          bool
}

// exploreTrace is the link of a trace id cell to the Explore of the Tempo datasource (RFC-0017 R4). Its format is
// [não verificado: formato da URL do Explore no Grafana 13.3.2]; BE-F5-008 confirms it against the running stack (RFC-0017 §10.1).
const exploreTrace = `/explore?schemaVersion=1&orgId=1&panes={"a":{"datasource":"${DS_TEMPO}","queries":[{"refId":"A","datasource":{"type":"tempo","uid":"${DS_TEMPO}"},"queryType":"traceId","query":"${__value.raw}"}],"range":{"from":"now-6h","to":"now"}}}`

// Datasource references of the three variables of RFC-0017 R1.
var (
	promDS = map[string]string{"type": "prometheus", "uid": "${DS_PROMETHEUS}"}
	lokiDS = map[string]string{"type": "loki", "uid": "${DS_LOKI}"}
)

// codes returns the codes of RFC-0017 F9 in catalogFile, sorted: the keys of the catalog without "/" (subtypes) and without "messages"
// (the message table). It fails when the file does not read or is not a JSON object.
func codes(catalogFile string) ([]string, error) {
	raw, err := os.ReadFile(catalogFile)
	if err != nil {
		return nil, fmt.Errorf("catálogo: %w", err)
	}
	var cat map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("catálogo: %w", err)
	}
	var out []string
	for k := range cat {
		if k != "messages" && !strings.Contains(k, "/") {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}

// strLit returns the text of a string literal of the evidence list.
func strLit(e ast.Expr) (string, error) {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return "", fmt.Errorf("evidência com campo que não é texto literal")
	}
	return strconv.Unquote(b.Value)
}

// pairsOf reads the elements of the literal that initializes evidenceNames. Each element has four fields: the code, the metric, the unit
// and the threshold flag, which must be true or false.
func pairsOf(vs *ast.ValueSpec) ([]evidence, error) {
	if len(vs.Values) != 1 {
		return nil, fmt.Errorf("evidenceNames sem valor único")
	}
	lit, ok := vs.Values[0].(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("evidenceNames não é um literal")
	}
	var out []evidence
	for _, el := range lit.Elts {
		e, ok := el.(*ast.CompositeLit)
		if !ok || len(e.Elts) != 4 {
			return nil, fmt.Errorf("elemento de evidenceNames fora do formato (código, métrica, unidade, limiar)")
		}
		code, err := strLit(e.Elts[0])
		if err != nil {
			return nil, err
		}
		metric, err := strLit(e.Elts[1])
		if err != nil {
			return nil, err
		}
		unit, err := strLit(e.Elts[2])
		if err != nil {
			return nil, err
		}
		id, ok := e.Elts[3].(*ast.Ident)
		if !ok || (id.Name != "true" && id.Name != "false") {
			return nil, fmt.Errorf("limiar de %s/%s não é true nem false", code, metric)
		}
		out = append(out, evidence{code, metric, unit, id.Name == "true"})
	}
	return out, nil
}

// evidencePairs returns the pairs of the closed list of RFC-0014 R14 in source order. It parses the Go file with go/parser, so the
// generator never imports the module. It fails when the file does not parse, has no evidenceNames or has a malformed element.
func evidencePairs(path string) ([]evidence, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("evidências: %w", err)
	}
	var out []evidence
	var found bool
	var bad error
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "evidenceNames" {
			return true
		}
		found = true
		out, bad = pairsOf(vs)
		return false
	})
	if bad != nil {
		return nil, bad
	}
	if !found || len(out) == 0 {
		return nil, fmt.Errorf("evidenceNames ausente em %s", path)
	}
	return out, nil
}

// layout places the panels of a dashboard on the grid, row after row, and keeps the next id.
type layout struct {
	x, y, rowH, last int
}

// id returns the next panel id.
func (l *layout) id() int {
	l.last++
	return l.last
}

// place returns the grid position of a panel of w columns and h rows: it goes to the right of the last panel, or to a new line when it
// does not fit.
func (l *layout) place(w, h int) map[string]int {
	if l.x+w > gridWidth {
		l.x, l.y, l.rowH = 0, l.y+l.rowH, 0
	}
	pos := map[string]int{"h": h, "w": w, "x": l.x, "y": l.y}
	l.x += w
	l.rowH = max(l.rowH, h)
	return pos
}

// row returns the row panel of a code: a full-width line of one row, not collapsed, so that the panels that follow it belong to it in
// the file (RFC-0017 R3).
func (l *layout) row(code string) map[string]any {
	if l.x > 0 {
		l.y += l.rowH
	}
	l.x, l.rowH = 0, 0
	pos := map[string]int{"h": 1, "w": gridWidth, "x": 0, "y": l.y}
	l.y++
	return map[string]any{"id": l.id(), "type": "row", "title": code, "collapsed": false, "gridPos": pos, "panels": []any{}}
}

// spec describes one panel before it is placed on the grid.
type spec struct {
	typ, title string
	w, h       int
	ds         map[string]string
	targets    []any
	fc         map[string]any
}

// add places the panel described by s and returns it as a Grafana panel.
func (l *layout) add(s spec) map[string]any {
	return map[string]any{
		"id":          l.id(),
		"type":        s.typ,
		"title":       s.title,
		"gridPos":     l.place(s.w, s.h),
		"datasource":  s.ds,
		"targets":     s.targets,
		"fieldConfig": s.fc,
	}
}

// promTarget returns a PromQL query; exemplar links the samples to their traces (RFC-0017 R3 and R5).
func promTarget(expr string, exemplar bool) map[string]any {
	return map[string]any{"refId": "A", "datasource": promDS, "expr": expr, "range": true, "exemplar": exemplar}
}

// emptyFC returns a field configuration without units or links.
func emptyFC() map[string]any {
	return map[string]any{"defaults": map[string]any{}, "overrides": []any{}}
}

// unitFC returns the field configuration of an M3 panel: the unit of its gauge and, for a ratio, four decimals (RFC-0017 R3).
func unitFC(g gauge) map[string]any {
	defaults := map[string]any{"unit": g.unit}
	if g.decimals > 0 {
		defaults["decimals"] = g.decimals
	}
	return map[string]any{"defaults": defaults, "overrides": []any{}}
}

// linksFC returns the field configuration of an L1 table: the trace_id and the exemplar trace id columns link to the Explore of
// ${DS_TEMPO} (RFC-0017 R4).
func linksFC() map[string]any {
	field := func(column, title string) map[string]any {
		return map[string]any{
			"matcher": map[string]string{"id": "byName", "options": column},
			"properties": []any{map[string]any{
				"id":    "links",
				"value": []any{map[string]string{"title": title, "url": exploreTrace}},
			}},
		}
	}
	return map[string]any{
		"defaults": map[string]any{},
		"overrides": []any{
			field("trace_id", "Trace of the session"),
			field("gopherscope_finding_exemplar_trace_id", "Trace of the request"),
		},
	}
}

// evidenceUnits returns the distinct units of the pairs of one code, sorted, so that the M3 panels come out in a fixed order.
func evidenceUnits(pairs []evidence) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range pairs {
		if !seen[p.unit] {
			seen[p.unit] = true
			out = append(out, p.unit)
		}
	}
	sort.Strings(out)
	return out
}

// codePanels returns the panels of one code, after its row: M1 (findings by severity over time, with exemplars), M2 (the total), one M3
// per unit of its evidence pairs (RFC-0017 R3) and L1 (the log records with their trace links). A code without pairs has no M3.
func codePanels(l *layout, code string, pairs []evidence) []any {
	selector := fmt.Sprintf(`{job=~"$service", gopherscope_finding_code="%s"}`, code)
	out := []any{
		l.add(spec{
			typ: "timeseries", title: "M1 findings by severity", w: 12, h: 6, ds: promDS,
			targets: []any{promTarget(`sum by (gopherscope_finding_severity) (increase(gopherscope_findings_total`+selector+`[$__rate_interval]))`, true)},
			fc:      emptyFC(),
		}),
		l.add(spec{
			typ: "stat", title: "M2 findings", w: 6, h: 6, ds: promDS,
			targets: []any{promTarget(`sum(gopherscope_findings_total`+selector+`)`, false)},
			fc:      emptyFC(),
		}),
	}
	for _, unit := range evidenceUnits(pairs) {
		g := gauges[unit]
		expr := `max by (gopherscope_evidence_metric, gopherscope_evidence_role) (` + g.metric + selector + `)`
		out = append(out, l.add(spec{
			typ: "timeseries", title: "M3 evidence, " + unit, w: 6, h: 6, ds: promDS,
			targets: []any{promTarget(expr, true)},
			fc:      unitFC(g),
		}))
	}
	logs := map[string]any{
		"refId":      "A",
		"datasource": lokiDS,
		"expr":       fmt.Sprintf(`{service_name=~"$service"} | gopherscope_finding_code="%s"`, code),
		"queryType":  "range",
	}
	out = append(out, l.add(spec{
		typ: "table", title: "L1 log records", w: gridWidth, h: 8, ds: lokiDS,
		targets: []any{logs},
		fc:      linksFC(),
	}))
	return out
}

// templating returns the template variables of RFC-0017 §3: the three datasource variables and service, which lists the jobs of the
// sessions metric and has All valuing .+ (Loki refuses .*).
func templating() []any {
	ds := func(name, label, query string) map[string]any {
		return map[string]any{"name": name, "label": label, "type": "datasource", "query": query, "multi": false, "includeAll": false, "hide": 0}
	}
	return []any{
		ds("DS_PROMETHEUS", "Prometheus", "prometheus"),
		ds("DS_LOKI", "Loki", "loki"),
		ds("DS_TEMPO", "Tempo", "tempo"),
		map[string]any{
			"name": "service", "label": "Service", "type": "query", "datasource": promDS,
			"query": "label_values(gopherscope_sessions_total, job)", "definition": "label_values(gopherscope_sessions_total, job)",
			"refresh": 2, "sort": 1, "multi": true, "includeAll": true, "allValue": ".+",
			"current": map[string]string{"text": "All", "value": "$__all"}, "options": []any{}, "hide": 0,
		},
	}
}

// dashboard returns the area dashboard of area: one row per code of cs, each with its panels (RFC-0017 R3). The pairs of byCode give
// its M3 panels.
func dashboard(area string, cs []string, byCode map[string][]evidence) map[string]any {
	var l layout
	var panels []any
	for _, c := range cs {
		panels = append(panels, l.row(c))
		panels = append(panels, codePanels(&l, c, byCode[c])...)
	}
	return map[string]any{
		"uid":           "gopherscope-" + area,
		"title":         areaTitles[area],
		"description":   "One row per code of the " + area + " area (RFC-0017 §5 R3). Generated by go generate; do not edit.",
		"tags":          []string{"gopherscope"},
		"schemaVersion": 42,
		"editable":      true,
		"timezone":      "browser",
		"time":          map[string]string{"from": "now-6h", "to": "now"},
		"templating":    map[string]any{"list": templating()},
		"panels":        panels,
	}
}

// render returns the five area files, keyed by file name and with their bytes. A code gives one row in the dashboard of its area;
// the evidence pairs give its M3 panels. It fails when a code has no area or an area outside areaTitles, or when a pair has a unit
// without gauge or a code outside the catalog.
func render(cs []string, pairs []evidence) (map[string][]byte, error) {
	byArea := map[string][]string{}
	for _, c := range cs {
		area, _, ok := strings.Cut(c, ".")
		if !ok {
			return nil, fmt.Errorf("código %q sem área (RFC-0017 I4)", c)
		}
		if _, known := areaTitles[area]; !known {
			return nil, fmt.Errorf("código %q fora das áreas de RFC-0017 §3", c)
		}
		byArea[area] = append(byArea[area], c)
	}
	inCatalog := map[string]bool{}
	for _, c := range cs {
		inCatalog[c] = true
	}
	byCode := map[string][]evidence{}
	for _, p := range pairs {
		if !inCatalog[p.code] {
			return nil, fmt.Errorf("par %s/%s de evidence_names.go com código fora do catálogo", p.code, p.metric)
		}
		if _, known := gauges[p.unit]; !known {
			return nil, fmt.Errorf("unidade %q de %s/%s sem gauge (RFC-0014 §3)", p.unit, p.code, p.metric)
		}
		byCode[p.code] = append(byCode[p.code], p)
	}
	files := map[string][]byte{}
	for area := range areaTitles {
		list := byArea[area]
		sort.Strings(list)
		doc, err := json.MarshalIndent(dashboard(area, list, byCode), "", "  ")
		if err != nil {
			return nil, fmt.Errorf("dashboard %s: %w", area, err)
		}
		files["gopherscope-"+area+".json"] = append(doc, '\n')
	}
	return files, nil
}

// run generates the five area files from the catalog and the evidence list, and writes them into dir. It writes nothing when an input
// fails to read, parse or validate.
func run(catalogFile, evidenceFile, dir string) error {
	cs, err := codes(catalogFile)
	if err != nil {
		return err
	}
	pairs, err := evidencePairs(evidenceFile)
	if err != nil {
		return err
	}
	files, err := render(cs, pairs)
	if err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// logFatal reports a failed generation and ends the process. It is a variable so that the test can replace it and check the failure path
// of main, which would otherwise end the test binary.
var logFatal = log.Fatal

// main regenerates the area dashboards of examples/dashboards/dashboards from the catalog and the evidence list.
func main() {
	if err := run(catalogPath, evidencePath, outDir); err != nil {
		logFatal(err)
	}
}
