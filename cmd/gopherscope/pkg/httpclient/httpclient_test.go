// File httpclient_test.go tests the outbound client of collect (RFC-0013 §5 R3, §7): the deadline of a request, the byte limit of a body,
// the schemes accepted, and the user headers, which never reach a second host on a redirect.

package httpclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// mustURL parses s or stops the test.
func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// TestGetLimit: a body longer than maxBytes is an error, and one that fits comes back whole.
func TestGetLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 100))
	}))
	defer srv.Close()
	c := New(time.Second, nil)
	if _, _, err := c.Get(context.Background(), mustURL(t, srv.URL), 10); err == nil {
		t.Fatal("corpo de 100 bytes com limite de 10: quer erro")
	}
	body, status, err := c.Get(context.Background(), mustURL(t, srv.URL), 100)
	if err != nil || status != http.StatusOK || len(body) != 100 {
		t.Fatalf("corpo de 100 bytes com limite de 100: status %d, %d bytes, erro %v", status, len(body), err)
	}
}

// TestTimeout: a target that never answers ends the request at the deadline, with an error.
func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()
	start := time.Now()
	if _, _, err := New(50*time.Millisecond, nil).Get(context.Background(), mustURL(t, srv.URL), 1024); err == nil {
		t.Fatal("alvo que não responde: quer erro de prazo")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("a requisição não respeitou o prazo: %v", d)
	}
}

// TestOnlyHTTP: a scheme other than http or https is refused before any connection (RFC-0013 §7).
func TestOnlyHTTP(t *testing.T) {
	c := New(time.Second, nil)
	for _, raw := range []string{"file:///etc/passwd", "gopher://x/", "ftp://x/"} {
		if _, _, err := c.Get(context.Background(), mustURL(t, raw), 1024); err == nil {
			t.Errorf("%s: quer erro de esquema", raw)
		}
	}
}

// TestBadURL: a URL that cannot become a request is an error, and the error does not carry the password of its userinfo.
func TestBadURL(t *testing.T) {
	u := &url.URL{Scheme: "http", User: url.UserPassword("ana", "senha-secreta"), Host: "a b"}
	_, _, err := New(time.Second, nil).Get(context.Background(), u, 1024)
	if err == nil {
		t.Fatal("host inválido: quer erro")
	}
	if strings.Contains(err.Error(), "senha-secreta") {
		t.Fatalf("o erro expõe a senha: %v", err)
	}
}

// TestConnectionRefused: a target that is down is an error, and the error does not carry the user headers.
func TestConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close()
	h := http.Header{}
	h.Set("Authorization", "Bearer tk-9Q2z")
	_, _, err := New(time.Second, h).Get(context.Background(), mustURL(t, base), 1024)
	if err == nil {
		t.Fatal("alvo fora do ar: quer erro")
	}
	if strings.Contains(err.Error(), "tk-9Q2z") {
		t.Fatalf("o erro expõe o valor do cabeçalho: %v", err)
	}
}

// TestRedirectDropsHeader: the user header reaches the first host and every request of it, and it is removed when a redirect moves to
// another host (port included, since two test servers share the address and differ only by port).
func TestRedirectDropsHeader(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	record := func(key string, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seen[key] = r.Header.Get("Authorization")
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record("other", r)
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/same", http.StatusFound)
		case "/same":
			record("same", r)
			http.Redirect(w, r, other.URL+"/x", http.StatusFound)
		}
	}))
	defer first.Close()
	h := http.Header{}
	h.Set("Authorization", "Bearer tk-9Q2z")
	status, err := func() (int, error) {
		_, st, err := New(time.Second, h).Get(context.Background(), mustURL(t, first.URL+"/start"), 1024)
		return st, err
	}()
	if err != nil || status != http.StatusOK {
		t.Fatalf("redirecionamento: status %d, erro %v", status, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got := seen["same"]; got != "Bearer tk-9Q2z" {
		t.Errorf("mesmo host: Authorization = %q; quer o cabeçalho do usuário", got)
	}
	if got := seen["other"]; got != "" {
		t.Errorf("outro host: Authorization = %q; quer vazio", got)
	}
}

// TestTooManyRedirects: a redirect loop stops at the hop limit with an error.
func TestTooManyRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer srv.Close()
	if _, _, err := New(time.Second, nil).Get(context.Background(), mustURL(t, srv.URL), 1024); err == nil {
		t.Fatal("laço de redirecionamento: quer erro")
	}
}

// TestBodyReadError: a body that the target cuts mid-way is an error of reading, not a short body.
func TestBodyReadError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "parcial")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	defer srv.Close()
	if _, _, err := New(time.Second, nil).Get(context.Background(), mustURL(t, srv.URL), 1024); err == nil {
		t.Fatal("corpo cortado: quer erro")
	}
}

// TestRedirectDowngradeDropsHeader: a redirect from https to http keeps the host (default ports) and still drops the user headers, so
// that they do not go out in clear; a redirect inside https keeps them.
func TestRedirectDowngradeDropsHeader(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "Bearer tk-9Q2z")
	c := New(time.Second, h)
	first, _ := http.NewRequest(http.MethodGet, "https://alvo.example/debug/pprof/heap", nil)
	for _, tc := range []struct {
		to   string
		keep bool
	}{{"https://alvo.example/outro", true}, {"http://alvo.example/outro", false}, {"https://outro.example/x", false}} {
		next, _ := http.NewRequest(http.MethodGet, tc.to, nil)
		next.Header = h.Clone()
		if err := c.checkRedirect(next, []*http.Request{first}); err != nil {
			t.Fatal(err)
		}
		if got := next.Header.Get("Authorization") != ""; got != tc.keep {
			t.Errorf("redirect para %s: cabeçalho mantido = %v; quer %v", tc.to, got, tc.keep)
		}
	}
}

// TestRedirectDropsNonCanonicalHeader: a header given with a lower-case name reaches the first host and not the second.
func TestRedirectDropsNonCanonicalHeader(t *testing.T) {
	var first, second string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { second = r.Header.Get("X-Token") }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first = r.Header.Get("X-Token")
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	c := New(time.Second, http.Header{"x-token": {"tk-9Q2z"}})
	if _, _, err := c.Get(context.Background(), mustURL(t, srv.URL), 1024); err != nil {
		t.Fatal(err)
	}
	if first == "" || second != "" {
		t.Errorf("X-Token: primeiro host %q, segundo host %q; quer o valor e vazio", first, second)
	}
}

// TestErrorsHaveNoUserinfo: neither the user name nor the password of the URL, nor a header value, reaches an error.
func TestErrorsHaveNoUserinfo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	raw := strings.Replace(srv.URL, "http://", "http://tok-7Kq:pw-3Zx@", 1)
	srv.Close()
	h := http.Header{}
	h.Set("Authorization", "Bearer tk-9Q2z")
	_, _, err := New(time.Second, h).Get(context.Background(), mustURL(t, raw+"/x"), 1024)
	if err == nil {
		t.Fatal("alvo fora do ar: quer erro")
	}
	for _, s := range []string{"tok-7Kq", "pw-3Zx", "tk-9Q2z"} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("o erro traz %q: %v", s, err)
		}
	}
}

// TestSlowBodyTimesOut (slowloris): a body that trickles in is cut by the deadline of the request, not read for ever.
func TestSlowBodyTimesOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i < 100 && r.Context().Err() == nil; i++ {
			_, _ = io.WriteString(w, "x")
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer srv.Close()
	start := time.Now()
	_, _, err := New(300*time.Millisecond, nil).Get(context.Background(), mustURL(t, srv.URL), 1<<20)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("corpo lento: erro %v depois de %v; quer erro em cerca de 300 ms", err, time.Since(start))
	}
}

// TestContentLengthOverLimit: a declared length over the limit is refused before the body is read.
func TestContentLengthOverLimit(t *testing.T) {
	read := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-read
	}))
	defer srv.Close()
	defer close(read)
	start := time.Now()
	_, _, err := New(5*time.Second, nil).Get(context.Background(), mustURL(t, srv.URL), 1024)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("Content-Length acima do limite: erro %v depois de %v", err, time.Since(start))
	}
}
