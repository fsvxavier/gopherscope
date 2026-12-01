// File names.go derives the names that the dashboards may cite (RFC-0017 §4.2) from the source of the module: the string constants of
// integrations/otel/catalog.go, and the instruments of metrics.go, which give each metric its kind and its unit. Only the closed list
// of names that come from the stack, not from the module, is written by hand.

package dashboards

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// catalogPath and metricsPath are the sources of the names, relative to this package (RFC-0017 §4.2). They are variables so that a test
// can point them at a missing file and check that allowedNames fails.
var (
	catalogPath = "../../integrations/otel/catalog.go"
	metricsPath = "../../integrations/otel/metrics.go"
)

// closedNames is the closed list of RFC-0017 §4.2 that does not come from the module: the names of the spanmetrics connector and the
// labels that the stack adds. Any other name fails the check of names (T3).
var closedNames = []string{
	"traces_span_metrics_duration_seconds_bucket",
	"traces_span_metrics_calls_total",
	"le", "job", "instance", "span_name", "status_code", "service_name", "detected_level", "trace_id", "span_id",
}

// instrumentKinds maps each constructor of metrics.go to the kind of the metric it creates.
var instrumentKinds = map[string]string{
	"Int64Counter":     "counter",
	"Float64Histogram": "histogram",
	"Float64Gauge":     "gauge",
}

// instrument is one metric of metrics.go: its name in the catalog, its kind and its unit.
type instrument struct {
	name, kind, unit string
}

// allowedNames returns the closed list of names the dashboards may cite. It panics when the sources cannot be read: a missing catalog
// is a broken checkout, and the check must not pass over an empty list.
func allowedNames() map[string]bool {
	names, err := namesFrom(catalogPath, metricsPath)
	if err != nil {
		panic(err)
	}
	return names
}

// namesFrom returns the names of RFC-0017 §4.2 computed from the catalog file and the metrics file. Attribute constants (attr*) give
// the label names (dots become underscores) and the TraceQL names (span.<name>); span constants (span*) give the span names. It fails
// when a file does not parse or a metric has no catalog value or no unit, so a moved file never passes as an empty catalog.
func namesFrom(catalogFile, metricsFile string) (map[string]bool, error) {
	consts, err := catalogConsts(catalogFile)
	if err != nil {
		return nil, err
	}
	insts, err := instruments(metricsFile, consts)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, n := range closedNames {
		names[n] = true
	}
	for _, in := range insts {
		for _, n := range promNames(in) {
			names[n] = true
		}
	}
	for id, v := range consts {
		switch {
		case strings.HasPrefix(id, "attr"):
			names[strings.ReplaceAll(v, ".", "_")] = true
			names["span."+v] = true
		case strings.HasPrefix(id, "span"):
			names[v] = true
		}
	}
	return names, nil
}

// catalogConsts reads the string constants of a Go file with go/parser and returns them keyed by identifier.
func catalogConsts(path string) (map[string]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}
	out := map[string]string{}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, s := range g.Specs {
			vs := s.(*ast.ValueSpec)
			for i, id := range vs.Names {
				if i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok {
					continue
				}
				v, err := strconv.Unquote(lit.Value)
				if err != nil {
					continue
				}
				out[id.Name] = v
			}
		}
	}
	return out, nil
}

// instruments returns the instruments created in the metrics file. Each one gives the metric name through its first argument (a
// constant of the catalog), its kind through the constructor and its unit through metric.WithUnit.
func instruments(path string, consts map[string]string) ([]instrument, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	var out []instrument
	var bad error
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		kind, ok := instrumentKinds[sel.Sel.Name]
		if !ok || len(call.Args) == 0 {
			return true
		}
		id, ok := call.Args[0].(*ast.Ident)
		if !ok {
			return true
		}
		name, ok := consts[id.Name]
		if !ok {
			bad = fmt.Errorf("metrics: %s não tem valor no catálogo", id.Name)
			return false
		}
		unit, ok := unitOf(call)
		if !ok {
			bad = fmt.Errorf("metrics: %s sem metric.WithUnit com literal", id.Name)
			return false
		}
		out = append(out, instrument{name: name, kind: kind, unit: unit})
		return true
	})
	return out, bad
}

// unitOf returns the literal of the metric.WithUnit option among the arguments of a constructor call. It reports false when there is
// no such option or its value is not a string literal.
func unitOf(call *ast.CallExpr) (string, bool) {
	for _, a := range call.Args {
		w, ok := a.(*ast.CallExpr)
		if !ok {
			continue
		}
		s, ok := w.Fun.(*ast.SelectorExpr)
		if !ok || s.Sel.Name != "WithUnit" || len(w.Args) != 1 {
			continue
		}
		lit, ok := w.Args[0].(*ast.BasicLit)
		if !ok {
			return "", false
		}
		u, err := strconv.Unquote(lit.Value)
		return u, err == nil
	}
	return "", false
}

// promNames applies the rules of RFC-0017 §4.2 to one instrument. The name has its dots turned into underscores and the unit suffix
// of the backend (s gives _seconds, By gives _bytes; 1 and braced units give none). A counter ends in _total; a histogram gives the
// _bucket, _sum and _count series. Example: gopherscope.session.duration (histogram, s) gives gopherscope_session_duration_seconds_bucket.
func promNames(in instrument) []string {
	base := strings.ReplaceAll(in.name, ".", "_") + unitSuffix(in.unit)
	switch in.kind {
	case "counter":
		return []string{base + "_total"}
	case "histogram":
		return []string{base + "_bucket", base + "_sum", base + "_count"}
	}
	return []string{base}
}

// unitSuffix returns the suffix that the Prometheus translation adds for a unit of DER-01 (RFC-0014 §3).
func unitSuffix(unit string) string {
	switch unit {
	case "s":
		return "_seconds"
	case "By":
		return "_bytes"
	}
	return ""
}
