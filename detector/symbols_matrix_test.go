// File symbols_matrix_test.go checks the catalogs of symbols.go against the rules of RFC-0003 §5 R6: a name matches exactly or by package
// prefix, never by a regular expression, and an entry applies to a Go version only through its bounds (BE-F4-007).

package detector

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestNoRegexpInSymbols: no non-test file of detector/** imports regexp to match a function name (R6).
func TestNoRegexpInSymbols(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == "regexp" {
				t.Errorf("%s importa regexp; o casamento de símbolo é por nome exato ou prefixo (RFC-0003 §5 R6)", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestCatalogNamesSorted: CatalogNames lists the declared catalogs in order, so that symcheck reports them in a stable order.
func TestCatalogNamesSorted(t *testing.T) {
	names := CatalogNames()
	if len(names) == 0 {
		t.Fatal("CatalogNames sem catálogos declarados pelo init de symbols.go")
	}
	if !sort.StringsAreSorted(names) {
		t.Errorf("CatalogNames fora de ordem: %v", names)
	}
}

// TestCoversBounds: Covers names a function only when the entry applies to the version. A bound entry does not apply to a version
// that has no go<major>.<minor> form, and an unbounded entry applies to every version.
func TestCoversBounds(t *testing.T) {
	bounded := SymbolEntry{Exact: "runtime.scanobject", Until: "go1.26"}
	open := SymbolEntry{Exact: "runtime.gcDrain"}
	cases := []struct {
		e    SymbolEntry
		ver  string
		fn   string
		want bool
	}{
		{bounded, "go1.26", "runtime.scanobject", true},
		{bounded, "go1.27", "runtime.scanobject", false},
		{bounded, "devel go1.27", "runtime.scanobject", false},
		{open, "devel go1.27", "runtime.gcDrain", true},
		{SymbolEntry{PkgPrefix: "encoding/json"}, "go1.27", "encoding/json.Marshal", true},
		{SymbolEntry{PkgPrefix: "encoding/json"}, "go1.27", "encoding/jsonx.F", false},
	}
	for _, c := range cases {
		if got := c.e.Covers(c.ver, c.fn); got != c.want {
			t.Errorf("Covers(%s, %s) con %+v = %v; quer %v", c.ver, c.fn, c.e, got, c.want)
		}
	}
}
