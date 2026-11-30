// File doc.go holds the package comment of exporters/pdf, the PDF exporter of gopherscope in its own module (RFC-0011 §3, §5 R5).

// Package pdf is pipeline stage 5 (presentation) for PDF: it exports a Report as an A4 document with the embedded Go fonts (RFC-0011
// §5 R5, ADR-0010). It lives in its own module, so a service that does not export PDF neither links the library nor carries the
// fonts. Register it with gopherscope.WithExporter(pdf.New()); the module's code is the layout in content.go and the text in labels.go.
package pdf
