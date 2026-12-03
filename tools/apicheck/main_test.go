// File main_test.go checks the surface generator (BE-F4-008, PRJ-01 §6): the frozen api/*.txt files match the code, no exported
// declaration leaks an internal or experimental type, every exported declaration has a godoc comment that starts with its name,
// and the generator itself hides what is not exported.

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// repoRoot is the repository root, two levels above this package.
const repoRoot = "../.."

// TestAPISurfaceUnchanged compares the generated surface of every module with the api/ files. A difference fails with the
// instruction to regenerate and justify the change in the PR.
func TestAPISurfaceUnchanged(t *testing.T) {
	files, leaks, err := Generate(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(leaks) > 0 {
		t.Fatalf("surface leaks: %v", leaks)
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(repoRoot, "api", name))
		if err != nil {
			t.Errorf("api/%s: %v; rode make apicheck-update e justifique no PR", name, err)
			continue
		}
		if string(got) != want {
			t.Errorf("api/%s difere da superfície exportada; rode make apicheck-update e justifique no PR\n%s", name, firstDiff(string(got), want))
		}
	}
}

// firstDiff names the first line where two texts differ, for the failure message.
func firstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			return "linha " + strconv.Itoa(i+1) + ":\n  api:    " + a + "\n  código: " + b
		}
	}
	return ""
}

// TestNoInternalLeak checks that no exported declaration of a public package names a type of an internal/ package or of
// golang.org/x/exp/trace (ADR-0007, PRJ-05 §3). Generate reports the leaks it finds; the test fails on the first one.
func TestNoInternalLeak(t *testing.T) {
	_, leaks, err := Generate(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(leaks) > 0 {
		t.Fatalf("exported declarations reference internal or experimental packages:\n%s", strings.Join(leaks, "\n"))
	}
}

// TestEveryExportedHasDoc checks that every exported top-level declaration of every public package has a comment whose first
// word is its name (godoc, PRJ-08 §7, AGENTS.md §7.1). Grouped specs may take the comment of their group when the group has one spec.
func TestEveryExportedHasDoc(t *testing.T) {
	mods, err := Modules(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	var missing []string
	for _, m := range mods {
		pkgs, err := Packages(repoRoot, m)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkgs {
			for _, f := range p.Files {
				for _, d := range f.Decls {
					missing = append(missing, undocumented(p, d)...)
				}
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("exportados sem comentário que comece pelo nome:\n%s", strings.Join(missing, "\n"))
	}
}

// undocumented lists the exported names of one declaration whose comment is missing or does not start with the name.
func undocumented(p Package, d ast.Decl) []string {
	var out []string
	bad := func(name string, doc *ast.CommentGroup) {
		if doc == nil || !strings.HasPrefix(doc.Text(), name) {
			out = append(out, p.ImportPath+": "+name)
		}
	}
	switch d := d.(type) {
	case *ast.FuncDecl:
		if !d.Name.IsExported() || (d.Recv != nil && !recvExported(d.Recv.List[0].Type)) {
			return nil
		}
		bad(d.Name.Name, d.Doc)
	case *ast.GenDecl:
		for _, s := range d.Specs {
			switch s := s.(type) {
			case *ast.TypeSpec:
				if s.Name.IsExported() {
					bad(s.Name.Name, specDoc(d, s.Doc, 1))
				}
			case *ast.ValueSpec:
				for _, n := range s.Names {
					if n.IsExported() {
						bad(n.Name, specDoc(d, s.Doc, len(d.Specs)))
					}
				}
			}
		}
	}
	return out
}

// specDoc returns the comment of a spec, or the comment of its group when the group holds a single spec.
func specDoc(d *ast.GenDecl, own *ast.CommentGroup, specs int) *ast.CommentGroup {
	if own != nil {
		return own
	}
	if specs == 1 {
		return d.Doc
	}
	return nil
}

// TestSurfaceHidesUnexported checks the generator on a synthetic package: unexported functions, types, fields and interface
// methods do not reach the surface, and a method of an unexported type is left out.
func TestSurfaceHidesUnexported(t *testing.T) {
	dir := t.TempDir()
	src := `package demo

// Visible is exported.
type Visible struct {
	Name string
	secret int
}

// Shape is exported.
type Shape interface {
	Area() float64
	area() float64
}

// Run is exported.
func Run(v Visible) error { return nil }

func hidden() {}

// hiddenT is unexported.
type hiddenT struct{}

// Method is on an unexported type and must stay out.
func (hiddenT) Method() {}

// Max is exported.
const Max = 3

var debug = true
`
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(dir, "demo.go"), nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	text, leaks := Surface([]Package{{ImportPath: "example.com/demo", Files: []*ast.File{f}, Fset: fset}})
	if len(leaks) != 0 {
		t.Fatalf("leaks = %v, want none", leaks)
	}
	for _, want := range []string{"# package example.com/demo", "type Visible struct", "Name string", "type Shape interface", "Area() float64", "func Run(v Visible) error", "const Max = 3"} {
		if !strings.Contains(text, want) {
			t.Errorf("surface lacks %q:\n%s", want, text)
		}
	}
	for _, bad := range []string{"secret", "area()", "hidden", "hiddenT", "Method", "debug", "//"} {
		if strings.Contains(text, bad) {
			t.Errorf("surface has unexported or comment text %q:\n%s", bad, text)
		}
	}
}

// TestLeakDetected checks that a leak through an exported signature is reported, and an unexported one is not.
func TestLeakDetected(t *testing.T) {
	src := `package demo

import (
	"example.com/m/internal/x"
	tr "golang.org/x/exp/trace"
)

// Leak returns an internal type.
func Leak() *x.T { return nil }

// Trace takes an experimental type.
func Trace(r *tr.Reader) {}

func hidden() *x.T { return nil }
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(dir, "demo.go"), nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	_, leaks := Surface([]Package{{ImportPath: "example.com/demo", Files: []*ast.File{f}, Fset: fset}})
	if len(leaks) != 2 {
		t.Fatalf("leaks = %v, want 2 (Leak and Trace, not hidden)", leaks)
	}
}

// TestModulesDiscovered checks that the root and the nine satellites are the modules of the release.
func TestModulesDiscovered(t *testing.T) {
	mods, err := Modules(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, m := range mods {
		names[m.Name] = true
	}
	for _, want := range []string{"gopherscope", "adapters-gin", "adapters-echo", "exporters-pdf", "integrations-otel", "cmd-gopherscope"} {
		if !names[want] {
			t.Errorf("module %s not discovered; got %v", want, names)
		}
	}
	if len(mods) != 10 {
		t.Errorf("modules = %d, want 10 (root + 9 satellites)", len(mods))
	}
}
