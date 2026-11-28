// File pdf.go is the PDF exporter of report.Exporter (RFC-0011 §4.1, §5 R5, ADR-0010): it chooses the fonts, lays the Report out twice
// so that every footer says "página N de M", and turns a panic of the library into an error (RFC-0011 §3).

package pdf

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io"
	"slices"

	"github.com/fsvxavier/gopherscope/report"
)

// fontFS holds the Go fonts that the exporter embeds: regular, bold and monospaced (BE-F3-003 Passo 1, THIRD_PARTY.md).
//
//go:embed fonts/Go-Regular.ttf fonts/Go-Bold.ttf fonts/Go-Mono.ttf
var fontFS embed.FS

// config holds the TrueType bytes of the three fonts of the document.
type config struct {
	regular, bold, mono []byte
}

// defaultConfig returns the configuration with the embedded fonts. The files are in the binary by go:embed, so the reads cannot fail.
func defaultConfig() config {
	read := func(name string) []byte {
		b, _ := fontFS.ReadFile("fonts/" + name)
		return b
	}
	return config{regular: read("Go-Regular.ttf"), bold: read("Go-Bold.ttf"), mono: read("Go-Mono.ttf")}
}

// Option changes the fonts of the exporter.
type Option func(*config)

// WithFont sets the regular and the bold font, as TrueType bytes; a nil argument keeps the embedded font of that style. A font that
// the library cannot read makes the export fail with an error.
func WithFont(regular, bold []byte) Option {
	return func(c *config) {
		if regular != nil {
			c.regular = regular
		}
		if bold != nil {
			c.bold = bold
		}
	}
}

// WithMonoFont sets the monospaced font of the stack, as TrueType bytes; nil keeps the embedded one.
func WithMonoFont(mono []byte) Option {
	return func(c *config) {
		if mono != nil {
			c.mono = mono
		}
	}
}

// exporter is the PDF format of report.Exporter.
type exporter struct {
	cfg config
}

// New returns the PDF exporter, which the HTTP layer serves as report.pdf once it is registered with gopherscope.WithExporter.
func New(opts ...Option) report.Exporter {
	c := defaultConfig()
	for _, o := range opts {
		o(&c)
	}
	return exporter{cfg: c}
}

// Format returns "pdf", which is the extension of the route.
func (exporter) Format() string { return "pdf" }

// ContentType returns the media type of the file.
func (exporter) ContentType() string { return "application/pdf" }

// Export writes r to w as an A4 PDF, in opts.Lang (pt-BR when it has no labels). It stops with the error of ctx when the context is done,
// and a failure of the library is returned as an error, never as a panic.
func (e exporter) Export(ctx context.Context, w io.Writer, r *report.Report, opts report.ExportOptions) error {
	out, err := e.render(ctx, r, opts.Lang)
	if err != nil {
		return err
	}
	_, err = w.Write(out.data)
	return err
}

// output is a PDF with the counters of its last layout: the number of pages and the glyphs that the font did not have.
type output struct {
	data    []byte
	pages   int
	missing int
}

// render lays the report out twice: the first pass counts the pages, and the second writes "página N de M" with the total. The layout of
// the body does not depend on the footer, so both passes break the pages in the same places.
func (e exporter) render(ctx context.Context, r *report.Report, lang string) (output, error) {
	if err := ctx.Err(); err != nil {
		return output{}, err
	}
	if lang != "" {
		r = localized(r, lang)
	}
	var out output
	err := run(func() error {
		counted, err := e.layout(ctx, r, lang, 0)
		if err != nil {
			return err
		}
		out, err = e.layout(ctx, r, lang, counted.pages)
		return err
	})
	return out, err
}

// layout writes the document once, with total pages in the footers, and returns it with its counters.
func (e exporter) layout(ctx context.Context, r *report.Report, lang string, total int) (output, error) {
	d, err := newDocument(e.cfg, lang, total)
	if err != nil {
		return output{}, err
	}
	if err := d.build(ctx, r); err != nil {
		return output{}, err
	}
	var buf bytes.Buffer
	if _, err := d.pdf.WriteTo(&buf); err != nil {
		return output{}, err
	}
	return output{data: buf.Bytes(), pages: d.page, missing: d.missing}, nil
}

// run calls fn and turns a panic of the library into an error, so that a PDF the library cannot build does not take the session down.
// The library panics, for example, when a Cell is written before any font is set.
func run(fn func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("pdf: the library panicked: %v", p)
		}
	}()
	return fn()
}

// localized returns a copy of r whose findings carry the texts of lang: the texts are cleared and rendered again, as the page does
// (RFC-0015 §4.1). r itself is not changed, so the report kept by the Scope keeps its own texts.
func localized(r *report.Report, lang string) *report.Report {
	c := *r
	c.Findings = cleared(r.Findings)
	c.Suppressed = cleared(r.Suppressed)
	c.Warnings = slices.Clone(r.Warnings)
	c.Localize(lang)
	return &c
}

// cleared returns a copy of fs whose title, why, fix and runbook are empty, so that Localize fills them again.
func cleared(fs []report.Finding) []report.Finding {
	out := slices.Clone(fs)
	for i := range out {
		out[i].Title, out[i].Why, out[i].Fix, out[i].Runbook = "", "", "", ""
	}
	return out
}
