// File path.go turns the file of a frame into the path shown in the report: relative to the module, the module cache or GOROOT (RFC-0003 §5 R5, PRJ-07 §3).

package analysis

import (
	"path"
	"strings"
)

// relPath returns the file of a frame as the report shows it (RFC-0003 §5 R5). A file in the module cache keeps the path after
// "/pkg/mod/"; a file under the main module keeps the path after the module directory, which is the last element of
// o.MainModule; a file under GOROOT keeps the path after "/src/". An absolute path that matches none of these keeps only its base
// name, so that the directory of the build machine does not leave the process (PRJ-07 §3). A relative path is kept as it is.
// Shortcut: the module directory is found by its name, so a checkout not named after the module, or a module path such as
// example.com/app/v2 whose last element is v2, is not recognized and falls to the base name.
func relPath(file string, o Options) string {
	if i := strings.Index(file, "/pkg/mod/"); i >= 0 {
		return file[i+len("/pkg/mod/"):]
	}
	if o.MainModule != "" {
		dir := "/" + path.Base(o.MainModule) + "/"
		if i := strings.Index(file, dir); i >= 0 {
			return file[i+len(dir):]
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
