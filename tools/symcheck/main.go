// File main.go checks that each symbol of the detector catalogs is named by a recorded profile of each supported Go version
// (RFC-0003 §5 R6). The profiles are read with the analysis package, the only one that reads pprof (ADR-0003, ADR-0007).

package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// supportedVersions are the Go versions the recorded profiles must cover (ADR-0012 and the CI matrix), in the go1.X form of the names.
var supportedVersions = []string{"go1.26", "go1.27"}

// notSampled are the standard-library entries that no recorded cobaia calls, with the reason. A name no profile shows cannot be checked
// per version, so it is listed as unchecked and does not fail the gate until a cobaia calls it (BE-F4-007). The list is kept short on
// purpose: an entry here is a gap of the test bench, not an exception to R6.
var notSampled = map[string]string{
	"encoding/xml/...": "nenhuma cobaia usa encoding/xml",
	"encoding/gob/...": "nenhuma cobaia usa encoding/gob",
}

// missing is one catalog entry that applies to a version and that no recorded profile of that version names.
type missing struct {
	catalog string
	entry   string
	version string
}

// moduleRoot returns the directory of the nearest go.mod above the working directory.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod não encontrado acima de %s", dir)
		}
		dir = parent
	}
}

// loadFunctions reads every recorded pprof of the module whose name carries one of versions, and returns for each version the set of
// function names its profiles show, in any frame of any stack. A file name is <prog>[.fixed].<kind>[.first].<go1.X>.pprof; a name
// without a kind segment (the fixtures of analysis/testdata/gen) is not a recorded profile and is skipped.
func loadFunctions(root string, versions []string) (map[string]map[string]bool, error) {
	funcs := map[string]map[string]bool{}
	for _, v := range versions {
		funcs[v] = map[string]bool{}
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		base := d.Name()
		if !strings.HasSuffix(base, ".pprof") {
			return nil
		}
		stem := strings.TrimSuffix(base, ".pprof")
		i := strings.LastIndex(stem, ".go1.")
		if i < 0 {
			return nil
		}
		ver := stem[i+1:]
		set, ok := funcs[ver]
		if !ok {
			return nil
		}
		fields := strings.Split(stem[:i], ".")
		kindAt := 1
		if len(fields) > 1 && fields[1] == "fixed" {
			kindAt = 2
		}
		if len(fields) <= kindAt {
			return nil
		}
		kind := report.Kind(fields[kindAt])
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b, err := analysis.Load([]analysis.Input{{Kind: kind, Name: base, Data: data}},
			analysis.Meta{GoVersion: ver, Uptime: time.Hour}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		view, ok := b.View(kind)
		if !ok {
			return fmt.Errorf("%s: o perfil não tem visão do tipo %s", path, kind)
		}
		view.Match(func(s analysis.StackSample) bool {
			for _, f := range s.Stack {
				set[f.Function] = true
			}
			return false
		})
		return nil
	})
	return funcs, err
}

// missingSymbols returns each entry of cats that applies to a version of versions, that no function of funcs[version] names, and that
// gates the check: a runtime or standard-library name that a cobaia can show. The order is the catalog name, the declaration order of
// its entries, and the version order.
func missingSymbols(cats map[string][]detector.SymbolEntry, versions []string, funcs map[string]map[string]bool) []missing {
	var out []missing
	for _, m := range absent(cats, versions, funcs) {
		if !thirdParty(m.entry) && notSampled[m.entry] == "" {
			out = append(out, m)
		}
	}
	return out
}

// absent returns each entry of cats that applies to a version of versions and that no function of funcs[version] names, in the order of
// missingSymbols, whether or not it gates the check.
func absent(cats map[string][]detector.SymbolEntry, versions []string, funcs map[string]map[string]bool) []missing {
	var out []missing
	names := make([]string, 0, len(cats))
	for name := range cats {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		for _, e := range cats[name] {
			for _, v := range versions {
				if !e.AppliesTo(v) || namedBy(funcs[v], e, v) {
					continue
				}
				out = append(out, missing{catalog: name, entry: describe(e), version: v})
			}
		}
	}
	return out
}

// thirdParty reports whether the entry named by desc (as describe writes it) is in a package outside the standard library: the first
// element of its import path has a dot, as go.uber.org or github.com do. A runtime or standard-library name has no dot there.
func thirdParty(desc string) bool {
	pkg := strings.TrimSuffix(desc, "/...")
	first, _, _ := strings.Cut(pkg, "/")
	if !strings.Contains(pkg, "/") {
		first, _, _ = strings.Cut(pkg, ".")
	}
	return strings.Contains(first, ".")
}

// namedBy reports whether some function of set is named by e for version v.
func namedBy(set map[string]bool, e detector.SymbolEntry, v string) bool {
	for fn := range set {
		if e.Covers(v, fn) {
			return true
		}
	}
	return false
}

// describe names an entry as it is written in its catalog: the exact name, or the package prefix with "/...".
func describe(e detector.SymbolEntry) string {
	if e.Exact != "" {
		return e.Exact
	}
	return e.PkgPrefix + "/..."
}

// uncheckedReason says why an entry is listed as not checked: a third-party package, or a standard-library name in notSampled.
func uncheckedReason(desc string) string {
	if r := notSampled[desc]; r != "" {
		return r
	}
	return "biblioteca de terceiros: os perfis do banco de cobaias não a usam"
}

// realCatalogs returns the catalogs that the detectors declare in detector/symbols.go, by name.
func realCatalogs() map[string][]detector.SymbolEntry {
	cats := map[string][]detector.SymbolEntry{}
	for _, name := range detector.CatalogNames() {
		cats[name] = detector.Symbols(name).Entries()
	}
	return cats
}

// check reads the recorded profiles of root for versions and writes to w each missing entry. It returns 0 when every entry is named
// in every version it applies to, 1 when some are missing, and 2 when the profiles cannot be read.
func check(w io.Writer, root string, cats map[string][]detector.SymbolEntry, versions []string) int {
	funcs, err := loadFunctions(root, versions)
	if err != nil {
		_, _ = fmt.Fprintf(w, "symcheck: %v\n", err)
		return 2
	}
	for _, m := range absent(cats, versions, funcs) {
		if thirdParty(m.entry) || notSampled[m.entry] != "" {
			_, _ = fmt.Fprintf(w, "não conferido em %s: %s (catálogo %s): %s\n", m.version, m.entry, m.catalog, uncheckedReason(m.entry))
		}
	}
	miss := missingSymbols(cats, versions, funcs)
	for _, m := range miss {
		_, _ = fmt.Fprintf(w, "catálogo %s: %s não aparece em nenhum perfil gravado de %s (ver docs/go-versions.md)\n", m.catalog, m.entry, m.version)
	}
	if len(miss) > 0 {
		return 1
	}
	_, _ = fmt.Fprintf(w, "symcheck: %d catálogos conferidos em %s\n", len(cats), strings.Join(versions, ", "))
	return 0
}

// main runs check over the real catalogs and the recorded profiles of the module, and exits with its code.
func main() {
	root, err := moduleRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(check(os.Stdout, root, realCatalogs(), supportedVersions)) //nolint:forbidigo // the check is a command: its report goes to the terminal
}
