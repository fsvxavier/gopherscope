// File collect.go holds the subcommand collect: it fetches the profiles that a recipe needs from the /debug/pprof of a running process,
// in the groups of RFC-0013 §5 R3 and R4, writes them to a directory and hands them to analyze (RFC-0013 §4, §7). The target is the
// profiled process, so the report describes it. It does not keep the profiles between runs (PRJ-01 §5).

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/cmd/gopherscope/pkg/httpclient"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// maxProfileBytes is the size a profile may reach before collect refuses it (RFC-0013 §7). It is a variable only so that TestBodyLimit
// can lower it; the CLI never changes it.
var maxProfileBytes int64 = 256 << 20

// pairGapOverride, when not zero, replaces the PairGap of the recipe. The tests set it, so that a pair does not wait 60 s; the CLI
// never sets it (RFC-0013 §10.1).
var pairGapOverride time.Duration

// errNotExposed says that the target does not serve an optional profile (goroutineleak, RFC-0013 §5 R3). It is a warning, not an error.
var errNotExposed = errors.New("não exposto no alvo")

// pathOf is the path of each profile under the pprof base (the CPU profile is "profile", RFC-0013 §5 R3).
var pathOf = map[report.Kind]string{
	report.KindCPU: "profile", report.KindHeap: "heap", report.KindAllocs: "allocs", report.KindBlock: "block",
	report.KindMutex: "mutex", report.KindGoroutine: "goroutine", report.KindGoroutineLeak: "goroutineleak",
	report.KindThreadCreate: "threadcreate", report.KindTrace: "trace",
}

// fetchPlan is one request of a session: the profile at path under the pprof base, with its query. optional marks a profile the target
// may not serve (goroutineleak): its 404 is a warning (RFC-0013 §5 R3).
type fetchPlan struct {
	kind     report.Kind
	path     string
	query    url.Values
	optional bool
}

// headerFlag collects the --header values as an http.Header. Its error path never prints the value: flag.FlagSet would echo the raw
// text in its message, so collect reports a malformed header itself, without the value (RFC-0013 §7).
type headerFlag struct {
	h         http.Header
	malformed bool
}

// String returns nothing: the value of a header is never printed (RFC-0013 §7).
func (f *headerFlag) String() string { return "" }

// Set adds one "Nome: valor" header. A value without a colon, a bad name or a control character marks the flag malformed; Set does
// not fail, so that flag does not print the value.
func (f *headerFlag) Set(v string) error {
	name, value, ok := strings.Cut(v, ":")
	name, value = strings.TrimSpace(name), strings.TrimSpace(value)
	if !ok || !validName(name) || strings.IndexFunc(value, isControl) >= 0 {
		f.malformed = true
		return nil
	}
	if f.h == nil {
		f.h = http.Header{}
	}
	f.h.Add(name, value)
	return nil
}

// isControl reports whether r is a control character other than the tab, which a header value may not carry.
func isControl(r rune) bool { return (r < 0x20 && r != '\t') || r == 0x7f }

// validName reports whether name is a header name: a non-empty token of letters, digits and the characters RFC 9110 §5.6.2 allows.
func validName(name string) bool {
	for _, r := range name {
		tchar := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", r)
		if !tchar {
			return false
		}
	}
	return name != ""
}

// collect runs the subcommand. An interrupt (Ctrl+C) stops the collection; what was already taken is analysed (the task BE-F4-004).
func collect(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return collectWith(ctx, args, stdout, stderr)
}

// collectWith parses the flags, plans the requests of the recipe, fetches them and hands the files to analyze. It returns the exit code:
// 1 for a usage error, 2 when no profile was collected, otherwise what analyze returns.
func collectWith(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("collect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	recipe := fs.String("recipe", "full", "receita de PRJ-04 §4: "+strings.Join(collector.Names(), ", "))
	window := fs.Duration("window", 0, "janela de cpu, block, mutex e trace, em segundos inteiros; sem ela, a da receita")
	var hf headerFlag
	fs.Var(&hf, "header", "cabeçalho \"Nome: valor\" enviado a cada requisição; pode repetir. O valor não aparece em saída nem em log")
	outDir := fs.String("out-dir", "", "diretório dos perfis coletados; sem ele, um diretório temporário")
	timeout := fs.Duration("timeout", 10*time.Second, "prazo extra de cada requisição, além da janela")
	format := fs.String("format", "json", "formato do relatório: json, html, csv, docx ou pdf")
	out := fs.String("out", "", "arquivo de saída do relatório; sem ele, json e csv vão para a saída padrão")
	var userPkgs listFlag
	fs.Var(&userPkgs, "user-pkg", "prefixo de import do código do usuário; pode repetir")
	lang := fs.String("lang", "pt-BR", "idioma do texto: pt-BR, en-US ou es-ES")
	failOn := fs.String("fail-on", "", "sai com 3 quando houver problema nesta severidade ou acima")
	verbose := fs.Bool("verbose", false, "lista cada passo, sua duração e os nomes dos cabeçalhos em stderr")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() != 1 {
		say(stderr, "uso: gopherscope collect [opções] <url-base-do-pprof>, por exemplo http://host:6060/debug/pprof\n")
		return exitUsage
	}
	target, err := parseTarget(fs.Arg(0))
	if err != nil {
		say(stderr, "gopherscope collect: %v\n", err)
		return exitUsage
	}
	rc, ok := collector.Named(*recipe)
	if !ok {
		say(stderr, "gopherscope collect: receita %q desconhecida\n", *recipe)
		return exitUsage
	}
	if *window != 0 && (*window < time.Second || *window%time.Second != 0) {
		say(stderr, "gopherscope collect: --window deve ser um número inteiro de segundos, de 1s para cima\n")
		return exitUsage
	}
	if hf.malformed {
		say(stderr, "gopherscope collect: --header exige o formato \"Nome: valor\"; o valor não é mostrado\n")
		return exitUsage
	}
	if *failOn != "" && report.Severity(*failOn).Rank() == 0 {
		say(stderr, "gopherscope collect: severidade %q desconhecida\n", *failOn)
		return exitUsage
	}
	dir, err := collectDir(*outDir, stderr)
	if err != nil {
		say(stderr, "gopherscope collect: %v\n", err)
		return exitNoInput
	}
	if *verbose && len(hf.h) > 0 {
		say(stderr, "cabeçalhos do usuário: %s\n", strings.Join(slices.Sorted(maps.Keys(hf.h)), ", "))
	}
	// One client for the session: its deadline covers the longest window, plus --timeout (RFC-0013 §5 R3).
	win, tr := rc.Window, rc.TraceWindow
	if *window > 0 {
		win, tr = *window, *window
	}
	c := httpclient.New(*timeout+max(win, tr), hf.h)
	s := &session{c: c, base: target, dir: dir, gap: rc.PairGap, pair: rc.Pair, stderr: stderr, started: map[string]time.Time{}, names: map[string]int{}}
	if pairGapOverride > 0 {
		s.gap = pairGapOverride
	}
	start := time.Now()
	s.run(ctx, plan(rc, *window))
	step(*verbose, stderr, "coleta", start)
	if s.ok == 0 {
		say(stderr, "gopherscope collect: nenhum perfil coletado\n")
		return exitNoInput
	}
	args = []string{"--format", *format, "--lang", *lang}
	if *out != "" {
		args = append(args, "--out", *out)
	}
	for _, p := range userPkgs {
		args = append(args, "--user-pkg", p)
	}
	if *failOn != "" {
		args = append(args, "--fail-on", *failOn)
	}
	if *verbose {
		args = append(args, "--verbose")
	}
	return analyzeWith(append(args, s.files...), stdout, stderr, s.notes())
}

// collectDir returns the directory of the profiles: the one given, created if needed with mode 0700 (the profiles hold function names
// and goroutine dumps of the target), or a temporary one. The temporary directory is
// not removed, so the user keeps the profiles; its path is printed (RFC-0013 §8).
func collectDir(dir string, stderr io.Writer) (string, error) {
	if dir == "" {
		tmp, err := os.MkdirTemp("", "gopherscope-collect-")
		if err != nil {
			return "", err
		}
		say(stderr, "perfis em %s\n", tmp)
		return tmp, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// parseTarget checks the URL of the pprof base: http or https, with a host. The URL itself is never printed, since it may carry a
// password, so the messages do not repeat it.
func parseTarget(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("URL do alvo inválida")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("o alvo precisa ser http ou https")
	}
	if u.Host == "" {
		return nil, errors.New("o alvo não tem host")
	}
	return u, nil
}

// plan turns rc into the requests of one session, in the groups that run one after the other (RFC-0013 §5 R3, R4). The order is the
// first snapshots of the pairs, the window with cpu, block and mutex together (the only group that runs in parallel), the second
// snapshots of the pairs, and then each other profile alone. window replaces the windows of the recipe; zero keeps them.
func plan(rc collector.Recipe, window time.Duration) [][]fetchPlan {
	winDur, trDur := rc.Window, rc.TraceWindow
	if window > 0 {
		winDur, trDur = window, window
	}
	var first, second, others [][]fetchPlan
	var win []fetchPlan
	for _, k := range rc.Kinds {
		if k == report.KindCPU || k == report.KindBlock || k == report.KindMutex {
			win = append(win, fetchPlan{kind: k, path: pathOf[k], query: seconds(winDur)})
			continue
		}
		for _, p := range kindFetches(k, rc, trDur) {
			if slices.Contains(rc.Pair, k) {
				first = append(first, []fetchPlan{p})
				second = append(second, []fetchPlan{p})
			} else {
				others = append(others, []fetchPlan{p})
			}
		}
	}
	out := append([][]fetchPlan{}, first...)
	if len(win) > 0 {
		out = append(out, win)
	}
	out = append(out, second...)
	return append(out, others...)
}

// kindFetches returns the requests of one profile that is not windowed: heap with gc=1 when the recipe forces a GC, goroutine as the
// proto and the debug=2 dump (RFC-0013 §5 R3), goroutineleak as optional, and trace with its own window.
func kindFetches(k report.Kind, rc collector.Recipe, trDur time.Duration) []fetchPlan {
	switch k {
	case report.KindHeap:
		p := fetchPlan{kind: k, path: pathOf[k]}
		if rc.ForceGC {
			p.query = url.Values{"gc": {"1"}}
		}
		return []fetchPlan{p}
	case report.KindGoroutine:
		return []fetchPlan{{kind: k, path: pathOf[k]}, {kind: k, path: pathOf[k], query: url.Values{"debug": {"2"}}}}
	case report.KindGoroutineLeak:
		return []fetchPlan{{kind: k, path: pathOf[k], optional: true}}
	case report.KindTrace:
		return []fetchPlan{{kind: k, path: pathOf[k], query: seconds(trDur)}}
	}
	return []fetchPlan{{kind: k, path: pathOf[k]}}
}

// seconds is the query of a profile with a duration, in whole seconds (the server reads seconds as an integer).
func seconds(d time.Duration) url.Values {
	return url.Values{"seconds": {strconv.FormatInt(int64(d/time.Second), 10)}}
}

// fileName is the name of the profile's file in the directory of the session.
func fileName(p fetchPlan) string {
	switch {
	case p.kind == report.KindTrace:
		return "trace.out"
	case p.kind == report.KindGoroutine && p.query.Get("debug") == "2":
		return "goroutine.txt"
	case p.kind == report.KindCPU:
		return "cpu.pprof"
	}
	return pathOf[p.kind] + ".pprof"
}

// fetch requests one profile from the pprof base and returns its body. A status other than 200 is an error, except for an optional
// profile that answers 404, which is errNotExposed (RFC-0013 §5 R3).
func fetch(ctx context.Context, c *httpclient.Client, base *url.URL, p fetchPlan) ([]byte, error) {
	u := *base
	u.Path = strings.TrimSuffix(base.Path, "/") + "/" + p.path
	u.RawPath = ""
	u.RawQuery = p.query.Encode()
	body, status, err := c.Get(ctx, &u, maxProfileBytes)
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusOK:
		return body, nil
	case status == http.StatusNotFound && p.optional:
		return nil, errNotExposed
	}
	return nil, fmt.Errorf("o alvo respondeu %d", status)
}

// session runs the requests of one plan and keeps the files it got. The pair is what RFC-0013 §5 R3 asks for: the second snapshot of a
// pair waits until PairGap has passed since the first.
type session struct {
	c       *httpclient.Client
	base    *url.URL
	dir     string
	gap     time.Duration
	pair    []report.Kind
	stderr  io.Writer
	started map[string]time.Time // when the first snapshot of each pair request was taken
	names   map[string]int       // how many files of each name were written
	ok      int
	files   []string
	empty   []report.Kind // block or mutex profiles that came back with no samples
}

// run executes the groups in order. Inside a group the requests run in parallel; only the window has more than one. A cancelled ctx stops
// the run at the next group, and what was taken is still analysed.
func (s *session) run(ctx context.Context, groups [][]fetchPlan) {
	for _, g := range groups {
		if ctx.Err() != nil {
			return
		}
		data := make([][]byte, len(g))
		errs := make([]error, len(g))
		var wg sync.WaitGroup
		for i := range g {
			wg.Add(1)
			go func() {
				defer wg.Done()
				data[i], errs[i] = s.one(ctx, g[i])
			}()
		}
		wg.Wait()
		for i, p := range g {
			s.keep(p, data[i], errs[i])
		}
	}
}

// one fetches a request, first waiting out PairGap when it is the second snapshot of a pair.
func (s *session) one(ctx context.Context, p fetchPlan) ([]byte, error) {
	key := p.path + "?" + p.query.Encode()
	if t, seen := s.started[key]; seen {
		if wait := time.Until(t.Add(s.gap)); wait > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
	} else if slices.Contains(s.pair, p.kind) {
		s.started[key] = time.Now()
	}
	return fetch(ctx, s.c, s.base, p)
}

// keep writes a fetched profile to the directory, or says on stderr why it has none. The URL is not printed: a failure names the profile.
func (s *session) keep(p fetchPlan, data []byte, err error) {
	switch {
	case errors.Is(err, errNotExposed):
		say(s.stderr, "aviso: %s indisponível no alvo; a coleta segue sem ele\n", p.path)
		return
	case err != nil:
		say(s.stderr, "gopherscope collect: %s: %v\n", p.path, err)
		return
	}
	path := filepath.Join(s.dir, s.unique(fileName(p)))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		say(s.stderr, "gopherscope collect: %v\n", err)
		return
	}
	s.ok++
	s.files = append(s.files, path)
	if p.kind == report.KindBlock || p.kind == report.KindMutex {
		if emptyDelta(p.kind, path, data) {
			s.empty = append(s.empty, p.kind)
		}
	}
}

// unique returns name, or name with a number before the extension when a file of that name was already written (the second snapshot
// of a pair, as heap-2.pprof).
func (s *session) unique(name string) string {
	s.names[name]++
	n := s.names[name]
	if n == 1 {
		return name
	}
	ext := filepath.Ext(name)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), n, ext)
}

// notes returns the warnings collect adds to the report: a block or mutex profile with no samples means the target did not enable the
// rate, so the delta is empty and must not read as "no problem" (RFC-0013 §5 R3).
func (s *session) notes() []string {
	var out []string
	for _, k := range s.empty {
		setter := map[report.Kind]string{report.KindBlock: "runtime.SetBlockProfileRate", report.KindMutex: "runtime.SetMutexProfileFraction"}[k]
		out = append(out, fmt.Sprintf("o alvo não habilitou %s: o perfil veio vazio; no alvo, chame %s (RFC-0013 §5 R3)", k, setter))
	}
	return out
}

// emptyDelta reports whether a block or mutex profile came back with no samples. A profile that analysis cannot read is not empty:
// it is an error that analyze reports on its own.
func emptyDelta(kind report.Kind, name string, data []byte) bool {
	b, err := analysis.Load([]analysis.Input{{Kind: kind, Name: filepath.Base(name), Data: data}}, analysis.Meta{}, analysis.Options{})
	if err != nil {
		return false
	}
	v, ok := b.View(kind)
	if !ok {
		return true
	}
	n, err := v.Total("contentions")
	return err == nil && n == 0
}
