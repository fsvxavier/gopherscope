// File path.go turns the file of a frame into the path shown in the report: relative to the module, the module cache or GOROOT (RFC-0003 §5 R5, PRJ-07 §3).

package analysis

import (
	"path"
	"strings"
)

// relPath returns the file of a frame as the report shows it (RFC-0003 §5 R5). A file in the module cache keeps the path after
// "/pkg/mod/"; a file under the main module keeps the path after the module directory, found by inModule from the package pkg of
// the frame; a file under GOROOT keeps the path after "/src/". An absolute path that matches none of these keeps only its base
// name, so that the directory of the build machine does not leave the process (PRJ-07 §3). A relative path is kept as it is.
// Shortcut: a package main, or a package outside the module, does not tell its directory, so the last occurrence of the module
// directory is taken; a checkout not named after the last element of the module path, or a module path such as
// example.com/app/v2 whose last element is v2, is not recognized and falls to the base name. Upgrade when the build information
// gives the module directory (debug.BuildInfo or -trimpath).
func relPath(file, pkg string, o Options) string {
	if i := strings.Index(file, "/pkg/mod/"); i >= 0 {
		return file[i+len("/pkg/mod/"):]
	}
	if o.MainModule != "" {
		if rel, ok := inModule(file, pkg, o.MainModule); ok {
			return rel
		}
	}
	if i := strings.Index(file, "/src/"); i >= 0 {
		return file[i+len("/src/"):]
	}
	if strings.HasPrefix(file, "/") {
		return path.Base(file)
	}
	return file
}

// inModule returns the path of file below the module directory, the directory named after the last element of mod. When pkg is
// mod or lies under it, the module directory is the occurrence whose remainder has the directory of pkg relative to mod, so a
// build directory with the same name is passed over: /home/app/build/app/pkg/a.go in package example.com/app/pkg gives pkg/a.go,
// and a subdirectory with that name is kept: /src/app/app/x.go in package example.com/app/app gives app/x.go. When no occurrence
// matches, the last one is taken, which keeps nothing above the module directory. It returns false when file has no occurrence.
func inModule(file, pkg, mod string) (string, bool) {
	dir := "/" + path.Base(mod) + "/"
	want, known := "", false
	switch {
	case pkg == mod:
		want, known = ".", true
	case hasPathPrefix(pkg, mod):
		want, known = strings.TrimPrefix(pkg, mod+"/"), true
	}
	last := -1
	for at := 0; at < len(file); {
		i := strings.Index(file[at:], dir)
		if i < 0 {
			break
		}
		at += i
		rest := file[at+len(dir):]
		if known && path.Dir(rest) == want {
			return rest, true
		}
		last = at
		at++
	}
	if last < 0 {
		return "", false
	}
	return file[last+len(dir):], true
}
