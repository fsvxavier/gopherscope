// File export_test.go is the end-to-end test of the four export formats (RFC-0011 §9 T6, BE-F3-011): on each framework example it
// downloads report.json, report.csv, report.docx and report.pdf over HTTP and checks each file. The docx and the pdf bytes are compared
// with the same report exported without the server: docx by render/docx, which is in this module, and pdf by bin/pdfref, the helper of
// tools/e2e/pdfref, which is a module of its own because exporters/pdf is one (ADR-0010). The helper is not on the HTTP path. It runs
// only with the e2e tag.

//go:build e2e

package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/fsvxavier/gopherscope"
	rcsv "github.com/fsvxavier/gopherscope/render/csv"
	"github.com/fsvxavier/gopherscope/render/docx"
	"github.com/fsvxavier/gopherscope/report"
)

// exportLang is the language of every export the test asks for. It goes in the query (?lang=) and to the reference exporters.
const exportLang = "pt-BR"

// docxParts are the parts of the DOCX package, in the order of render/docx (RFC-0011 §5 R4, §10.1).
var docxParts = []string{"[Content_Types].xml", "_rels/.rels", "word/_rels/document.xml.rels", "word/document.xml", "word/styles.xml"}

// flameRE is the flame graph of the CPU profile in the page: a div of class gs-flame with the svg inside (profiles.tmpl).
var flameRE = regexp.MustCompile(`<div class="gs-flame" data-kind="cpu"><h4>[^<]*</h4><svg `)

// startLoad keeps four clients busy on the planted route of the net/http example while a session runs, as examples/nethttp does
// (RFC-0016 §5 R4). The returned function stops them and waits for them.
func startLoad(base string) (stop func()) {
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				if resp, err := client.Get(base + "/slug?name=api-gateway-v2"); err == nil {
					_ = resp.Body.Close()
				}
			}
		}()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			wg.Wait()
			client.CloseIdleConnections()
		})
	}
}

// cpuSession starts a session of the cpu-high recipe with the window given on the example at root, waits for it to end and returns
// its id.
func cpuSession(t *testing.T, root, token, window string) string {
	t.Helper()
	created := call(t, http.MethodPost, root+"/sessions", token, []byte(`{"recipe":"cpu-high","window":"`+window+`"}`))
	if created.status != http.StatusAccepted {
		t.Fatalf("POST /sessions: status %d, want 202: %s", created.status, created.body)
	}
	var c struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.body, &c); err != nil || c.ID == "" {
		t.Fatalf("POST /sessions: no id in %s", created.body)
	}
	waitDone(t, root, c.ID, token)
	return c.ID
}

// fetchReport downloads report.json of the session, which must decode and pass Validate, and returns the answer and the report.
func fetchReport(t *testing.T, root, id, token string) (reply, *report.Report) {
	t.Helper()
	js := call(t, http.MethodGet, root+"/sessions/"+id+"/report.json", token, nil)
	if js.status != http.StatusOK {
		t.Fatalf("GET report.json: status %d, want 200", js.status)
	}
	rep, err := report.Decode(js.body)
	if err != nil {
		t.Fatalf("report.json: %v", err)
	}
	if err := rep.Validate(); err != nil {
		t.Fatalf("report.json fails Validate: %v", err)
	}
	return js, rep
}

// getExport downloads report.<ext> of the session in exportLang and fails unless the answer is 200.
func getExport(t *testing.T, root, id, token, ext string) reply {
	t.Helper()
	r := call(t, http.MethodGet, root+"/sessions/"+id+"/report."+ext+"?lang="+exportLang, token, nil)
	if r.status != http.StatusOK {
		t.Fatalf("GET report.%s: status %d, want 200: %s", ext, r.status, r.body)
	}
	return r
}

// checkCSV checks the file: a BOM, the Content-Disposition of the internal document, a header of the 18 Columns of render/csv (DER-02 §5),
// and rows that encoding/csv reads.
func checkCSV(t *testing.T, r reply) {
	t.Helper()
	if !bytes.HasPrefix(r.body, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("report.csv: no BOM")
	}
	if !strings.HasSuffix(strings.Trim(r.header.Get("Content-Disposition"), `"`), "-INTERNO.csv") {
		t.Fatalf("report.csv: Content-Disposition %q does not end in -INTERNO.csv", r.header.Get("Content-Disposition"))
	}
	rows, err := csv.NewReader(bytes.NewReader(r.body[3:])).ReadAll()
	if err != nil {
		t.Fatalf("report.csv: encoding/csv does not read it: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("report.csv: no header row")
	}
	if len(rows[0]) != len(rcsv.Columns) {
		t.Fatalf("report.csv: header has %d columns, want %d", len(rows[0]), len(rcsv.Columns))
	}
	for i, c := range rcsv.Columns {
		if rows[0][i] != c {
			t.Fatalf("report.csv: column %d is %q, want %q", i, rows[0][i], c)
		}
	}
}

// checkDOCX opens the file as a ZIP, checks its parts and reads document.xml as XML until the end, so that a broken tag fails.
func checkDOCX(t *testing.T, b []byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("report.docx: not a zip: %v", err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if strings.Join(names, "|") != strings.Join(docxParts, "|") {
		t.Fatalf("report.docx: parts %v, want %v", names, docxParts)
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("report.docx: %s: %v", f.Name, err)
		}
		dec := xml.NewDecoder(rc)
		for {
			if _, err := dec.Token(); err != nil {
				if err != io.EOF {
					t.Fatalf("report.docx: %s is not well formed: %v", f.Name, err)
				}
				break
			}
		}
		_ = rc.Close()
	}
}

// checkPDF checks the file by its frame: the header, the end marker and the media type.
func checkPDF(t *testing.T, r reply) {
	t.Helper()
	if r.ctype != "application/pdf" {
		t.Fatalf("report.pdf: Content-Type %q, want application/pdf", r.ctype)
	}
	if !bytes.HasPrefix(r.body, []byte("%PDF-")) {
		t.Fatal("report.pdf: no PDF header")
	}
	if !bytes.HasSuffix(bytes.TrimRight(r.body, "\r\n "), []byte("%%EOF")) {
		t.Fatal("report.pdf: no EOF marker at the end")
	}
}

// refDOCX exports rep in process with render/docx, the exporter that the server registers by default.
func refDOCX(t *testing.T, rep *report.Report) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := docx.New().Export(context.Background(), &buf, rep, report.ExportOptions{Lang: exportLang}); err != nil {
		t.Fatalf("reference docx: %v", err)
	}
	return buf.Bytes()
}

// refPDF exports the JSON of the report in process: bin/pdfref reads the JSON from stdin and writes the PDF that exporters/pdf makes of it.
func refPDF(t *testing.T, js []byte) []byte {
	t.Helper()
	bin := filepath.Join("..", "..", "bin", "pdfref")
	cmd := exec.Command(bin, "-lang", exportLang)
	cmd.Stdin = bytes.NewReader(js)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("reference pdf: %v (run make e2e, which builds %s): %s", err, bin, out)
	}
	return out
}

// checkSame fails when the two files differ, and names the digests in the message.
func checkSame(t *testing.T, what string, served, ref []byte) {
	t.Helper()
	a, b := sha256.Sum256(served), sha256.Sum256(ref)
	if a != b {
		t.Fatalf("%s: sha256 %x from HTTP, %x exported in process", what, a, b)
	}
}

// checkFormats checks the CSV, the DOCX and the PDF of one session against the report JSON js, and the bytes of DOCX and PDF against
// the same JSON exported in process.
func checkFormats(t *testing.T, root, id, token string, js []byte, rep *report.Report) {
	t.Helper()
	checkCSV(t, getExport(t, root, id, token, "csv"))
	d := getExport(t, root, id, token, "docx")
	checkDOCX(t, d.body)
	checkSame(t, "report.docx", d.body, refDOCX(t, rep))
	p := getExport(t, root, id, token, "pdf")
	checkPDF(t, p)
	checkSame(t, "report.pdf", p.body, refPDF(t, js))
}

// TestExportAllFrameworks runs a cpu-high session of one second on each of the eight framework examples and checks the four formats
// (the eight examples of BE-F2-010). The examples run in parallel (t.Parallel), one session each.
func TestExportAllFrameworks(t *testing.T) {
	for _, name := range examples {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			token := newToken(t)
			root := start(t, name, token) + mount
			id := cpuSession(t, root, token, "1s")
			js, rep := fetchReport(t, root, id, token)
			checkFormats(t, root, id, token, js.body, rep)
		})
	}
}

// TestExportButtons checks the links of the page: one relative link per registered format. Without the PDF exporter (a Scope built in
// process with no pdf.New) the link is missing and GET report.pdf answers 404 exporter_unavailable (RFC-0011 §6).
func TestExportButtons(t *testing.T) {
	t.Run("with pdf", func(t *testing.T) {
		token := newToken(t)
		root := start(t, "nethttp", token) + mount
		id := cpuSession(t, root, token, "1s")
		page := call(t, http.MethodGet, root+"/sessions/"+id+"/report", token, nil)
		for _, ext := range []string{"json", "csv", "docx", "pdf"} {
			if !bytes.Contains(page.body, []byte(`href="report.`+ext+`"`)) {
				t.Fatalf("report page: no link to report.%s", ext)
			}
		}
	})
	t.Run("without pdf", func(t *testing.T) {
		s, err := gopherscope.New(
			gopherscope.WithService("e2e-no-pdf"),
			gopherscope.WithAuthorizer(func(*http.Request) error { return nil }),
		)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		ts := httptest.NewServer(s.Handler())
		t.Cleanup(ts.Close)
		id := cpuSession(t, ts.URL, "", "1s")
		page := call(t, http.MethodGet, ts.URL+"/sessions/"+id+"/report", "", nil)
		if bytes.Contains(page.body, []byte(`href="report.pdf"`)) {
			t.Fatal("report page links to report.pdf without a PDF exporter")
		}
		if !bytes.Contains(page.body, []byte(`href="report.docx"`)) {
			t.Fatal("report page: no link to report.docx, the DOCX exporter is there by default")
		}
		pdf := call(t, http.MethodGet, ts.URL+"/sessions/"+id+"/report.pdf", "", nil)
		if pdf.status != http.StatusNotFound || errorCode(t, pdf.body) != "exporter_unavailable" {
			t.Fatalf("GET report.pdf: status %d, want 404 exporter_unavailable: %s", pdf.status, pdf.body)
		}
	})
}

// TestFlameInPage checks that the report page of a CPU session draws the flame graph in div.gs-flame (BE-F3-004).
func TestFlameInPage(t *testing.T) {
	token := newToken(t)
	base := start(t, "nethttp", token)
	root := base + mount
	stop := startLoad(base)
	t.Cleanup(stop) // the load must not outlive a Fatal in cpuSession
	id := cpuSession(t, root, token, "2s")
	stop()
	page := call(t, http.MethodGet, root+"/sessions/"+id+"/report", token, nil)
	if !flameRE.Match(page.body) {
		t.Fatalf("report page: no <svg> in div.gs-flame for the cpu profile")
	}
}

// TestEmptyReportExports checks the four formats of a session with no problem: a cpu-high session of an idle example (RFC-0011 §9 T6).
// The idle session must have no finding, so that the empty case is the one the test checks.
func TestEmptyReportExports(t *testing.T) {
	token := newToken(t)
	root := start(t, "nethttp", token) + mount
	id := cpuSession(t, root, token, "1s")
	js, rep := fetchReport(t, root, id, token)
	if n := len(rep.Findings); n != 0 {
		t.Fatalf("idle session has %d findings; the empty report needs none", n)
	}
	checkFormats(t, root, id, token, js.body, rep)
}
