// File archtest_test.go enforces the dependency rules of PRJ-05 §3 (RFC-0001 §3.2, ADR-0017 §9, ADR-0018 §6) on the module tree, and proves each rule with a fixture that breaks it.

package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// TestRules runs every rule on the real repository and expects no violation.
func TestRules(t *testing.T) {
	t.Parallel()
	if v := checkRules(t, "../.."); len(v) > 0 {
		t.Errorf("violações no módulo real:\n%s", strings.Join(v, "\n"))
	}
}

// TestFixturesViolate proves each rule: the fixture breaks it, so the rule must report at least one violation with its prefix.
func TestFixturesViolate(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, rule string }{
		{"r1_extdep", "r1"},
		{"r2_framework", "r2"},
		{"r2_otel", "r2"},
		{"r3_detector", "r3"},
		{"r3_render", "r3"},
		{"r4_trace", "r4"},
		{"r4_profile", "r4"},
		{"r5_banned", "r5"},
		{"r5_gomod", "r5"},
		{"r5_apd", "r5"},
		{"r6_sql", "r6"},
		{"r6_vendor", "r6"},
		{"r6_httpclient", "r6"},
		{"r6_live", "r6"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := checkRules(t, filepath.Join("testdata", c.name))
			for _, line := range v {
				if strings.HasPrefix(line, c.rule+":") {
					return
				}
			}
			t.Errorf("fixture %s não violou %s; violações: %q", c.name, c.rule, v)
		})
	}
}

// TestBannedListComplete keeps the r5 list equal to the seven libraries of ADR-0018 §3.
func TestBannedListComplete(t *testing.T) {
	want := []string{
		"github.com/shopspring/decimal",
		"github.com/ericlagergren/decimal",
		"github.com/govalues/decimal",
		"github.com/alpacahq/alpacadecimal",
		"github.com/db47h/decimal",
		"github.com/robaho/fixed",
		"github.com/Rhymond/go-money",
	}
	if strings.Join(bannedDecimal, ",") != strings.Join(want, ",") {
		t.Errorf("lista de r5 diverge de ADR-0018 §3: %q", bannedDecimal)
	}
}

// TestRulesAllModules writes a repository with a root module and a satellite module that breaks r5, and expects r5 to fire in the satellite.
func TestRulesAllModules(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/fsvxavier/gopherscope\n\ngo 1.26\n")
	writeFile(t, filepath.Join(dir, "doc.go"), "// File doc.go is the root package of the temporary repository.\n\npackage gopherscope\n")
	writeFile(t, filepath.Join(dir, "adapters", "sat", "go.mod"), "module example.com/sat\n\ngo 1.26\n\nrequire github.com/shopspring/decimal v1.0.0\n")
	writeFile(t, filepath.Join(dir, "adapters", "sat", "sat.go"), "// File sat.go is a satellite module that may import its framework but not a banned library.\n\npackage sat\n\nimport _ \"github.com/gin-gonic/gin\"\n")
	writeFile(t, filepath.Join(dir, "adapters", "sat", "sat_test.go"), "// File sat_test.go imports a banned library in a test file of the satellite.\n\npackage sat\n\nimport _ \"github.com/shopspring/decimal\"\n")

	v := checkRules(t, dir)
	var r5, r2 int
	for _, line := range v {
		if strings.HasPrefix(line, "r5:") && strings.Contains(line, "adapters/sat") {
			r5++
		}
		if strings.HasPrefix(line, "r2:") {
			r2++
		}
	}
	if r5 == 0 {
		t.Errorf("r5 não disparou no módulo satélite; violações: %q", v)
	}
	if r2 != 0 {
		t.Errorf("r2 disparou fora do módulo raiz: %q", v)
	}
}

// TestAllowedImports proves the exceptions of the rules: imports that look forbidden but are allowed where the rules name them must produce no violation.
func TestAllowedImports(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/fsvxavier/gopherscope\n\ngo 1.26\n")
	writeFile(t, filepath.Join(dir, "doc.go"), "// File doc.go is the root package of the temporary repository.\n\npackage gopherscope\n")
	writeFile(t, filepath.Join(dir, "analysis", "a.go"), "// File a.go imports pprof/profile, allowed in analysis (r4).\n\npackage analysis\n\nimport _ \"github.com/google/pprof/profile\"\n")
	writeFile(t, filepath.Join(dir, "tracex", "t.go"), "// File t.go imports x/exp/trace, allowed in tracex (r4).\n\npackage tracex\n\nimport _ \"golang.org/x/exp/trace\"\n")
	writeFile(t, filepath.Join(dir, "detector", "cpu", "c.go"), "// File c.go imports analysis, which detector/** may do (r3).\n\npackage cpu\n\nimport _ \"github.com/fsvxavier/gopherscope/analysis\"\n")
	writeFile(t, filepath.Join(dir, "pkg", "decimal", "d.go"), "// File d.go imports apd, allowed in pkg/decimal (r5).\n\npackage decimal\n\nimport _ \"github.com/cockroachdb/apd/v3\"\n")
	writeFile(t, filepath.Join(dir, "pkg", "db", "db.go"), "// File db.go imports infrastructure, allowed in a pkg/ wrapper (r6).\n\npackage db\n\nimport (\n\t_ \"database/sql\"\n\t_ \"github.com/redis/go-redis/v9\"\n)\n")
	writeFile(t, filepath.Join(dir, "cmd", "gopherscope", "pkg", "httpclient", "c.go"), "// File c.go builds the outbound HTTP client, allowed in cmd/gopherscope/pkg/httpclient (r6).\n\npackage httpclient\n\nimport \"net/http\"\n\n// New returns a client.\nfunc New() *http.Client { return http.DefaultClient }\n")

	// r1 fires for the third-party imports in the root module, so only r3 to r6 are checked here.
	for _, line := range checkRules(t, dir) {
		if !strings.HasPrefix(line, "r1:") {
			t.Errorf("violação inesperada: %s", line)
		}
	}
}

// writeFile creates path and its parents with content, failing the test on error.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// bannedDecimal lists the decimal libraries that ADR-0018 §3 forbids in any package, test, fixture or go.mod.
var bannedDecimal = []string{
	"github.com/shopspring/decimal",
	"github.com/ericlagergren/decimal",
	"github.com/govalues/decimal",
	"github.com/alpacahq/alpacadecimal",
	"github.com/db47h/decimal",
	"github.com/robaho/fixed",
	"github.com/Rhymond/go-money",
}

// apdPath is the only decimal library allowed, and only inside pkg/decimal (ADR-0018 §2).
const apdPath = "github.com/cockroachdb/apd/v3"

// vendorPrefixes lists infrastructure drivers, clients and SDKs that only a wrapper in pkg/ may import (ADR-0017 §11).
var vendorPrefixes = []string{
	"database/sql",
	"github.com/jackc/pgx",
	"github.com/lib/pq",
	"github.com/go-sql-driver/mysql",
	"gorm.io/",
	"github.com/redis/go-redis",
	"github.com/go-redis/redis",
	"github.com/bradfitz/gomemcache",
	"github.com/segmentio/kafka-go",
	"github.com/IBM/sarama",
	"github.com/rabbitmq/amqp091-go",
	"github.com/aws/aws-sdk-go",
	"cloud.google.com/go/",
	"github.com/Azure/azure-sdk-for-go",
	"github.com/minio/minio-go",
	"go.mongodb.org/mongo-driver",
	"github.com/nats-io/nats.go",
}

// httpFrameworks lists the HTTP frameworks that only adapters/<name> may import (ADR-0002).
var httpFrameworks = []string{
	"github.com/gin-gonic/gin",
	"github.com/labstack/echo",
	"github.com/gofiber/fiber",
	"github.com/valyala/fasthttp",
}

// listedPkg is the subset of `go list -json` that the rules read.
type listedPkg struct {
	ImportPath   string
	Dir          string
	Standard     bool
	Imports      []string
	TestImports  []string
	XTestImports []string
}

// checkRules applies the rules to every module under root and returns the violations, one per line, as "<rule>: <package> importa <import>" (or "r5: go.mod ..."), sorted and without duplicates.
// r1 and r2 apply to the module at root only (the root module, PRJ-05 §3); r3, r4, r5 and r6 apply to every module under root.
func checkRules(t *testing.T, root string) []string {
	t.Helper()
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatalf("checkRules: %v", err)
	}
	seen := map[string]bool{}
	var out []string
	add := func(lines []string) {
		for _, v := range lines {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	for _, mod := range findModules(t, abs) {
		modPath, gomod := readGoMod(t, filepath.Join(mod, "go.mod"))
		rel := relTo(abs, mod)
		add(checkGoMod(rel, gomod))
		for _, p := range listPackages(t, mod) {
			add(checkPackage(abs, mod == abs, modPath, p))
		}
	}
	add(checkHTTPClient(t, abs))
	sort.Strings(out)
	return out
}

// findModules returns the directories under root that hold a go.mod, skipping testdata, hidden directories and vendor.
func findModules(t *testing.T, root string) []string {
	t.Helper()
	var mods []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "go.mod" {
			mods = append(mods, filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("findModules: %v", err)
	}
	return mods
}

// readGoMod returns the module path declared in gomod and the text of the file.
func readGoMod(t *testing.T, gomod string) (string, string) {
	t.Helper()
	data, err := os.ReadFile(gomod)
	if err != nil {
		t.Fatalf("readGoMod: %v", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`), string(data)
		}
	}
	t.Fatalf("readGoMod: %s sem diretiva module", gomod)
	return "", ""
}

// checkGoMod applies r5 to the require directives of go.mod: a banned library may not be a direct requirement.
func checkGoMod(rel, gomod string) []string {
	var out []string
	for _, req := range directRequires(gomod) {
		for _, banned := range bannedDecimal {
			if under(req, banned) {
				out = append(out, "r5: "+joinRel(rel, "go.mod")+" requer "+req+" diretamente")
			}
		}
	}
	// A module outside examples/ never replaces a path into examples/: examples depend on the library, not the reverse (RFC-0016 R8).
	if !under(rel, "examples") {
		for _, line := range strings.Split(gomod, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "replace") && strings.Contains(line, "=> ") && strings.Contains(line, "examples/") {
				out = append(out, "r7: "+joinRel(rel, "go.mod")+" substitui um caminho em examples/")
			}
		}
	}
	return out
}

// directRequires returns the module paths of the require directives of gomod that are not marked // indirect.
func directRequires(gomod string) []string {
	var out []string
	inBlock := false
	for _, line := range strings.Split(gomod, "\n") {
		line = strings.TrimSpace(line)
		if line == "require (" {
			inBlock = true
			continue
		}
		if inBlock && line == ")" {
			inBlock = false
			continue
		}
		var spec string
		switch {
		case inBlock:
			spec = line
		case strings.HasPrefix(line, "require "):
			spec = strings.TrimPrefix(line, "require ")
		}
		if spec == "" || strings.HasPrefix(spec, "//") || strings.Contains(spec, "// indirect") {
			continue
		}
		if f := strings.Fields(spec); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}

// listEntry is the listing of one module, run once by whichever test or prefetch asks first (see listPackages).
type listEntry struct {
	once sync.Once
	pkgs []listedPkg
	err  error
}

// listCache maps a module directory to its listEntry, so that each directory is scanned once and shared by the tests that read it.
var listCache sync.Map

// entryOf returns the listEntry of mod, and runs its listing the first time only.
func entryOf(mod string) *listEntry {
	v, _ := listCache.LoadOrStore(mod, &listEntry{})
	e := v.(*listEntry)
	e.once.Do(func() { e.pkgs, e.err = scanPackages(mod) })
	return e
}

// listPackages returns the packages of mod from listCache, failing the test when the listing failed.
func listPackages(t *testing.T, mod string) []listedPkg {
	t.Helper()
	e := entryOf(mod)
	if e.err != nil {
		t.Fatalf("go list em %s: %v", mod, e.err)
	}
	return e.pkgs
}

// scanPackages reads the packages of mod from its source files, without go list: each directory of mod that holds .go files is a
// package, and its imports are read with go/parser. Every file counts, whatever its build constraints, because the rules read the
// whole source; go list takes seconds on the file system of the checkout, and the imports are all this check needs. The directories
// of nested modules, testdata, vendor and hidden directories are skipped, as go list ./... and findModules skip them.
func scanPackages(mod string) ([]listedPkg, error) {
	type scanned struct{ imports, test, xtest []string }
	dirs := map[string]*scanned{}
	err := filepath.WalkDir(mod, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != mod && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || hasGoMod(path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		sc := dirs[dir]
		if sc == nil {
			sc = &scanned{}
			dirs[dir] = sc
		}
		isTest := strings.HasSuffix(path, "_test.go")
		for _, imp := range f.Imports {
			ip, _ := strconv.Unquote(imp.Path.Value)
			switch {
			case isTest && strings.HasSuffix(f.Name.Name, "_test"):
				sc.xtest = append(sc.xtest, ip)
			case isTest:
				sc.test = append(sc.test, ip)
			default:
				sc.imports = append(sc.imports, ip)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	pkgs := make([]listedPkg, 0, len(dirs))
	for dir, sc := range dirs {
		pkgs = append(pkgs, listedPkg{ImportPath: dir, Dir: dir, Imports: sc.imports, TestImports: sc.test, XTestImports: sc.xtest})
	}
	return pkgs, nil
}

// hasGoMod reports whether dir holds a go.mod, that is, whether it is the root of another module.
func hasGoMod(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil
}

// checkPackage applies r1 to r6 to the imports of one package; rel is its directory relative to the checked root.
func checkPackage(root string, isRootModule bool, modPath string, p listedPkg) []string {
	rel := relTo(root, p.Dir)
	first := strings.SplitN(rel, "/", 2)[0]
	var out []string
	imports := append(append(append([]string{}, p.Imports...), p.TestImports...), p.XTestImports...)
	for _, imp := range imports {
		// go list -test suffixes an import of the package under test with " [pkg.test]".
		if f := strings.Fields(imp); len(f) > 0 && f[0] != "C" {
			out = append(out, checkImport(rel, first, isRootModule, modPath, f[0])...)
		}
	}
	return out
}

// checkImport returns the violations of one import of the package at rel.
func checkImport(rel, first string, isRootModule bool, modPath, imp string) []string {
	var out []string
	bad := func(rule string) { out = append(out, rule+": "+rel+" importa "+imp) }

	if isRootModule && !isStd(imp) && !under(imp, modPath) &&
		!under(imp, "github.com/google/pprof/profile") && !under(imp, "golang.org/x/exp/trace") {
		bad("r1")
	}
	if isRootModule && (anyUnder(imp, httpFrameworks) || under(imp, "go.opentelemetry.io")) {
		bad("r2")
	}
	if first == "detector" && (under(imp, modPath+"/collector") || under(imp, modPath+"/httpapi") || under(imp, modPath+"/render")) {
		bad("r3")
	}
	if under(imp, "golang.org/x/exp/trace") && first != "tracex" {
		bad("r4")
	}
	if under(imp, "github.com/google/pprof/profile") && first != "analysis" {
		bad("r4")
	}
	if anyUnder(imp, bannedDecimal) || (under(imp, apdPath) && !under(rel, "pkg/decimal")) {
		bad("r5")
	}
	// examples/ represents the code of the user, so r6 does not apply there (RFC-0016 I5, ADR-0021 item 5).
	if anyUnder(imp, vendorPrefixes) && !inPkg(rel) && first != "examples" {
		bad("r6")
	}
	return out
}

// checkHTTPClient applies the outbound-HTTP half of r6: no non-test file outside cmd/gopherscope/pkg/httpclient uses http.Client, http.Get, http.Post or http.DefaultClient.
// The live tests have their own wrappers under tests/live/pkg/ (ADR-0022; AGENTS.md §3): there the HTTP client of the backends of the
// dashboards stack is allowed, as the driver of the database is (BE-F5-008, tests/live/pkg/stack).
func checkHTTPClient(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel := relTo(root, path)
		if strings.HasPrefix(rel, "cmd/gopherscope/pkg/httpclient/") || strings.HasPrefix(rel, "tests/live/pkg/") || strings.HasPrefix(rel, "examples/") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("checkHTTPClient: %v", err)
		}
		local := httpLocalName(f)
		if local == "" {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok || x.Name != local {
				return true
			}
			switch sel.Sel.Name {
			case "Client", "Get", "Post", "DefaultClient":
				out = append(out, "r6: "+rel+" usa "+local+"."+sel.Sel.Name+" fora de cmd/gopherscope/pkg/httpclient")
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("checkHTTPClient: %v", err)
	}
	return out
}

// httpLocalName returns the name under which f imports net/http, or "" when it does not.
func httpLocalName(f *ast.File) string {
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != "net/http" {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return "http"
	}
	return ""
}

// relTo returns the slash-separated path of target relative to base, or "." for base itself.
func relTo(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return target
	}
	return filepath.ToSlash(rel)
}

// joinRel joins a relative directory and a file name, using "." as the root directory.
func joinRel(rel, name string) string {
	if rel == "." {
		return name
	}
	return rel + "/" + name
}

// inPkg reports whether rel is pkg or lies under a pkg/ directory, where infrastructure wrappers live.
func inPkg(rel string) bool {
	return rel == "pkg" || strings.HasPrefix(rel, "pkg/") || strings.Contains(rel, "/pkg/")
}

// isStd reports whether imp belongs to the standard library, by the usual rule that its first path element has no dot.
func isStd(imp string) bool {
	return !strings.Contains(strings.SplitN(imp, "/", 2)[0], ".")
}

// under reports whether path is prefix or lies below it, comparing whole path elements.
func under(path, prefix string) bool {
	prefix = strings.TrimSuffix(prefix, "/")
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// anyUnder reports whether path is under any of the prefixes.
func anyUnder(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if under(path, p) {
			return true
		}
	}
	return false
}

// TestTraceImportOnlyInTracex (T7, ADR-0007 §2) lists the packages whose direct imports, tests included, name golang.org/x/exp/trace,
// and expects exactly tracex. The direct imports are checked, not the transitive ones: a package that imports tracex depends on the
// experimental package through tracex, and that is allowed.
func TestTraceImportOnlyInTracex(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	// The import lines are read from the files with go/parser, not with go list: a listing takes seconds on the checkout's file system,
	// and this check needs only the imports. Every file counts, tests and every build tag included; testdata and hidden directories
	// are skipped, and so is vendor.
	importers := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == "golang.org/x/exp/trace" {
				importers[relTo(root, filepath.Dir(path))] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(importers) != 1 || !importers["tracex"] {
		t.Errorf("golang.org/x/exp/trace importado por %v; want apenas tracex", importers)
	}
}

// TestSatelliteSwept proves that r6 reaches the satellite modules under the root, such as tests/live: the fixture r6_live puts the
// Postgres driver in a package of the satellite outside its pkg/ wrapper, and the violation must name that satellite path.
func TestSatelliteSwept(t *testing.T) {
	t.Parallel()
	for _, line := range checkRules(t, filepath.Join("testdata", "r6_live")) {
		if strings.HasPrefix(line, "r6: tests/live/leak") {
			return
		}
	}
	t.Errorf("r6 não alcançou o satélite tests/live")
}

// TestLiveHTTPWrapper proves the HTTP half of r6 in the satellite tests/live: the fixture r6_live_http has an http.Client in
// tests/live/pkg/stack (allowed, a wrapper) and another in tests/live/leak (outside pkg/), so only the second may be reported.
func TestLiveHTTPWrapper(t *testing.T) {
	t.Parallel()
	var leak bool
	for _, line := range checkRules(t, filepath.Join("testdata", "r6_live_http")) {
		switch {
		case strings.HasPrefix(line, "r6: tests/live/leak"):
			leak = true
		case strings.Contains(line, "tests/live/pkg/"):
			t.Errorf("wrapper tests/live/pkg/ reprovado: %s", line)
		}
	}
	if !leak {
		t.Errorf("r6 não reprovou o http.Client de tests/live/leak, fora de pkg/")
	}
}

// TestNoOTelInRoot is the explicit check of ADR-0016 for BE-F3-009: the root module imports no go.opentelemetry.io package, so the
// events of WithObserver are the only bridge to OpenTelemetry. The rule r2 of checkRules reports it; this test names the case.
func TestNoOTelInRoot(t *testing.T) {
	t.Parallel()
	for _, line := range checkRules(t, "../..") {
		if strings.Contains(line, "go.opentelemetry.io") {
			t.Errorf("root module imports OpenTelemetry: %s", line)
		}
	}
}
