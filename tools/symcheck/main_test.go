// File main_test.go checks symcheck: that a declared symbol which no recorded profile of a supported version names is reported
// (TestSymcheckFindsStale), that the real catalogs name a function in every version (TestSymbolsPresentPerVersion, R6), and that the
// command exits 0 on the real tree (TestSymcheckReal).

package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/detector"
)

// testVersions are the supported versions of ADR-0012 (the go1.X form of the file names).
var testVersions = []string{"go1.26", "go1.27"}

// loadAll reads the recorded profiles of the module for testVersions once per test that needs them.
func loadAll(t *testing.T) map[string]map[string]bool {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	funcs, err := loadFunctions(root, testVersions)
	if err != nil {
		t.Fatal(err)
	}
	return funcs
}

// TestSymbolsPresentPerVersion (R6): every declared entry names a function of at least one recorded profile of each version it applies
// to. An entry with no version bound must appear in every version; a bound entry only in the versions its bounds cover.
func TestSymbolsPresentPerVersion(t *testing.T) {
	funcs := loadAll(t)
	miss := missingSymbols(realCatalogs(), testVersions, funcs)
	for _, m := range miss {
		t.Errorf("catálogo %s: %s não aparece em nenhum perfil gravado de %s", m.catalog, m.entry, m.version)
	}
}

// TestSymcheckFindsStale: a catalog with a symbol that no profile names is reported for each version, and check exits 1 with the
// catalog, the symbol and the version in its output.
func TestSymcheckFindsStale(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	cats := map[string][]detector.SymbolEntry{"stale": {{Exact: "runtime.noSuchFunction"}}}
	var out bytes.Buffer
	code := check(&out, root, cats, testVersions)
	if code != 1 {
		t.Fatalf("check = %d; quer 1", code)
	}
	for _, want := range []string{"stale", "runtime.noSuchFunction", "go1.26", "go1.27"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("saída sem %q:\n%s", want, out.String())
		}
	}
}

// TestSymcheckReal: symcheck over the real catalogs and the recorded profiles exits 0.
func TestSymcheckReal(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := check(&out, root, realCatalogs(), testVersions); code != 0 {
		t.Fatalf("check = %d; quer 0:\n%s", code, out.String())
	}
}
