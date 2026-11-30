// File main.go holds the reference PDF writer of the end-to-end test (RFC-0011 §9 T6, BE-F3-011). It reads a report.json from stdin and
// writes to stdout the PDF that exporters/pdf makes of it in process, so that the test compares the bytes the HTTP route served with the
// same report exported without the server. It is a module of its own because exporters/pdf is one (ADR-0010); the root module does not
// depend on it.

// Command pdfref writes the PDF of the report.json read from stdin, in the language given by -lang.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/fsvxavier/gopherscope/exporters/pdf"
	"github.com/fsvxavier/gopherscope/report"
)

// main reads the report, exports it with pdf.New and writes the PDF; any failure exits with status 1 and a message on stderr.
func main() {
	lang := flag.String("lang", "pt-BR", "idioma do texto: pt-BR, en-US ou es-ES")
	flag.Parse()
	if err := run(*lang); err != nil {
		fmt.Fprintf(os.Stderr, "pdfref: %v\n", err)
		os.Exit(1)
	}
}

// run decodes the report from stdin and writes its PDF to stdout.
func run(lang string) error {
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	rep, err := report.Decode(in)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := pdf.New().Export(context.Background(), &buf, rep, report.ExportOptions{Lang: lang}); err != nil {
		return err
	}
	_, err = os.Stdout.Write(buf.Bytes()) //nolint:forbidigo // the helper is a command: the PDF goes to the standard output for the test (BE-F3-011)
	return err
}
