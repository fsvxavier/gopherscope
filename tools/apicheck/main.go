// File main.go is apicheck, the generator and checker of the exported surface of every module of gopherscope (BE-F4-008, PRJ-01 §6).
// It reads the Go source with go/parser, prints the exported declarations of each public package in a
// normalized form (no comments, no bodies, no unexported fields) and writes them to api/<módulo>.txt, one file per module. With
// -update it rewrites the files; without it, it exits 1 when a file differs, so the surface changes only with a reviewed update.
//
// The tool uses only the standard library (go/parser, go/printer, go/build), so it adds no dependency to the root module
// (PRJ-05 §3). The surface is syntactic: it names the declarations as written, it does not resolve types across packages.

package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// satelliteRoots are the directories whose go.mod files are the satellite modules of the release (ADR-0002, ADR-0017). Examples
// and tests/live are not released, so they are not listed.
var satelliteRoots = []string{"adapters", "exporters", "integrations", "cmd"}

// skipDirs are the directories that never hold public packages: internal/ is not importable outside the module (Go rule), tools/
// is development tooling, tests/ and examples/ are separate modules or fixtures, and the rest is documentation or metadata.
var skipDirs = map[string]bool{
	"internal": true, "tools": true, "tests": true, "examples": true, "testdata": true,
	"Arch": true, "docs": true, ".git": true, ".claude": true, ".github": true, "vendor": true, "api": true,
}

// Module is one Go module of the release, with the file under api/ that holds its surface.
type Module struct {
	// Name is the file name under api/ without extension: "gopherscope" for the root, "adapters-gin" for adapters/gin.
	Name string
	// Dir is the module directory, relative to the repository root ("." for the root).
	Dir string
	// Path is the module path from go.mod.
	Path string
}

// Modules returns the root module and the satellite modules of the release, in a deterministic order.
func Modules(root string) ([]Module, error) {
	mods := []Module{{Name: "gopherscope", Dir: ".", Path: "github.com/fsvxavier/gopherscope"}}
	for _, base := range satelliteRoots {
		entries, err := os.ReadDir(filepath.Join(root, base))
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := path.Join(base, e.Name())
			gomod := filepath.Join(root, dir, "go.mod")
			if _, err := os.Stat(gomod); err != nil {
				continue
			}
			mp, err := modulePath(gomod)
			if err != nil {
				return nil, err
			}
			mods = append(mods, Module{Name: strings.ReplaceAll(dir, "/", "-"), Dir: dir, Path: mp})
		}
	}
	return mods, nil
}

// modulePath reads the module line of a go.mod file.
func modulePath(gomod string) (string, error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("%s: sem diretiva module", gomod)
}

// Package is one public package of a module: its import path and the parsed files that build with the default tags.
type Package struct {
	ImportPath string
	Files      []*ast.File
	Fset       *token.FileSet
}

// Packages lists the public packages of the module in dir (relative to root). Nested modules and the directories in skipDirs are
// not walked; the root module skips the satellites because each has its own go.mod.
func Packages(root string, m Module) ([]Package, error) {
	base := filepath.Join(root, m.Dir)
	var out []Package
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != base {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
				return filepath.SkipDir
			}
		}
		pkg, err := parseDir(p, m.Path, base)
		if err != nil {
			return err
		}
		if pkg != nil {
			out = append(out, *pkg)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ImportPath < out[j].ImportPath })
	return out, err
}

// parseDir parses the files of one directory that build with the default tags and are not tests. It returns nil when the directory
// holds no such files.
func parseDir(dir, modPath, modBase string) (*Package, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	name := ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		ok, err := build.Default.MatchFile(dir, e.Name())
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if name == "" {
			name = f.Name.Name
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, nil
	}
	rel, err := filepath.Rel(modBase, dir)
	if err != nil {
		return nil, err
	}
	imp := modPath
	if rel != "." {
		imp = modPath + "/" + filepath.ToSlash(rel)
	}
	return &Package{ImportPath: imp, Files: files, Fset: fset}, nil
}

// Surface returns the normalized exported surface of the packages: a header per package, then one block per exported declaration,
// sorted by kind and name so that a moved declaration does not move the others.
func Surface(pkgs []Package) (string, []string) {
	var buf bytes.Buffer
	var leaks []string
	for _, p := range pkgs {
		fmt.Fprintf(&buf, "# package %s\n", p.ImportPath)
		var blocks []struct{ key, text string }
		for _, f := range p.Files {
			imports := importNames(f)
			for _, d := range f.Decls {
				for _, b := range declBlocks(p.Fset, d) {
					blocks = append(blocks, struct{ key, text string }{b.key, b.text})
				}
				if leak := leakOf(p.ImportPath, d, imports); leak != "" {
					leaks = append(leaks, leak)
				}
			}
		}
		sort.SliceStable(blocks, func(i, j int) bool { return blocks[i].key < blocks[j].key })
		for _, b := range blocks {
			buf.WriteString(b.text)
			buf.WriteString("\n")
		}
		buf.WriteString("\n")
	}
	return buf.String(), leaks
}

type block struct{ key, text string }

// declBlocks returns the exported blocks of one declaration. A type keeps only its exported fields and interface methods; a value
// spec keeps only its exported names.
func declBlocks(fset *token.FileSet, d ast.Decl) []block {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if !d.Name.IsExported() {
			return nil
		}
		if d.Recv != nil && len(d.Recv.List) > 0 && !recvExported(d.Recv.List[0].Type) {
			return nil
		}
		fn := *d
		fn.Body = nil
		fn.Doc = nil
		key := "func " + d.Name.Name
		if d.Recv != nil {
			key = "method " + recvName(d.Recv.List[0].Type) + "." + d.Name.Name
		}
		return []block{{key, printNode(fset, &fn)}}
	case *ast.GenDecl:
		var out []block
		for _, s := range d.Specs {
			switch s := s.(type) {
			case *ast.TypeSpec:
				if !s.Name.IsExported() {
					continue
				}
				ts := *s
				ts.Doc, ts.Comment = nil, nil
				ts.Type = exportedOnly(s.Type)
				out = append(out, block{"type " + s.Name.Name, "type " + printNode(fset, &ts) + "\n"})
			case *ast.ValueSpec:
				names := exportedNames(s.Names)
				if len(names) == 0 {
					continue
				}
				kind := "var"
				if d.Tok == token.CONST {
					kind = "const"
				}
				for _, n := range names {
					// Each exported name is its own block, with the type and the value written in its spec.
					vs := ast.ValueSpec{Names: []*ast.Ident{n}, Type: s.Type, Values: s.Values}
					out = append(out, block{kind + " " + n.Name, kind + " " + printNode(fset, &vs) + "\n"})
				}
			}
		}
		return out
	}
	return nil
}

func exportedNames(ids []*ast.Ident) []*ast.Ident {
	var out []*ast.Ident
	for _, id := range ids {
		if id.IsExported() {
			out = append(out, id)
		}
	}
	return out
}

// exportedOnly returns a copy of the type expression without unexported struct fields and interface methods.
func exportedOnly(t ast.Expr) ast.Expr {
	switch t := t.(type) {
	case *ast.StructType:
		st := &ast.StructType{Struct: t.Struct, Fields: &ast.FieldList{Opening: t.Fields.Opening, Closing: t.Fields.Closing}}
		for _, f := range t.Fields.List {
			if len(f.Names) == 0 {
				if embeddedExported(f.Type) {
					st.Fields.List = append(st.Fields.List, &ast.Field{Type: f.Type, Tag: f.Tag})
				}
				continue
			}
			names := exportedNames(f.Names)
			if len(names) == 0 {
				continue
			}
			st.Fields.List = append(st.Fields.List, &ast.Field{Names: names, Type: f.Type, Tag: f.Tag})
		}
		return st
	case *ast.InterfaceType:
		it := &ast.InterfaceType{Interface: t.Interface, Methods: &ast.FieldList{Opening: t.Methods.Opening, Closing: t.Methods.Closing}}
		for _, m := range t.Methods.List {
			if len(m.Names) == 0 || m.Names[0].IsExported() {
				it.Methods.List = append(it.Methods.List, m)
			}
		}
		return it
	}
	return t
}

// embeddedExported reports whether an embedded field's type name is exported.
func embeddedExported(t ast.Expr) bool {
	switch t := t.(type) {
	case *ast.StarExpr:
		return embeddedExported(t.X)
	case *ast.Ident:
		return t.IsExported()
	case *ast.SelectorExpr:
		return t.Sel.IsExported()
	case *ast.IndexExpr:
		return embeddedExported(t.X)
	}
	return false
}

func recvExported(t ast.Expr) bool {
	return recvBase(t).IsExported()
}

func recvName(t ast.Expr) string {
	return recvBase(t).Name
}

// recvBase returns the type identifier of a receiver, after the pointer and the type parameters.
func recvBase(t ast.Expr) *ast.Ident {
	switch t := t.(type) {
	case *ast.StarExpr:
		return recvBase(t.X)
	case *ast.IndexExpr:
		return recvBase(t.X)
	case *ast.IndexListExpr:
		return recvBase(t.X)
	case *ast.Ident:
		return t
	}
	return &ast.Ident{Name: "?"}
}

func printNode(fset *token.FileSet, n any) string {
	var buf bytes.Buffer
	cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	if err := cfg.Fprint(&buf, fset, n); err != nil {
		return fmt.Sprintf("<erro: %v>", err)
	}
	return strings.TrimRight(buf.String(), "\n")
}

// importNames maps the local name of each import of f to its path.
func importNames(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		name := path.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		out[name] = p
	}
	return out
}

// forbidden reports whether an import path is internal to gopherscope or is the experimental trace package (ADR-0007).
func forbidden(p string) bool {
	return strings.Contains(p, "/internal/") || strings.HasSuffix(p, "/internal") || p == "golang.org/x/exp/trace" ||
		strings.HasPrefix(p, "golang.org/x/exp/trace/")
}

// leakOf reports a reference from the exported part of a declaration to a forbidden package, or "" when there is none.
func leakOf(pkg string, d ast.Decl, imports map[string]string) string {
	var found string
	check := func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || found != "" {
			return found == ""
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if p, ok := imports[id.Name]; ok && forbidden(p) && sel.Sel.IsExported() {
			found = fmt.Sprintf("%s: %s.%s referencia %s", pkg, id.Name, sel.Sel.Name, p)
		}
		return true
	}
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Name.IsExported() {
			ast.Inspect(d.Type, check)
			if d.Recv != nil {
				ast.Inspect(d.Recv, check)
			}
		}
	case *ast.GenDecl:
		for _, s := range d.Specs {
			if ts, ok := s.(*ast.TypeSpec); ok && ts.Name.IsExported() {
				ast.Inspect(exportedOnly(ts.Type), check)
			}
		}
	}
	return found
}

// Generate returns the surface of every module of the release (file name under api/ -> content), and the leaks found.
func Generate(root string) (map[string]string, []string, error) {
	mods, err := Modules(root)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]string{}
	var leaks []string
	for _, m := range mods {
		pkgs, err := Packages(root, m)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", m.Dir, err)
		}
		text, l := Surface(pkgs)
		out[m.Name+".txt"] = text
		leaks = append(leaks, l...)
	}
	catalog, err := os.ReadFile(filepath.Join(root, "report", "catalog", "en-US.json"))
	if err != nil {
		return nil, nil, err
	}
	codes, err := CodesJSON(catalog)
	if err != nil {
		return nil, nil, err
	}
	out["codes.txt"] = strings.Join(codes, "\n") + "\n"
	return out, leaks, nil
}

func main() {
	update := flag.Bool("update", false, "reescreve api/*.txt com a superfície atual")
	root := flag.String("root", ".", "raiz do repositório")
	flag.Parse()
	files, leaks, err := Generate(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "apicheck:", err)
		os.Exit(2)
	}
	if len(leaks) > 0 {
		fmt.Fprintln(os.Stderr, "apicheck: símbolo exportado referencia pacote interno ou x/exp/trace:")
		for _, l := range leaks {
			fmt.Fprintln(os.Stderr, "  ", l)
		}
		os.Exit(1)
	}
	apiDir := filepath.Join(*root, "api")
	if *update {
		if err := os.MkdirAll(apiDir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "apicheck:", err)
			os.Exit(2)
		}
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(apiDir, name), []byte(text), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "apicheck:", err)
				os.Exit(2)
			}
		}
		_, _ = fmt.Fprintf(os.Stderr, "apicheck: %d arquivos em api/ atualizados\n", len(files))
		return
	}
	bad := 0
	for name, text := range files {
		got, err := os.ReadFile(filepath.Join(apiDir, name))
		if err != nil {
			fmt.Fprintf(os.Stderr, "apicheck: api/%s: %v (rode make apicheck-update e justifique no PR)\n", name, err)
			bad++
			continue
		}
		if string(got) != text {
			fmt.Fprintf(os.Stderr, "apicheck: api/%s difere da superfície atual; rode make apicheck-update e justifique no PR\n", name)
			bad++
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
	_, _ = fmt.Fprintf(os.Stderr, "apicheck: %d módulos conferem com api/\n", len(files))
}

// CodesJSON is the code list of the catalog: the keys of the English catalog, sorted. The three language catalogs must carry the
// same keys (RFC-0015 §4.1); TestCodesFrozen checks that.
func CodesJSON(catalog []byte) ([]string, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(catalog, &m); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}
