// File path.go turns the file of a frame into the path shown in the report: relative to the module, the module cache or GOROOT (RFC-0003 §5 R5, PRJ-07 §3).

package analysis

import (
	"path"
	"strings"
)

// relPath returns the file of a frame as the report shows it (RFC-0003 §5 R5). A file in the module cache keeps the path after
// "/pkg/mod/"; a file of a package under the main module keeps the path from the package directory, which the import path of
// the frame gives (inModule), so the name of the checkout directory does not matter; a file under GOROOT keeps the path after
// "/src/", but only for a package outside the main module that is not package main (outsideMain), so that a checkout under
// GOPATH/src does not leak its directory. Any other absolute path that matches none of these keeps only its base name, so that
// the directory of the build machine does not leave the process (PRJ-07 §3). A relative path is kept as it is.
// Shortcut: a package main without Options.MainPackage (a binary built by go run gives command-line-arguments), and a package
// outside the module, do not tell their directory, so the last occurrence of the module directory is taken; a module path such as
// example.com/app/v2, whose last element is v2, is not recognized and falls to the base name. Upgrade when every build reports
// the import path of its main package and the module directory is always the one of the build (-trimpath).
func relPath(file, pkg string, o Options) string {
	if i := strings.Index(file, "/pkg/mod/"); i >= 0 {
		return file[i+len("/pkg/mod/"):]
	}
	if o.MainModule != "" {
		if rel, ok := inModule(file, pkg, o); ok {
			return rel
		}
	}
	if i := strings.Index(file, "/src/"); i >= 0 && outsideMain(pkg, o) {
		return file[i+len("/src/"):]
	}
	if isAbs(file) {
		return file[strings.LastIndexAny(file, `/\`)+1:]
	}
	return file
}

// inModule returns the path of file below the main module, and false when file is not below it. For a package of the module,
// pkg (or Options.MainPackage for package main; the external test package <pkg>_test takes the directory of <pkg>) gives the
// directory of the file below the module, and the file is kept from there when its path ends with that directory and base name:
// /home/app/build/app/pkg/a.go in example.com/app/pkg gives pkg/a.go, and /src/app/app/x.go in example.com/app/app gives app/x.go,
// whatever the checkout directory is called. A file whose path does not end so gives false. For any other package, the last
// occurrence of the module directory, named after the last element of the module path, gives the path, which keeps nothing above
// the module directory; it gives false when there is no occurrence.
func inModule(file, pkg string, o Options) (string, bool) {
	if pkg == "main" {
		pkg = o.MainPackage
	}
	pkg = strings.TrimSuffix(pkg, "_test")
	if dir, ok := moduleDir(pkg, o.MainModule); ok {
		want := path.Base(file)
		if dir != "" {
			want = dir + "/" + want
		}
		if strings.HasSuffix("/"+file, "/"+want) {
			return want, true
		}
		return "", false
	}
	dir := "/" + path.Base(o.MainModule) + "/"
	last := strings.LastIndex(file, dir)
	if last < 0 {
		return "", false
	}
	return file[last+len(dir):], true
}

// outsideMain reports whether the "/src/" rule of relPath may apply to pkg: pkg is not package main and is not below the main
// module. With no main module, only package main is excluded. A GOPATH/src checkout of the module would otherwise give its own
// directory, whose "/src/" is not the GOROOT one.
func outsideMain(pkg string, o Options) bool {
	if pkg == "main" {
		return false
	}
	if o.MainModule == "" {
		return true
	}
	_, below := moduleDir(strings.TrimSuffix(pkg, "_test"), o.MainModule)
	return !below
}

// moduleDir returns the directory of pkg below the module mod: "" for the module itself, and false when pkg is not under mod.
func moduleDir(pkg, mod string) (string, bool) {
	switch {
	case pkg == mod:
		return "", true
	case hasPathPrefix(pkg, mod):
		return strings.TrimPrefix(pkg, mod+"/"), true
	}
	return "", false
}

// isAbs reports whether file is an absolute path, in the form of Unix ("/src/x.go") or of Windows ("E:/src/x.go", "E:\src\x.go").
func isAbs(file string) bool {
	return strings.HasPrefix(file, "/") || len(file) >= 3 && file[1] == ':' && (file[2] == '/' || file[2] == '\\')
}
