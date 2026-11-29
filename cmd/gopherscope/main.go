// File main.go is the entry point of the gopherscope command: it dispatches the subcommand named by the first argument and turns
// its result into the exit code (RFC-0013 §4, §5 R2). The offline analysis is in analyze.go.

package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
)

// Exit codes of RFC-0013 §5 R2.
const (
	exitOK      = 0 // the analysis ran and no problem reaches --fail-on
	exitUsage   = 1 // usage error: unknown flag or subcommand, bad value, no file
	exitNoInput = 2 // no file could be read or no profile could be analysed
	exitFailOn  = 3 // a problem reaches the severity given to --fail-on
)

// main runs the command with the process arguments and exits with the code run returns.
func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run dispatches args[0] to its subcommand and returns the exit code. The report goes to stdout (unless --out says otherwise) and
// the warnings and the errors go to stderr, so a pipeline can read one and log the other.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		say(stderr, "uso: gopherscope analyze [opções] <arquivo>... | gopherscope version\n")
		return exitUsage
	}
	switch args[0] {
	case "analyze":
		return analyze(args[1:], stdout, stderr)
	case "version":
		return printVersion(stdout)
	case "collect":
		say(stderr, "gopherscope: o subcomando collect ainda não existe (fase F4)\n")
		return exitUsage
	}
	say(stderr, "gopherscope: subcomando desconhecido %q\n", args[0])
	return exitUsage
}

// say writes one line of diagnostics or of the report to w. A write that fails has no way to be reported to the user, and the exit
// code already tells the result, so the error is dropped here on purpose.
func say(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// printVersion writes the version of the module that built the binary; a build without module info says (devel).
func printVersion(stdout io.Writer) int {
	v := "(devel)"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		v = info.Main.Version
	}
	say(stdout, "gopherscope %s\n", v)
	return exitOK
}
