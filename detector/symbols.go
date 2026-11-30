// File symbols.go declares the catalogs of the runtime and library functions a detector looks for, by Go
// version. A name matches exactly or by package prefix, never by regular expression (RFC-0003 §5 R6; PRJ-12 §2 V9).

package detector

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fsvxavier/gopherscope/analysis"
)

// SymbolEntry is one function that a catalog looks for. Exact matches a function name in full, such as
// "runtime.gcBgMarkWorker". PkgPrefix matches every function of a package at a path boundary, so
// "encoding/json" matches "encoding/json.Marshal" but not "encoding/jsonx.F". Since and Until bound the Go
// versions where the entry applies, as "go1.26"; both are inclusive and compared by major and minor version,
// so go1.26.3 belongs to the go1.26 line. An empty bound is open.
type SymbolEntry struct {
	Exact     string
	PkgPrefix string
	Since     string
	Until     string
}

// symbolCatalogs holds the entries of each catalog by name.
var symbolCatalogs = map[string][]SymbolEntry{}

// DeclareSymbols declares the catalog name with its entries. It panics when name is already declared, when
// an entry sets neither Exact nor PkgPrefix, or when a bound is not a "go<major>.<minor>" version, because
// these are programming errors. Call it from init only, as Register (no lock: shortcut, upgrade when catalogs
// are declared while a session runs).
func DeclareSymbols(name string, entries ...SymbolEntry) {
	if _, dup := symbolCatalogs[name]; dup {
		panic(fmt.Sprintf("detector: symbol catalog %q declared twice", name))
	}
	for _, e := range entries {
		if e.Exact == "" && e.PkgPrefix == "" {
			panic(fmt.Sprintf("detector: symbol catalog %q has an entry with neither Exact nor PkgPrefix", name))
		}
		for _, bound := range []string{e.Since, e.Until} {
			if _, ok := parseGoVersion(bound); bound != "" && !ok {
				panic(fmt.Sprintf("detector: symbol catalog %q has the bad version %q", name, bound))
			}
		}
	}
	symbolCatalogs[name] = append([]SymbolEntry(nil), entries...)
}

// Catalog is the set of entries declared under one name. Read it with Symbols and turn it into a matcher
// with Matcher.
type Catalog struct {
	entries []SymbolEntry
}

// Symbols returns the catalog declared as name. It panics when name was never declared.
func Symbols(name string) Catalog {
	entries, ok := symbolCatalogs[name]
	if !ok {
		panic(fmt.Sprintf("detector: symbol catalog %q not declared", name))
	}
	return Catalog{entries: entries}
}

// CatalogNames returns the names of the declared catalogs, sorted, so that a tool such as symcheck reports them in a stable order.
func CatalogNames() []string {
	names := make([]string, 0, len(symbolCatalogs))
	for name := range symbolCatalogs {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Entries returns a copy of the entries of the catalog, in the order they were declared.
func (c Catalog) Entries() []SymbolEntry {
	return append([]SymbolEntry(nil), c.entries...)
}

// Covers reports whether the entry names the function fn for goVersion: it applies to goVersion under the same rule as Matcher (an
// entry with bounds needs a go<major>.<minor> version that its bounds include), and fn matches its name. Example: an entry with
// Until "go1.26" covers runtime.scanobject for go1.26.3, and does not cover it for go1.27.
func (e SymbolEntry) Covers(goVersion, fn string) bool {
	return e.AppliesTo(goVersion) && matches(fn, e)
}

// AppliesTo reports whether the entry applies to goVersion: an entry without bounds applies to every version, and an entry with bounds
// applies only to a go<major>.<minor> version that its bounds include.
func (e SymbolEntry) AppliesTo(goVersion string) bool {
	if e.Since == "" && e.Until == "" {
		return true
	}
	line, known := parseGoVersion(goVersion)
	return known && applies(line, e)
}

// Matcher returns a matcher for the samples whose stack has a frame named by an entry that applies to
// goVersion, such as "go1.27". An entry with a bound applies only when goVersion is a "go<major>.<minor>"
// version, so for any other goVersion (a development build, for example) only the entries without bounds
// apply. The entries are chosen when Matcher is called.
func (c Catalog) Matcher(goVersion string) analysis.Matcher {
	line, known := parseGoVersion(goVersion)
	var use []SymbolEntry
	for _, e := range c.entries {
		if (e.Since == "" && e.Until == "") || (known && applies(line, e)) {
			use = append(use, e)
		}
	}
	return func(s analysis.StackSample) bool {
		for _, f := range s.Stack {
			for _, e := range use {
				if matches(f.Function, e) {
					return true
				}
			}
		}
		return false
	}
}

// matches reports whether the function name fn is named by e.
func matches(fn string, e SymbolEntry) bool {
	if e.Exact != "" && fn == e.Exact {
		return true
	}
	if e.PkgPrefix == "" {
		return false
	}
	pkg := pkgOf(fn)
	return pkg == e.PkgPrefix || strings.HasPrefix(pkg, e.PkgPrefix+"/")
}

// pkgOf returns the import path of a function name such as "encoding/json.(*Encoder).Encode": the text
// before the first "." after the last "/". So "github.com/x/y.F" gives "github.com/x/y", and "main.main"
// gives "main".
func pkgOf(fn string) string {
	start := strings.LastIndex(fn, "/") + 1
	if i := strings.Index(fn[start:], "."); i >= 0 {
		return fn[:start+i]
	}
	return fn
}

// applies reports whether the bounds of e include the release line v.
func applies(v [2]int, e SymbolEntry) bool {
	if e.Since != "" {
		since, _ := parseGoVersion(e.Since)
		if !atMost(since, v) {
			return false
		}
	}
	if e.Until != "" {
		until, _ := parseGoVersion(e.Until)
		if !atMost(v, until) {
			return false
		}
	}
	return true
}

// atMost reports whether the release line a is at or before the release line b.
func atMost(a, b [2]int) bool {
	return a[0] < b[0] || (a[0] == b[0] && a[1] <= b[1])
}

// parseGoVersion reads "go<major>.<minor>" with an optional patch and returns the release line as
// {major, minor}. It returns false for any other text, such as "go1.26rc1" or "devel go1.27".
func parseGoVersion(v string) ([2]int, bool) {
	rest, ok := strings.CutPrefix(v, "go")
	if !ok {
		return [2]int{}, false
	}
	parts := strings.SplitN(rest, ".", 3)
	if len(parts) < 2 {
		return [2]int{}, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return [2]int{}, false
	}
	return [2]int{major, minor}, true
}

// init declares the catalogs of the category rules of cpu (RFC-0004 §5 R2, R3 and R5). They name libraries, so they sit beside the
// matcher that reads them. gopkg.in/yaml.v3 is left out: pkgOf cuts a function name at the first dot of its last path element, so
// gopkg.in/yaml.v3.Marshal reads as package gopkg.in/yaml and never matches a PkgPrefix. Shortcut: yaml.v3 unmatched, upgrade with a
// pkgOf that reads the version element (RFC-0004 §10.1, 2026-11-26).
func init() {
	// reflect is part of serialization, and is also the catalog of the reflect_share evidence of R2.
	DeclareSymbols("reflect", SymbolEntry{PkgPrefix: "reflect"})
	DeclareSymbols("serialization",
		SymbolEntry{PkgPrefix: "encoding/json"}, SymbolEntry{PkgPrefix: "encoding/xml"}, SymbolEntry{PkgPrefix: "encoding/gob"},
		SymbolEntry{PkgPrefix: "reflect"},
		SymbolEntry{PkgPrefix: "github.com/json-iterator/go"}, SymbolEntry{PkgPrefix: "github.com/goccy/go-json"},
		SymbolEntry{PkgPrefix: "github.com/bytedance/sonic"}, SymbolEntry{PkgPrefix: "google.golang.org/protobuf"},
	)
	// regex: the compile entry points of R3, by exact name.
	DeclareSymbols("regex",
		SymbolEntry{Exact: "regexp.Compile"}, SymbolEntry{Exact: "regexp.MustCompile"},
		SymbolEntry{Exact: "regexp.compile"}, SymbolEntry{Exact: "regexp/syntax.Parse"},
	)
	// logging: the log packages and the known libraries of R5. fmt.Sprintf and fmt.Fprintf are not entries: with a log frame in the
	// stack the sample already matches here, and alone they are not logging (TestSprintfOutsideLog).
	DeclareSymbols("logging",
		SymbolEntry{PkgPrefix: "log"}, SymbolEntry{PkgPrefix: "go.uber.org/zap"},
		SymbolEntry{PkgPrefix: "github.com/rs/zerolog"}, SymbolEntry{PkgPrefix: "github.com/sirupsen/logrus"},
	)
	// gc: the collector functions of R4, by exact name. Each one exists in go1.26 and go1.27 (checked in the Go 1.26.5 and 1.27.4
	// sources), so no entry carries a version bound. gcAssistAlloc is in the rule but was not sampled in the recorded profiles.
	DeclareSymbols("gc",
		SymbolEntry{Exact: "runtime.gcBgMarkWorker"}, SymbolEntry{Exact: "runtime.gcAssistAlloc"},
		SymbolEntry{Exact: "runtime.gcDrain"}, SymbolEntry{Exact: "runtime.bgsweep"},
	)
	// malloc: the allocation entry point, counted apart from gc as the cost of allocating (R4).
	DeclareSymbols("malloc", SymbolEntry{Exact: "runtime.mallocgc"})
}
