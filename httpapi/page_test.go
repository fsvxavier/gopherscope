// File page_test.go checks the pages the routes serve: the home page of GET / (RFC-0009 §4.2, RFC-0010 §9), the form of POST
// /sessions (RFC-0010 §5 R2), the waiting page of a session that runs (RFC-0009 §5 R4) and the page of a failed session (RFC-0010 §6).
// It drives the handler of New with a fake Service, as routes_test does.

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// formHeaders are the headers of the form of the home page, which accepts HTML.
var formHeaders = map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "text/html"}

// TestHomePage is §4.2 and RFC-0010 §9: GET / lists the seven recipes with the cost warning on the four that carry block, mutex,
// trace or goroutineleak, the recent sessions with a link to each report, and the language of ?lang=.
func TestHomePage(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")
	rec := do(h, http.MethodGet, "/", "", nil)
	b := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("home page: status %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, name := range collector.Names() {
		if !strings.Contains(b, "<code>"+name+"</code>") {
			t.Errorf("home page lacks recipe %s", name)
		}
	}
	if n := strings.Count(b, `<span class="tag">Custo`); n != 4 {
		t.Errorf("cost warnings = %d, want 4 (latency-low-cpu, gc-latency, goroutine-growth, full)", n)
	}
	if !strings.Contains(b, `href="sessions/`+id+`/report"`) {
		t.Errorf("home page lacks the link to the session report")
	}
	if en := do(h, http.MethodGet, "/?lang=en-US", "", nil).Body.String(); !strings.Contains(en, "Recent sessions") {
		t.Error("?lang=en-US does not give the English home page")
	}
}

// TestHomeBusy is §4.2: while a session runs the home page disables the start button and says why.
func TestHomeBusy(t *testing.T) {
	release := make(chan struct{})
	h := New(fakeSvc{fn: func(ctx context.Context, rc collector.Recipe, meta Meta) Result {
		<-release
		return Result{Report: doneReport(rc, meta)}
	}}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	b := do(h, http.MethodGet, "/", "", nil).Body.String()
	if !strings.Contains(b, "Uma sessão já está em andamento") || !strings.Contains(b, "<button type=\"submit\" disabled>") {
		t.Errorf("busy home page does not disable the start button or explain it")
	}
	close(release)
	waitState(t, h, id, "done")
}

// TestHomeRenderFailure is §6: a home page that does not render is 500 internal, and no page is sent.
func TestHomeRenderFailure(t *testing.T) {
	saved := renderIndex
	renderIndex = func(io.Writer, html.IndexData, html.Options) error { return errStub }
	defer func() { renderIndex = saved }()
	rec := do(New(fakeSvc{}, testCfg()), http.MethodGet, "/", "", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	checkErrCode(t, rec, codeInternal)
}

// TestCreateForm is RFC-0010 §5 R2: the form of the home page starts a session; a client that accepts HTML is sent to the report
// page of the session with 303, and any other client gets the JSON of 202. Errors of the form are answered in the JSON shape of §6.
func TestCreateForm(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	rec := do(h, http.MethodPost, "/sessions", "recipe=cpu-high&window=1s", formHeaders)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("form POST accepting HTML: status %d, want 303", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "sessions/") || !strings.HasSuffix(loc, "/report") {
		t.Errorf("Location = %q, want sessions/{id}/report", loc)
	}
	waitState(t, h, strings.TrimSuffix(strings.TrimPrefix(loc, "sessions/"), "/report"), "done")

	rec = do(h, http.MethodPost, "/sessions", "recipe=cpu-high&window=1s", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("form POST without HTML: status %d, want 202", rec.Code)
	}
	var started struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatalf("202 body is not JSON: %v", err)
	}
	waitState(t, h, started.ID, "done")

	for _, body := range []string{"recipe=nope", "recipe=cpu-high&window=-1s", "recipe=%zz", "recipe=cpu-high&pad=" + strings.Repeat("a", 5000)} {
		rec := do(h, http.MethodPost, "/sessions", body, formHeaders)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("form %.30s: status %d, want 400", body, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"error":{"code":`) {
			t.Errorf("form %.30s: error is not in the JSON shape: %s", body, rec.Body)
		}
	}
}

// TestWaitingRenderFailure is RFC-0009 §5 R4: a waiting page that does not render is a 500, and no page is sent.
func TestWaitingRenderFailure(t *testing.T) {
	release := make(chan struct{})
	h := New(fakeSvc{fn: func(ctx context.Context, rc collector.Recipe, meta Meta) Result {
		<-release
		return Result{Report: doneReport(rc, meta)}
	}}, testCfg())
	saved := renderWaiting
	renderWaiting = func(io.Writer, string, report.State, html.Options) error { return errStub }
	defer func() { renderWaiting = saved }()
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", map[string]string{"Accept": "text/html"})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("waiting page that does not render: status %d, want 500", rec.Code)
	}
	close(release)
	waitState(t, h, id, "done")
}

// TestFailedPageCollected is RFC-0010 §6: a failed session without a report shows its error and the profiles collected before the
// failure, without tables; its report.json is still 404, because there is no report to export.
func TestFailedPageCollected(t *testing.T) {
	h := New(fakeSvc{fn: func(context.Context, collector.Recipe, Meta) Result {
		return Result{Err: errStub, Raw: []collector.Raw{
			{Kind: report.KindCPU, Data: []byte("pprof-bytes")},
			{Kind: report.KindHeap, Skipped: "not taken"},
		}}
	}}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	waitState(t, h, id, "failed")
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", map[string]string{"Accept": "text/html"})
	b := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(b, "stub failure") || !strings.Contains(b, `id="gs-p-cpu"`) || strings.Contains(b, `id="gs-p-heap"`) {
		t.Errorf("failed page: status %d; the error, the collected cpu profile and no skipped heap are expected", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/sessions/"+id+"/report.json", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("report.json of a failed session without a report: status %d, want 404", rec.Code)
	}
}

// TestCreateFormRefusals is RFC-0012 §5 R1 and R7 for the form of the home page: a form from another site is 403 and starts no
// session, and an authorizer that refuses gets the generic 403 before the body is read, so an invalid form is not 400 and a busy API
// is not 409.
func TestCreateFormRefusals(t *testing.T) {
	calls := 0
	svc := fakeSvc{fn: func(_ context.Context, rc collector.Recipe, meta Meta) Result {
		calls++
		return Result{Report: doneReport(rc, meta)}
	}}
	h := New(svc, testCfg())
	for _, hdr := range []map[string]string{{"Sec-Fetch-Site": "cross-site"}, {"Origin": "https://evil.example"}} {
		merged := map[string]string{"Content-Type": formHeaders["Content-Type"], "Accept": "text/html"}
		for k, v := range hdr {
			merged[k] = v
		}
		rec := do(h, http.MethodPost, "/sessions", "recipe=cpu-high&window=1s", merged)
		if rec.Code != http.StatusForbidden || rec.Header().Get("Location") != "" {
			t.Errorf("cross-origin form %v: status %d, location %q, want 403 and none", hdr, rec.Code, rec.Header().Get("Location"))
		}
	}
	cfg := testCfg()
	cfg.Authorize = deny("not allowed")
	denied := New(svc, cfg)
	for _, body := range []string{"recipe=cpu-high&window=1s", "recipe=nope", "recipe=%zz"} {
		rec := do(denied, http.MethodPost, "/sessions", body, formHeaders)
		if rec.Code != http.StatusForbidden || rec.Header().Get("Location") != "" {
			t.Errorf("refused form %.20s: status %d, want 403", body, rec.Code)
		}
	}
	if calls != 0 {
		t.Errorf("the Service ran %d time(s) for a refused form", calls)
	}
}

// TestFormRedirectUnderPrefix is RFC-0010 §5 R2 with RFC-0009 §5 R3: the form of the home page and the 303 Location, both relative,
// resolve under BasePath to the routes of §4.2.
func TestFormRedirectUnderPrefix(t *testing.T) {
	const prefix = "/debug/gopherscope"
	cfg := testCfg()
	cfg.BasePath = prefix
	h := New(fakeSvc{}, cfg)
	home := do(h, http.MethodGet, "/", "", nil).Body.String()
	m := regexp.MustCompile(`<form method="post" action="([^"]*)"`).FindStringSubmatch(home)
	if m == nil {
		t.Fatal("the home page has no form")
	}
	post, _ := url.Parse("http://host" + prefix + "/")
	action, _ := url.Parse(m[1])
	if got := post.ResolveReference(action).Path; got != prefix+"/sessions" {
		t.Errorf("form action resolves to %s, want %s/sessions", got, prefix)
	}
	rec := do(h, http.MethodPost, "/sessions", "recipe=cpu-high&window=1s", formHeaders)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	from, _ := url.Parse("http://host" + prefix + "/sessions")
	id := strings.TrimSuffix(strings.TrimPrefix(loc.Path, prefix+"/sessions/"), "/report")
	if got, want := from.ResolveReference(loc).Path, prefix+"/sessions/"+id+"/report"; got != want {
		t.Errorf("Location resolves to %s, want %s", got, want)
	}
	waitState(t, h, id, "done")
}

// TestCostWarningEachKind is PRJ-09 §2: each of block, mutex, trace and goroutineleak alone makes a recipe costly, and cpu and heap
// do not.
func TestCostWarningEachKind(t *testing.T) {
	for kind, want := range map[report.Kind]bool{
		report.KindBlock: true, report.KindMutex: true, report.KindTrace: true, report.KindGoroutineLeak: true,
		report.KindCPU: false, report.KindHeap: false,
	} {
		if got := costly(collector.Recipe{Kinds: []report.Kind{report.KindCPU, kind}}); got != want {
			t.Errorf("costly with %s = %v, want %v", kind, got, want)
		}
	}
}
