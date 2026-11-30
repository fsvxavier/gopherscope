# Exporting the report

[English](export.md) · [Português (Brasil)](export.pt-BR.md) · [Español](export.es-ES.md)

A session's report comes out in four formats, all through the page itself and the HTTP API (RFC-0009 §4.2, RFC-0011). The table shows what each one contains and how it is obtained.

| Format | Route | How it is registered | Content type | Purpose |
|---|---|---|---|---|
| JSON | `GET /sessions/{id}/report.json` | always | `application/json` | machine contract (DER-01, DER-02) |
| CSV | `GET /sessions/{id}/report.csv` | default | `text/csv; charset=utf-8` | one row per problem, for a spreadsheet |
| DOCX | `GET /sessions/{id}/report.docx` | default | `application/vnd.openxmlformats-officedocument.wordprocessingml.document` | document to read and attach |
| PDF | `GET /sessions/{id}/report.pdf` | with `gopherscope.WithExporter(pdf.New())` | `application/pdf` | fixed-layout reading document |

Without the PDF exporter registered, the PDF link does not appear on the page and `GET report.pdf` responds `404` with the code `exporter_unavailable`. The error message says what to import.

## Registering the PDF

The PDF lives in its own module, `github.com/fsvxavier/gopherscope/exporters/pdf`, so that the root module does not depend on the PDF library (ADR-0010). To register it:

```go
import (
	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/exporters/pdf"
)

s, err := gopherscope.New(
	gopherscope.WithService("checkout"),
	gopherscope.WithAuthorizer(auth),
	gopherscope.WithExporter(pdf.New()),
)
```

The examples in `examples/` do this: `examples/nethttp/main.go`, `examples/gin/main.go`, and the other six frameworks. The end-to-end test (`tools/e2e/export_test.go`) downloads the four formats of each example and fails with `404 exporter_unavailable` in the example that loses the `WithExporter` line.

## File name

The `Content-Disposition` of the export has the format:

```
gopherscope-<serviço>-<AAAAMMDD-HHMMSS>-INTERNO.<extensão>
```

`<serviço>` is the `WithService` value in lowercase, with only ASCII letters and digits (everything else becomes a hyphen, with no hyphens at the ends, up to 64 characters); without a service, `unknown` is used. The date is the end of the session in UTC.

The `-INTERNO` suffix warns that the file is an internal document: it carries function, file, and line names from the user's code (ADR-0011, PRJ-07). Do not publish it outside the team without reviewing the content.

## CSV

The CSV starts with a UTF-8 BOM, so that Excel reads the accented characters, and has a header row with 18 columns, in this order (DER-02 §5, which is the contract: a new column is a new schema, not an edit):

| # | Column | # | Column |
|---|---|---|---|
| 1 | `session_id` | 10 | `line` |
| 2 | `service` | 11 | `attribution` |
| 3 | `finished_at` | 12 | `profile` |
| 4 | `code` | 13 | `metric` |
| 5 | `subtype` | 14 | `value` |
| 6 | `severity` | 15 | `unit` |
| 7 | `confidence` | 16 | `threshold` |
| 8 | `function` | 17 | `title` |
| 9 | `file` | 18 | `fix` |

Each problem becomes one row, in the order of the report. A report with no problems produces the file with only the header, and `encoding/csv` reads both cases.

A text cell that a spreadsheet would read as a formula (the first character, after spaces and control characters, is `=`, `+`, `-`, or `@`) gets an apostrophe in front, so that it is not executed. The content is kept; the numbers do not change.

### Table of one profile

`?table=top` replaces the CSV with the table of one profile: up to 20 functions, in the order of the profile's `flat` value, with the columns `function`, `flat`, `flat_pct`, `cum`, `cum_pct`, and `origin`. The profile is chosen with `profile`:

```
GET /sessions/{id}/report.csv?table=top&profile=cpu
```

Any other value of `table` responds `404 not_found`, and a profile that the session did not collect also responds `404 not_found`.

## Language

`?lang=` chooses the text language of any format (`pt-BR`, `en-US`, or `es-ES`); an unknown value falls back to the language of the `Scope` (`WithLang`). The JSON stores the texts already prepared in the session's language and does not change with `?lang=`.

## Verified guarantees

- The DOCX and PDF bytes served over HTTP are the same as the export of the same JSON made in-process, in the eight framework examples (`TestExportAllFrameworks`). The DOCX is built with the standard library only and has the parts `[Content_Types].xml`, `_rels/.rels`, `word/_rels/document.xml.rels`, `word/document.xml`, and `word/styles.xml`.
- The PDF starts with `%PDF-` and ends with `%%EOF`, and the `Content-Type` is `application/pdf`.
- Opening the DOCX and the PDF in real readers is the manual test of BE-F3-002 and BE-F3-003; this guide does not replace it.
