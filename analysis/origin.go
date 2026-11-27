// File origin.go holds Options, the import path of a function, and the origin of each frame, which says whether it is runtime, user, stdlib or dependency (RFC-0003 §5 R2, ADR-0005).

package analysis

import (
	"runtime/debug"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// readBuildInfo is debug.ReadBuildInfo; a variable so that the tests can stub it.
var readBuildInfo = debug.ReadBuildInfo

// Options are the facts that classify the frames of a profile: the main module path, the import path of the main package (the
// directory of package main, RFC-0003 §5 R5; "" when unknown), the extra user package prefixes, and the warm-up time of the process
// (RFC-0003 §5 R2, R5, R11).
type Options struct {
	MainModule   string
	MainPackage  string
	UserPackages []string
	Warmup       time.Duration
	// Exclude takes out of the analysis the samples for which it is true (RFC-0003 §5 R7); nil keeps every sample.
	Exclude Matcher
	// MaskedKeys are the label keys whose values Load masks before any profile is read (RFC-0012 §5 R5); nil masks nothing.
	MaskedKeys []string
	// MaxProfileBytes is the largest profile Load reads (RFC-0012 §5 R9); a larger one is skipped with a warning. Zero reads every size.
	MaxProfileBytes int64
}

// MainModuleFromBuildInfo returns the module path of the running binary, read from debug.ReadBuildInfo().Main.Path, or "" when the
// binary carries no build information. Shortcut: a binary built without module support gives "", so every package is then
// classified by the other rules.
func MainModuleFromBuildInfo() string {
	bi, ok := readBuildInfo()
	if !ok {
		return ""
	}
	return bi.Main.Path
}

// MainPackageFromBuildInfo returns the import path of the main package of the running binary, read from debug.ReadBuildInfo().Path,
// or "" when the binary carries no build information. It is the Options.MainPackage that gives the directory of the functions of
// package main (relPath). Shortcut: a binary built by go run has command-line-arguments as its path, which is outside the main
// module, so package main falls back to the last occurrence of the module directory.
func MainPackageFromBuildInfo() string {
	bi, ok := readBuildInfo()
	if !ok {
		return ""
	}
	return bi.Path
}

// pkgPath returns the import path of the package of a function name as pprof gives it. The path ends before the receiver or the
// type arguments, which start at the first '(' or '[', and then at the first dot after the last slash, so "pkg.(*T).M" gives "pkg"
// and "example.com/app/pkg.F[go.shape.int]" gives "example.com/app/pkg". Shortcut: a dot inside the last element of the path
// (such as "gopkg.in/yaml.v2") is taken as the start of the name, so that package gets a shorter path than its own.
func pkgPath(function string) string {
	head := function
	if i := strings.IndexAny(function, "(["); i >= 0 {
		head = function[:i]
	}
	slash := strings.LastIndex(head, "/")
	dot := strings.Index(head[slash+1:], ".")
	if dot < 0 {
		return head
	}
	return head[:slash+1+dot]
}

// originOf classifies the function by the import path of its package, applying the four rules of RFC-0003 §5 R2 in this order:
// runtime, user, stdlib, dependency. The order matters: internal/runtime/maps is runtime by rule 1, although its first element
// has no dot and rule 3 would call it stdlib. A package main with no module is user (R2, "pacote main sem módulo"). The stdlib rule
// is a heuristic of the first path element having no dot. The external test package <pkg>_test takes the origin of <pkg>
// (RFC-0003 §10.1, 2026-11-26), so a function in leak_test is user when leak is the main module.
func originOf(function string, o Options) report.Origin {
	pkg := strings.TrimSuffix(pkgPath(function), "_test")
	switch {
	case pkg == "runtime" || strings.HasPrefix(pkg, "runtime/") || strings.HasPrefix(pkg, "internal/runtime/"):
		return report.OriginRuntime
	case pkg == "main" || hasPathPrefix(pkg, o.MainModule) || anyPathPrefix(pkg, o.UserPackages):
		return report.OriginUser
	case !strings.Contains(firstElem(pkg), "."):
		return report.OriginStdlib
	}
	return report.OriginDependency
}

// hasPathPrefix reports whether pkg is prefix or lies under it, comparing whole path elements, so that example.com/app2
// is not under example.com/app. An empty prefix matches nothing.
func hasPathPrefix(pkg, prefix string) bool {
	return prefix != "" && (pkg == prefix || strings.HasPrefix(pkg, prefix+"/"))
}

// anyPathPrefix reports whether hasPathPrefix holds for one of the prefixes.
func anyPathPrefix(pkg string, prefixes []string) bool {
	for _, p := range prefixes {
		if hasPathPrefix(pkg, p) {
			return true
		}
	}
	return false
}

// firstElem returns the first element of an import path: "encoding" for "encoding/json".
func firstElem(pkg string) string {
	first, _, _ := strings.Cut(pkg, "/")
	return first
}
