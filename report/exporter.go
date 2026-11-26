// File exporter.go declares the Exporter port, which the JSON, CSV, DOCX and PDF formats implement (RFC-0011 §4.1).

package report

import (
	"context"
	"io"
)

// Exporter writes a Report in one output format. The formats are registered in the library; the port
// lets a format such as PDF be added without changing the core.
type Exporter interface {
	// Format returns "csv", "docx" or "pdf", which becomes the extension of the route.
	Format() string
	// ContentType returns the media type sent with the file.
	ContentType() string
	// Export writes r to w in the format, with the options given.
	Export(ctx context.Context, w io.Writer, r *Report, opts ExportOptions) error
}

// ExportOptions holds the choices an Exporter needs besides the Report itself.
type ExportOptions struct {
	// Lang is the language of the humanized text, such as "pt-BR" or "en-US".
	Lang string
}
