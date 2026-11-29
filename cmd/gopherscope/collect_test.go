// File collect_test.go tests the CLI gopherscope collect (RFC-0013 §9 T5, and the checks of BE-F4-004) against an httptest.Server that
// serves net/http/pprof for real, or a stub that answers every path. The tests that read real profiles do not call t.Parallel: the CPU
// profile and the execution trace are exclusive in the process.

package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/pprof"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// zeros is an endless reader of zero bytes, for the body that goes over the limit.
type zeros struct{}

// Read fills p with zeros and never ends.
func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// target is the process under collection: a server with net/http/pprof, or a stub that answers each path with a fixed body. It records
// the requests, the headers they carried and the pairs of requests that were in flight together.
type target struct {
	srv   *httptest.Server
	mux   *http.ServeMux
	stub  bool
	huge  bool            // the stub streams 1 GiB
	deny  map[string]bool // paths answered with 404
	onHit func()

	mu       sync.Mutex
	hits     []string // "path?query", in arrival order
	headers  []http.Header
	inflight map[string]bool
	overlaps [][2]string
}

// newTarget starts a target; deny lists the paths it answers with 404.
func newTarget(t *testing.T, stub bool, deny ...string) *target {
	t.Helper()
	tg := &target{stub: stub, deny: map[string]bool{}, inflight: map[string]bool{}}
	for _, d := range deny {
		tg.deny[d] = true
	}
	tg.mux = http.NewServeMux()
	tg.mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	tg.mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	tg.mux.HandleFunc("/debug/pprof/", pprof.Index)
	tg.srv = httptest.NewServer(tg)
	t.Cleanup(tg.srv.Close)
	return tg
}

// base is the URL the collector is given: the pprof prefix of the target (RFC-0013 §5 R3).
func (tg *target) base() string { return tg.srv.URL + "/debug/pprof" }

// ServeHTTP records the request and answers it as the target was set up.
func (tg *target) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Path
	if r.URL.RawQuery != "" {
		key += "?" + r.URL.RawQuery
	}
	tg.mu.Lock()
	tg.hits = append(tg.hits, key)
	tg.headers = append(tg.headers, r.Header.Clone())
	for other := range tg.inflight {
		tg.overlaps = append(tg.overlaps, [2]string{other, key})
	}
	tg.inflight[key] = true
	hook := tg.onHit
	tg.mu.Unlock()
	defer func() {
		tg.mu.Lock()
		delete(tg.inflight, key)
		tg.mu.Unlock()
	}()
	if hook != nil {
		hook()
	}
	switch {
	case tg.deny[r.URL.Path]:
		http.NotFound(w, r)
	case tg.huge:
		_, _ = io.CopyN(w, zeros{}, 4<<20)
	case tg.stub:
		time.Sleep(20 * time.Millisecond)
		_, _ = io.WriteString(w, "stub")
	default:
		tg.mux.ServeHTTP(w, r)
	}
}

// hitCount is the number of requests the target has received.
func (tg *target) hitCount() int {
	tg.mu.Lock()
	defer tg.mu.Unlock()
	return len(tg.hits)
}

// setPairGap shortens the wait between the two snapshots of a pair for one test (RFC-0013 §10.1).
func setPairGap(t *testing.T, d time.Duration) {
	t.Helper()
	old := pairGapOverride
	pairGapOverride = d
	t.Cleanup(func() { pairGapOverride = old })
}

// keysOf lists the requests of a plan as "path?query", group by group.
func keysOf(groups [][]fetchPlan) [][]string {
	var out [][]string
	for _, g := range groups {
		var ks []string
		for _, p := range g {
			k := p.path
			if q := p.query.Encode(); q != "" {
				k += "?" + q
			}
			ks = append(ks, k)
		}
		out = append(out, ks)
	}
	return out
}

// TestPlanPerRecipe: each recipe asks for its profiles in the groups of RFC-0013 §5 R3 and R4.
func TestPlanPerRecipe(t *testing.T) {
	cases := []struct {
		recipe string
		want   [][]string
	}{
		{"cpu-high", [][]string{{"profile?seconds=30"}}},
		{"memory-growth", [][]string{{"heap?gc=1"}, {"heap?gc=1"}, {"allocs"}}},
		{"latency-low-cpu", [][]string{{"block?seconds=30", "mutex?seconds=30"}, {"goroutine"}, {"goroutine?debug=2"}}},
		{"gc-latency", [][]string{{"allocs"}, {"trace?seconds=5"}}},
		{"goroutine-growth", [][]string{{"goroutine"}, {"goroutine?debug=2"}, {"goroutine"}, {"goroutine?debug=2"}, {"goroutineleak"}}},
		{"stuck", [][]string{{"goroutine"}, {"goroutine?debug=2"}}},
		{"full", [][]string{
			{"heap"}, {"goroutine"}, {"goroutine?debug=2"},
			{"profile?seconds=30", "block?seconds=30", "mutex?seconds=30"},
			{"heap"}, {"goroutine"}, {"goroutine?debug=2"},
			{"allocs"}, {"goroutineleak"}, {"threadcreate"}, {"trace?seconds=5"},
		}},
	}
	for _, c := range cases {
		rc, ok := collector.Named(c.recipe)
		if !ok {
			t.Fatalf("receita %s não existe", c.recipe)
		}
		if got := keysOf(plan(rc, 0)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.recipe, got, c.want)
		}
	}
}

// TestWindowDefault: without --window the recipe's windows are used: 30 s for cpu and 5 s for trace.
func TestWindowDefault(t *testing.T) {
	rc, _ := collector.Named("full")
	keys := keysOf(plan(rc, 0))
	if !contains(keys, "profile?seconds=30") || !contains(keys, "trace?seconds=5") {
		t.Fatalf("janelas padrão: %v", keys)
	}
}

// TestSeconds: with --window 1s the seconds of cpu, trace, block and mutex are 1; heap has no seconds; goroutine asks for debug=2.
func TestSeconds(t *testing.T) {
	rc, _ := collector.Named("full")
	keys := keysOf(plan(rc, time.Second))
	for _, want := range []string{"profile?seconds=1", "trace?seconds=1", "block?seconds=1", "mutex?seconds=1", "heap", "goroutine?debug=2"} {
		if !contains(keys, want) {
			t.Errorf("falta %s em %v", want, keys)
		}
	}
}

// contains reports whether want is one of the requests of keys.
func contains(keys [][]string, want string) bool {
	for _, g := range keys {
		for _, k := range g {
			if k == want {
				return true
			}
		}
	}
	return false
}

// TestOneAtATime (R4): while a profile is in flight, no other profile is requested, except cpu, block and mutex of the same window.
func TestOneAtATime(t *testing.T) {
	setPairGap(t, 5*time.Millisecond)
	tg := newTarget(t, true)
	exec(t, "collect", "--recipe", "full", "--window", "1s", "--out-dir", t.TempDir(), tg.base())
	window := map[string]bool{"/debug/pprof/profile": true, "/debug/pprof/block": true, "/debug/pprof/mutex": true}
	tg.mu.Lock()
	defer tg.mu.Unlock()
	for _, pair := range tg.overlaps {
		a, _, _ := strings.Cut(pair[0], "?")
		b, _, _ := strings.Cut(pair[1], "?")
		if !window[a] || !window[b] {
			t.Errorf("requisições sobrepostas fora da janela: %s e %s", pair[0], pair[1])
		}
	}
}

// TestCollectFull (T5): the full recipe writes every profile to the directory, with the second snapshots of the pairs numbered, and
// analyze prints the report with the trigger of the CLI.
func TestCollectFull(t *testing.T) {
	setPairGap(t, 10*time.Millisecond)
	tg := newTarget(t, false)
	dir := t.TempDir()
	code, out, errs := exec(t, "collect", "--recipe", "full", "--window", "1s", "--out-dir", dir, tg.base())
	if code == exitUsage {
		t.Fatalf("collect full: código %d, stderr %q", code, errs)
	}
	for _, f := range []string{"cpu.pprof", "heap.pprof", "heap-2.pprof", "allocs.pprof", "goroutine.pprof", "goroutine.txt",
		"threadcreate.pprof", "block.pprof", "mutex.pprof", "trace.out"} {
		fi, err := os.Stat(filepath.Join(dir, f))
		if err != nil || fi.Size() == 0 {
			t.Errorf("%s ausente ou vazio: %v", f, err)
		}
	}
	rep := decodeReport(t, out)
	if rep.Session.Trigger != report.TriggerCLI {
		t.Errorf("session.trigger = %q; quer %q", rep.Session.Trigger, report.TriggerCLI)
	}
}

// TestBlockNotEnabled (R3): block and mutex that come back empty are reported as "the target did not enable them", not as "no problem".
func TestBlockNotEnabled(t *testing.T) {
	setPairGap(t, 10*time.Millisecond)
	tg := newTarget(t, false)
	code, out, errs := exec(t, "collect", "--recipe", "latency-low-cpu", "--window", "1s", "--out-dir", t.TempDir(), tg.base())
	if code != exitOK {
		t.Fatalf("latency-low-cpu: código %d, stderr %q", code, errs)
	}
	rep := decodeReport(t, out)
	for _, k := range []string{"block", "mutex"} {
		if !containsSub(rep.Warnings, "o alvo não habilitou "+k) {
			t.Errorf("o relatório não traz o aviso de %s: %v", k, rep.Warnings)
		}
	}
}

// containsSub reports whether one of the messages contains sub.
func containsSub(msgs []string, sub string) bool {
	for _, m := range msgs {
		if strings.Contains(m, sub) {
			return true
		}
	}
	return false
}

// TestLeak404 (T5, R3): a target without goroutineleak answers 404 for it; the collection goes on and the exit code is 0.
func TestLeak404(t *testing.T) {
	setPairGap(t, 10*time.Millisecond)
	tg := newTarget(t, false, "/debug/pprof/goroutineleak")
	code, _, errs := exec(t, "collect", "--recipe", "goroutine-growth", "--out-dir", t.TempDir(), tg.base())
	if code != exitOK {
		t.Errorf("goroutineleak 404: código %d, quer 0; stderr %q", code, errs)
	}
	if !strings.Contains(errs, "goroutineleak indisponível no alvo") {
		t.Errorf("stderr não avisa o 404 de goroutineleak: %q", errs)
	}
}

// TestOther404: a 404 on heap is the error of that profile; the others go on. Only when every profile fails is the code 2.
func TestOther404(t *testing.T) {
	setPairGap(t, 10*time.Millisecond)
	tg := newTarget(t, false, "/debug/pprof/heap")
	code, _, errs := exec(t, "collect", "--recipe", "memory-growth", "--out-dir", t.TempDir(), tg.base())
	if code != exitOK || !strings.Contains(errs, "heap") {
		t.Errorf("heap 404 com allocs: código %d, quer 0; stderr %q", code, errs)
	}
	tg = newTarget(t, false, "/debug/pprof/heap", "/debug/pprof/allocs")
	code, _, errs = exec(t, "collect", "--recipe", "memory-growth", "--out-dir", t.TempDir(), tg.base())
	if code != exitNoInput {
		t.Errorf("todos falhando: código %d, quer 2; stderr %q", code, errs)
	}
}

// TestHeaderSent: --header reaches the target on every request, and may repeat.
func TestHeaderSent(t *testing.T) {
	setPairGap(t, 5*time.Millisecond)
	tg := newTarget(t, true)
	exec(t, "collect", "--recipe", "full", "--window", "1s", "--out-dir", t.TempDir(),
		"--header", "Authorization: Bearer tk-9Q2z", "--header", "X-Trace: 1", tg.base())
	tg.mu.Lock()
	defer tg.mu.Unlock()
	if len(tg.headers) == 0 {
		t.Fatal("nenhuma requisição chegou ao alvo")
	}
	for i, h := range tg.headers {
		if h.Get("Authorization") != "Bearer tk-9Q2z" || h.Get("X-Trace") != "1" {
			t.Errorf("requisição %d sem os cabeçalhos: %v", i, h)
		}
	}
}

// TestHeaderNeverLogged (§7): with --verbose and with a connection error, the value of the header appears in neither stream; the name
// does. A malformed header is refused without its value in the message.
func TestHeaderNeverLogged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL + "/debug/pprof"
	srv.Close()
	code, out, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--verbose",
		"--header", "Authorization: Bearer tk-9Q2z", base)
	if code != exitNoInput {
		t.Errorf("alvo fora do ar: código %d, quer 2", code)
	}
	if strings.Contains(out+errs, "tk-9Q2z") {
		t.Errorf("o valor do cabeçalho apareceu na saída: %q", errs)
	}
	if !strings.Contains(errs, "Authorization") {
		t.Errorf("o nome do cabeçalho não aparece em --verbose: %q", errs)
	}
	code, _, errs = exec(t, "collect", "--recipe", "cpu-high", "--header", "Authorization Bearer tk-9Q2z", base)
	if code != exitUsage || strings.Contains(errs, "tk-9Q2z") {
		t.Errorf("cabeçalho sem dois-pontos: código %d, stderr %q", code, errs)
	}
}

// TestOnlyHTTP (§7): file, gopher and ftp are refused with code 1; http and https are accepted, and an https target whose certificate
// does not verify is an error of reading (code 2), not a skipped check.
func TestOnlyHTTP(t *testing.T) {
	for _, raw := range []string{"file:///etc/passwd", "gopher://x/debug/pprof", "ftp://x/debug/pprof", "http://", "::bad"} {
		if code, _, _ := exec(t, "collect", "--recipe", "cpu-high", raw); code != exitUsage {
			t.Errorf("%s: código %d, quer 1", raw, code)
		}
	}
	tg := newTarget(t, true)
	if code, _, _ := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--out-dir", t.TempDir(), tg.base()); code == exitUsage {
		t.Errorf("http: código 1; quer aceito")
	}
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "stub") }))
	defer tls.Close()
	code, _, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--out-dir", t.TempDir(), tls.URL+"/debug/pprof")
	if code != exitNoInput {
		t.Errorf("https com certificado não verificado: código %d, quer 2; stderr %q", code, errs)
	}
}

// TestTimeout: a target that never answers ends each request at --timeout plus the window, without hanging; the code is 2.
func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()
	start := time.Now()
	code, _, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--timeout", "100ms",
		"--out-dir", t.TempDir(), srv.URL+"/debug/pprof")
	if code != exitNoInput {
		t.Errorf("alvo mudo: código %d, quer 2; stderr %q", code, errs)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("a coleta travou: %v", d)
	}
}

// TestBodyLimit: a target whose profile goes over the limit (1 MiB here, 256 MiB in the CLI) is cut, with an error (RFC-0013 §7).
func TestBodyLimit(t *testing.T) {
	old := maxProfileBytes
	maxProfileBytes = 1 << 20
	t.Cleanup(func() { maxProfileBytes = old })
	tg := newTarget(t, true)
	tg.huge = true
	code, _, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--out-dir", t.TempDir(), tg.base())
	if code != exitNoInput || !strings.Contains(errs, "maior que") {
		t.Errorf("corpo de 1 GiB: código %d, stderr %q", code, errs)
	}
}

// TestOutDirDefault: without --out-dir the profiles go to a temporary directory whose path is printed on stderr, and they stay there.
func TestOutDirDefault(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	tg := newTarget(t, true)
	_, _, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", tg.base())
	idx := strings.Index(errs, tmp)
	if idx < 0 {
		t.Fatalf("stderr não traz o diretório temporário: %q", errs)
	}
	line := strings.TrimSpace(errs[idx:])
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	if _, err := os.Stat(filepath.Join(line, "cpu.pprof")); err != nil {
		t.Errorf("o perfil não ficou no diretório anunciado: %v", err)
	}
}

// TestOutDirNotDirectory: an --out-dir that is a file is an error of reading, with code 2.
func TestOutDirNotDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "arquivo")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tg := newTarget(t, true)
	if code, _, _ := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--out-dir", file, tg.base()); code != exitNoInput {
		t.Errorf("out-dir é arquivo: código %d, quer 2", code)
	}
}

// TestCtrlC: an interrupt during the first request stops the collection; nothing else is requested, and the run ends.
func TestCtrlC(t *testing.T) {
	setPairGap(t, 5*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tg := newTarget(t, true)
	tg.onHit = cancel
	var out, errb strings.Builder
	code := collectWith(ctx, []string{"--recipe", "full", "--window", "1s", "--out-dir", t.TempDir(), tg.base()}, &out, &errb)
	tg.mu.Lock()
	defer tg.mu.Unlock()
	if len(tg.hits) > 3 {
		t.Errorf("a coleta continuou depois do sinal: %d requisições", len(tg.hits))
	}
	if code != exitNoInput {
		t.Errorf("sinal antes do primeiro perfil: código %d, quer 2", code)
	}
}

// TestUsage: the arguments that the contract refuses are code 1, and the message does not carry the value of a header.
func TestUsage(t *testing.T) {
	base := "http://127.0.0.1:1/debug/pprof"
	cases := [][]string{
		{"collect"},
		{"collect", "--recipe", "nope", base},
		{"collect", "--window", "500ms", base},
		{"collect", "--window", "1500ms", base},
		{"collect", "--insecure-skip-verify", base},
		{"collect", "--header", "Authorization Bearer tk-9Q2z", base},
		{"collect", "--header", "Bad Name: tk-9Q2z", base},
		{"collect", "--header", "X-A: tk\x01-9Q2z", base},
		{"collect", "--recipe", "cpu-high", base, "extra"},
	}
	for _, args := range cases {
		code, _, errs := exec(t, args...)
		if code != exitUsage {
			t.Errorf("%v: código %d, quer 1", args, code)
		}
		if strings.Contains(errs, "tk-9Q2z") {
			t.Errorf("%v: o valor do cabeçalho apareceu no erro: %q", args, errs)
		}
	}
}

// TestPlanNoWindowKinds: a recipe without windowed profiles still plans its groups when the window is given.
func TestPlanNoWindowKinds(t *testing.T) {
	rc, _ := collector.Named("memory-growth")
	if got := keysOf(plan(rc, time.Second)); len(got) != 3 {
		t.Errorf("memory-growth com --window: %v", got)
	}
}

// TestPairWaitCancelled: an interrupt while the second snapshot of a pair waits for PairGap stops the wait, and the run ends.
func TestPairWaitCancelled(t *testing.T) {
	setPairGap(t, time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	tg := newTarget(t, true)
	var out, errb strings.Builder
	start := time.Now()
	code := collectWith(ctx, []string{"--recipe", "memory-growth", "--out-dir", t.TempDir(), tg.base()}, &out, &errb)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("a espera do par não foi interrompida: %v", d)
	}
	if code != exitNoInput {
		t.Errorf("interrompido no segundo retrato: código %d, quer 2", code)
	}
	tg.mu.Lock()
	defer tg.mu.Unlock()
	if len(tg.hits) != 1 {
		t.Errorf("requisições após a interrupção: %v", tg.hits)
	}
}

// TestWriteFailure: a directory that vanishes during the collection is reported per profile; the others are not written either.
func TestWriteFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "perfis")
	tg := newTarget(t, true)
	tg.onHit = func() { _ = os.RemoveAll(dir) }
	code, _, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--out-dir", dir, tg.base())
	if code != exitNoInput || !strings.Contains(errs, "gopherscope collect:") {
		t.Errorf("diretório sumido: código %d, stderr %q", code, errs)
	}
}

// TestMkdirTempFails: without --out-dir and without a usable temporary directory, collect stops with code 2.
func TestMkdirTempFails(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "nao-existe"))
	tg := newTarget(t, true)
	if code, _, _ := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", tg.base()); code != exitNoInput {
		t.Errorf("sem diretório temporário: código %d, quer 2", code)
	}
}

// TestEmptyDelta: a block or mutex profile counts as empty only when it loads and has no contentions; anything else is not called empty.
func TestEmptyDelta(t *testing.T) {
	garbage := []byte("não é um perfil")
	if emptyDelta(report.KindBlock, "x.pprof", garbage) {
		t.Error("perfil ilegível marcado como vazio")
	}
	heap, err := os.ReadFile(churnHeap)
	if err != nil {
		t.Fatal(err)
	}
	if emptyDelta(report.KindBlock, "x.pprof", heap) {
		t.Error("heap lido como block: não é vazio, não tem a visão de block")
	}
}

// TestCollectForwardsFlags: the flags of the report (format, out, lang, user-pkg, fail-on, verbose) reach analyze.
func TestCollectForwardsFlags(t *testing.T) {
	tg := newTarget(t, false)
	out := filepath.Join(t.TempDir(), "r.html")
	code, _, errs := exec(t, "collect", "--recipe", "cpu-high", "--window", "1s", "--out-dir", t.TempDir(),
		"--format", "html", "--out", out, "--lang", "en-US", "--user-pkg", "github.com/acme/app", "--fail-on", "critical",
		"--verbose", tg.base())
	if code != exitOK && code != exitFailOn {
		t.Fatalf("código %d; stderr %q", code, errs)
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		t.Errorf("o relatório não foi escrito em --out: %v", err)
	}
	if !strings.Contains(errs, "passo coleta") || !strings.Contains(errs, "passo analise") {
		t.Errorf("--verbose não lista os passos: %q", errs)
	}
}

// TestHelpAndFailOn: -h is not an error, and a severity that does not exist is a usage error.
func TestHelpAndFailOn(t *testing.T) {
	if code, _, _ := exec(t, "collect", "-h"); code != exitOK {
		t.Errorf("-h: código %d, quer 0", code)
	}
	if code, _, _ := exec(t, "collect", "--fail-on", "bogus", "http://127.0.0.1:1/debug/pprof"); code != exitUsage {
		t.Errorf("--fail-on desconhecido: código %d, quer 1", code)
	}
}
