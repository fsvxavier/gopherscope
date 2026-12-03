// File compare_test.go checks the comparison routes of RFC-0009 §4.2 and §10.1 (BE-F4-001, RFC-0010 §5 R8): GET report?compare=, GET
// report.json?compare=, POST /sessions/{id}/compare with a report exported as JSON, and the link of the home page. It covers the
// status, the headers where they matter, and the body against the marks of RFC-0010 §5 R8, and the refusals of the uploaded body.

package httpapi

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// Session identifiers of the comparison fixtures; the base is the reference, the head is the session the route names.
const (
	cmpBaseID = "00000000000000000000000000000001"
	cmpHeadID = "00000000000000000000000000000002"
	cmpRunID  = "00000000000000000000000000000003"
)

// cmpFixture returns the report of render/html/testdata/report_full.json, validated by report.Decode, decoded anew on every call so
// that no two results share memory.
func cmpFixture(t *testing.T) *report.Report {
	t.Helper()
	data, err := os.ReadFile("../render/html/testdata/report_full.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := report.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// cmpPair returns the reference and the current report: the current one has cpu.hot_path worse and mem.leak gone, so the page
// has a worse mark and a resolved problem.
func cmpPair(t *testing.T) (base, head *report.Report) {
	t.Helper()
	base, head = cmpFixture(t), cmpFixture(t)
	base.Session.ID, head.Session.ID = cmpBaseID, cmpHeadID
	var kept []report.Finding
	for _, f := range head.Findings {
		switch f.Code {
		case "mem.leak":
			continue
		case "cpu.hot_path":
			f.Evidence[0].Value = 0.6
		}
		kept = append(kept, f)
	}
	head.Findings = kept
	return base, head
}

// cmpHandler returns the API with the base and the head sessions stored, the store, and the reference of the upload.
func cmpHandler(t *testing.T) (http.Handler, Store, *report.Report, *report.Report) {
	t.Helper()
	base, head := cmpPair(t)
	s := NewMemStore(5, 64<<20)
	s.Put(&Entry{ID: cmpBaseID, State: report.StateDone, Recipe: "cpu-30s", StartedAt: base.Session.StartedAt, FinishedAt: base.Session.FinishedAt, Report: base})
	s.Put(&Entry{ID: cmpHeadID, State: report.StateDone, Recipe: "cpu-30s", StartedAt: head.Session.StartedAt, FinishedAt: head.Session.FinishedAt, Report: head})
	h := New(fakeSvc{}, Config{Authorize: allowAll, Store: s, Lang: "pt-BR"})
	return h, s, base, head
}

// TestCompareRoute: GET /sessions/{a}/report?compare={b} answers 200 with the marks, and refuses an unknown reference (404), a
// reference that is still running (409), and a reference equal to the session itself (400).
func TestCompareRoute(t *testing.T) {
	h, ref, _, _ := cmpHandler(t)
	rec := do(h, http.MethodGet, "/sessions/"+cmpHeadID+"/report?compare="+cmpBaseID, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200; body %.200s", rec.Code, rec.Body)
	}
	page := rec.Body.String()
	if !strings.Contains(page, html.T("pt-BR", "compare.worse")) || !strings.Contains(page, `id="gs-resolved"`) {
		t.Errorf("the page lacks the worse mark or the resolved section")
	}
	rec = do(h, http.MethodGet, "/sessions/"+cmpHeadID+"/report?compare=ffffffffffffffffffffffffffffffff", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown reference: status %d, want 404", rec.Code)
	}
	checkErrCode(t, rec, codeNotFound)
	ref.Put(&Entry{ID: cmpRunID, State: report.State("running")})
	rec = do(h, http.MethodGet, "/sessions/"+cmpHeadID+"/report?compare="+cmpRunID, "", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("running reference: status %d, want 409", rec.Code)
	}
	checkErrCode(t, rec, codeNotReady)
	rec = do(h, http.MethodGet, "/sessions/"+cmpHeadID+"/report?compare="+cmpHeadID, "", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("own id: status %d, want 400", rec.Code)
	}
	checkErrCode(t, rec, codeInvalidCompare)
}

// TestCompareJSONRoute: GET /sessions/{a}/report.json?compare={b} answers the report with the compare field on the findings that
// moved (RFC-0010 §5 R8, DER-02 §3).
func TestCompareJSONRoute(t *testing.T) {
	h, _, _, _ := cmpHandler(t)
	rec := do(h, http.MethodGet, "/sessions/"+cmpHeadID+"/report.json?compare="+cmpBaseID, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type %q, want application/json", ct)
	}
	got, err := report.Decode(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("body is not a valid report: %v", err)
	}
	marks := map[string]report.Mark{}
	for _, f := range got.Findings {
		marks[f.Code] = f.Compare
	}
	if marks["cpu.hot_path"] != report.MarkWorse {
		t.Errorf("cpu.hot_path mark = %q, want worse", marks["cpu.hot_path"])
	}
}

// TestUploadCompare: POST /sessions/{a}/compare with a report exported as JSON answers 200 with the page of a compared with it.
func TestUploadCompare(t *testing.T) {
	h, _, base, _ := cmpHandler(t)
	body, err := base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	rec := do(h, http.MethodPost, "/sessions/"+cmpHeadID+"/compare", string(body), map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200; body %.200s", rec.Code, rec.Body)
	}
	page := rec.Body.String()
	if !strings.Contains(page, html.T("pt-BR", "compare.worse")) || !strings.Contains(page, `id="gs-resolved"`) {
		t.Errorf("the uploaded reference did not compare the page")
	}
}

// TestUploadValidated: a body that is not a report, has an unknown schema_version, or is above 8 MiB is refused with 400 or 413 and
// the code invalid_compare, without a panic.
func TestUploadValidated(t *testing.T) {
	h, _, _, _ := cmpHandler(t)
	path := "/sessions/" + cmpHeadID + "/compare"
	cases := []struct {
		name, body string
		status     int
	}{
		{"not json", "not json", http.StatusBadRequest},
		{"unknown schema_version", `{"schema_version":99}`, http.StatusBadRequest},
		{"above 8 MiB", strings.Repeat("a", maxCompareBytes+1), http.StatusRequestEntityTooLarge},
	}
	for _, c := range cases {
		rec := do(h, http.MethodPost, path, c.body, nil)
		if rec.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.status)
			continue
		}
		checkErrCode(t, rec, codeInvalidCompare)
	}
}

// TestUploadEscaped: a reference whose function name is markup reaches the resolved section escaped, and no script of the body runs.
func TestUploadEscaped(t *testing.T) {
	h, _, base, _ := cmpHandler(t)
	evil := base.Findings[0]
	evil.Code = "mem.evil"
	evil.Location.Function = "<script>alert(1)</script>"
	base.Findings = append(base.Findings, evil)
	body, err := base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	rec := do(h, http.MethodPost, "/sessions/"+cmpHeadID+"/compare", string(body), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	page := rec.Body.String()
	if strings.Contains(page, "<script>alert(1)</script>") {
		t.Fatal("the uploaded function name reached the page without escape")
	}
	if !strings.Contains(page, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Error("the escaped function name is not in the resolved section")
	}
}

// TestUploadNeedsAuthAndOrigin: the upload is refused with 403 when the authorizer refuses it, and with 403 from a cross-site request,
// as every route of §5 R7 and RFC-0012 §5 R1.
func TestUploadNeedsAuthAndOrigin(t *testing.T) {
	_, ref, base, _ := cmpHandler(t)
	body, err := base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	path := "/sessions/" + cmpHeadID + "/compare"
	denied := New(fakeSvc{}, Config{Authorize: deny("no"), Store: ref})
	if rec := do(denied, http.MethodPost, path, string(body), nil); rec.Code != http.StatusForbidden {
		t.Errorf("no authorization: status %d, want 403", rec.Code)
	}
	h := New(fakeSvc{}, Config{Authorize: allowAll, Store: ref})
	if rec := do(h, http.MethodPost, path, string(body), map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site: status %d, want 403", rec.Code)
	}
}

// TestIndexCompareLink: the home page offers "compare with the previous one" on a finished session that has an older finished
// session with a report.
func TestIndexCompareLink(t *testing.T) {
	h, _, _, _ := cmpHandler(t)
	rec := do(h, http.MethodGet, "/", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	want := "sessions/" + cmpHeadID + "/report?compare=" + cmpBaseID
	if !strings.Contains(rec.Body.String(), want) || !strings.Contains(rec.Body.String(), html.T("pt-BR", "index.compare")) {
		t.Errorf("the home page has no compare link to %s", want)
	}
}

// TestUploadRefusals covers the answers of the upload that the happy path does not reach: a canceled session with no report is 404,
// a failed page that cannot be rendered is 500, and a failed session with no report still takes a reference (its page is the error page).
func TestUploadRefusals(t *testing.T) {
	h, s, base, _ := cmpHandler(t)
	body, err := base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	s.Put(&Entry{ID: "00000000000000000000000000000004", State: report.StateCanceled})
	if rec := do(h, http.MethodPost, "/sessions/00000000000000000000000000000004/compare", string(body), nil); rec.Code != http.StatusNotFound {
		t.Errorf("canceled with no report: status %d, want 404", rec.Code)
	}
	s.Put(&Entry{ID: "00000000000000000000000000000005", State: report.StateFailed, Err: "boom"})
	if rec := do(h, http.MethodPost, "/sessions/00000000000000000000000000000005/compare", string(body), nil); rec.Code != http.StatusOK {
		t.Errorf("failed with no report: status %d, want 200 (the error page)", rec.Code)
	}
	saved := renderReport
	renderReport = func(io.Writer, *report.Report, html.Options) error { return errors.New("injected") }
	defer func() { renderReport = saved }()
	rec := do(h, http.MethodPost, "/sessions/"+cmpHeadID+"/compare", string(body), nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("render failure: status %d, want 500", rec.Code)
	}
	checkErrCode(t, rec, codeInternal)
}

// TestExportCompareRefused: the JSON export refuses a ?compare= that names the session itself, as the page does.
func TestExportCompareRefused(t *testing.T) {
	h, _, _, _ := cmpHandler(t)
	rec := do(h, http.MethodGet, "/sessions/"+cmpHeadID+"/report.json?compare="+cmpHeadID, "", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	checkErrCode(t, rec, codeInvalidCompare)
}

// TestCompareReferenceWithoutReport: a reference that ended without a report (canceled) is 404 not_found, as an unknown one.
func TestCompareReferenceWithoutReport(t *testing.T) {
	h, s, _, _ := cmpHandler(t)
	s.Put(&Entry{ID: cmpRunID, State: report.StateCanceled})
	rec := do(h, http.MethodGet, "/sessions/"+cmpHeadID+"/report?compare="+cmpRunID, "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	checkErrCode(t, rec, codeNotFound)
}

// TestUploadSessionStates: the upload to an unknown session is 404 and to a session that still runs is 409, both before the body is read.
func TestUploadSessionStates(t *testing.T) {
	h, s, base, _ := cmpHandler(t)
	body, err := base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	rec := do(h, http.MethodPost, "/sessions/ffffffffffffffffffffffffffffffff/compare", string(body), nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown session: status %d, want 404", rec.Code)
	}
	s.Put(&Entry{ID: cmpRunID, State: report.State("running")})
	rec = do(h, http.MethodPost, "/sessions/"+cmpRunID+"/compare", string(body), nil)
	if rec.Code != http.StatusConflict {
		t.Errorf("running session: status %d, want 409", rec.Code)
	}
	checkErrCode(t, rec, codeNotReady)
}

// errBody is a request body that fails on the first read, as a connection that drops does.
type errBody struct{}

func (errBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// TestUploadReadError: a body that cannot be read is 400 invalid_compare with a fixed message, which never carries the read error.
func TestUploadReadError(t *testing.T) {
	h, _, _, _ := cmpHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/sessions/"+cmpHeadID+"/compare", errBody{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	checkErrCode(t, rec, codeInvalidCompare)
	if strings.Contains(rec.Body.String(), "connection reset") {
		t.Error("the read error reached the response")
	}
}

// TestUploadDoesNotChangeState: an upload leaves the stored session and the store as they were: the report is equal before and after
// and no session was added.
func TestUploadDoesNotChangeState(t *testing.T) {
	h, s, base, head := cmpHandler(t)
	before, err := head.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	n := len(s.List())
	body, err := base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"pt-BR", "en-US"} {
		if rec := do(h, http.MethodPost, "/sessions/"+cmpHeadID+"/compare?lang="+lang, string(body), nil); rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d, want 200", lang, rec.Code)
		}
	}
	e, _ := s.Get(cmpHeadID)
	after, err := e.Report.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("the stored report changed after the upload")
	}
	if got := len(s.List()); got != n {
		t.Errorf("the store has %d sessions after the upload, want %d", got, n)
	}
}

// TestUploadTooManyFindings: a reference with more than maxCompareFindings findings is 400 invalid_compare; one at the limit is
// accepted. The cap bounds the work an 8 MiB body of minimal findings would cost (review of PR #72).
func TestUploadTooManyFindings(t *testing.T) {
	h, _, base, _ := cmpHandler(t)
	f := base.Findings[0]
	base.Findings = nil
	for i := 0; i < maxCompareFindings; i++ {
		base.Findings = append(base.Findings, f)
	}
	body, err := base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	path := "/sessions/" + cmpHeadID + "/compare"
	if rec := do(h, http.MethodPost, path, string(body), nil); rec.Code != http.StatusOK {
		t.Fatalf("at the limit: status %d, want 200", rec.Code)
	}
	base.Findings = append(base.Findings, f)
	body, err = base.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	rec := do(h, http.MethodPost, path, string(body), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("above the limit: status %d, want 400", rec.Code)
	}
	checkErrCode(t, rec, codeInvalidCompare)
}

// TestReportPageUnknownSession: the report page of an unknown session is 404 not_found, with or without ?compare=.
func TestReportPageUnknownSession(t *testing.T) {
	h, _, _, _ := cmpHandler(t)
	rec := do(h, http.MethodGet, "/sessions/ffffffffffffffffffffffffffffffff/report?compare="+cmpBaseID, "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	checkErrCode(t, rec, codeNotFound)
}
