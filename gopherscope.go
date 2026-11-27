// File gopherscope.go holds the Scope, the entry point of the library: New builds it, Run collects and analyzes a recipe, Analyze
// analyzes profiles already taken, and Handler serves the web interface (RFC-0001 §4.1). The pipeline stages are wired in analyze.

package gopherscope

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	// The detector areas register their rules in init (ADR-0017): without these imports Default would be empty.
	_ "github.com/fsvxavier/gopherscope/detector/conc"
	_ "github.com/fsvxavier/gopherscope/detector/cpu"
	_ "github.com/fsvxavier/gopherscope/detector/ioint"
	_ "github.com/fsvxavier/gopherscope/detector/mem"
	_ "github.com/fsvxavier/gopherscope/detector/rt"
	"github.com/fsvxavier/gopherscope/httpapi"
	"github.com/fsvxavier/gopherscope/report"
)

// selfModule is the import path of this module. Its frames are the session itself and leave the analysis (RFC-0003 §5 R7).
const selfModule = "github.com/fsvxavier/gopherscope"

// startedAt is the time the package was initialized, taken as the start of the process for the uptime (RFC-0003 §5 R11).
var startedAt = time.Now()

// Scope is a configured GopherScope. It starts no goroutine and changes no sampling rate until Run is called (RFC-0001 §5 R2).
type Scope struct {
	cfg  config
	coll *collector.Runner

	mu   sync.Mutex
	apis map[string]http.Handler // the HTTP API of each public prefix, built once (api)
}

// New builds a Scope from the options. It fails early, with the option's error, when an option is not valid (RFC-0001 §5 R1).
func New(opts ...Option) (*Scope, error) {
	cfg := config{
		lang:       "pt-BR",
		thresholds: detector.DefaultThresholds(),
		detectors:  detector.Default(),
		logger:     slog.New(slog.DiscardHandler),
	}
	for _, o := range opts {
		if err := o(&cfg); err != nil {
			return nil, err
		}
	}
	return &Scope{cfg: cfg, coll: collector.New()}, nil
}

// Run collects the profiles of the recipe in one session, analyzes them and returns the report. The session is the only one that
// runs in the process: a second call during it returns ErrBusy. Its own samples are excluded by the pprof label set here.
func (s *Scope) Run(ctx context.Context, rc collector.Recipe) (*report.Report, error) {
	rep, _, err := s.session(ctx, rc, report.TriggerManual)
	return rep, err
}

// session collects the recipe, analyzes it and returns the report with the raw profiles it was made of. The raw profiles come back
// even when the collection or the analysis fails, so the HTTP API keeps them for a failed session (BE-F2-002).
func (s *Scope) session(ctx context.Context, rc collector.Recipe, trigger report.Trigger) (*report.Report, []collector.Raw, error) {
	var raws []collector.Raw
	var err error
	started := time.Now()
	// The label marks the samples of the session (RFC-0003 §5 R7); the collector goroutines inherit it.
	pprof.Do(ctx, pprof.Labels(analysis.SelfLabel, "1"), func(ctx context.Context) {
		raws, err = s.coll.Collect(ctx, rc)
	})
	if err != nil {
		return nil, raws, fmt.Errorf("gopherscope: run: %w", err)
	}
	in := make([]analysis.Input, 0, len(raws))
	for _, r := range raws {
		in = append(in, analysis.Input{Kind: r.Kind, Name: string(r.Kind), Data: r.Data, Text: r.Text, TakenAt: r.TakenAt, Duration: r.Duration, Skipped: r.Skipped})
	}
	rep, err := s.analyze(ctx, in, sessionOf(started, s.cfg.service, rc.Name, rc.Window, trigger), rc.Window)
	return rep, raws, err
}

// Analyze analyzes profiles already taken, from files or bytes, and returns the report. It fails with ErrNoProfiles when in is
// empty, and with the analysis error when no profile can be read.
func (s *Scope) Analyze(ctx context.Context, in []analysis.Input) (*report.Report, error) {
	if len(in) == 0 {
		return nil, ErrNoProfiles
	}
	// The window of an offline analysis is the longest input duration: the cpu rules need it (RFC-0004 §5 R6).
	var window time.Duration
	for _, x := range in {
		window = max(window, x.Duration)
	}
	return s.analyze(ctx, in, sessionOf(time.Now(), s.cfg.service, "", 0, report.TriggerManual), window)
}

// Handler returns the web interface. It is closed: until an authorizer is configured (BE-F2-003, ADR-0011) every request gets 403, so
// no endpoint is open by default. The routes it will serve are RFC-0009 §4.2.
func (s *Scope) Handler() http.Handler {
	return s.HandlerAt("")
}

// HandlerAt returns the web interface for the public prefix basePath (RFC-0009 §5 R3). It is closed, like Handler.
func (s *Scope) HandlerAt(basePath string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	})
}

// api returns the HTTP API of the Scope under basePath, built once per prefix over the Scope's own sessions (RFC-0009 §4.1). Handler
// and HandlerAt do not serve it yet: they stay closed until BE-F2-003 adds the authorizer.
func (s *Scope) api(basePath string) http.Handler {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h, ok := s.apis[basePath]; ok {
		return h
	}
	if s.apis == nil {
		s.apis = make(map[string]http.Handler)
	}
	h := httpapi.New(scopeService{s}, httpapi.Config{BasePath: basePath, Logger: s.cfg.logger, Busy: s.coll.Busy})
	s.apis[basePath] = h
	return h
}

// scopeService is the httpapi.Service of a Scope. It runs a session as Run does, under the id and the actor of the request, and returns
// the raw profiles with the report (RFC-0009 §10.1).
type scopeService struct {
	s *Scope
}

// Session implements httpapi.Service. The report carries the id and the actor that the HTTP layer gave the session.
func (ss scopeService) Session(ctx context.Context, rc collector.Recipe, meta httpapi.Meta) httpapi.Result {
	rep, raws, err := ss.s.session(ctx, rc, report.Trigger(meta.Trigger))
	if rep != nil {
		rep.Session.ID = meta.ID
		rep.Session.Actor = meta.Actor
	}
	return httpapi.Result{Report: rep, Raw: raws, Err: err}
}

// analyze runs the stages after the collection: the normalization, the detectors, the fusion, and the localized text.
func (s *Scope) analyze(ctx context.Context, in []analysis.Input, sess report.Session, window time.Duration) (*report.Report, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("gopherscope: analyze: %w", err)
	}
	meta := analysis.Meta{
		GoVersion:  runtime.Version(),
		MainModule: analysis.MainModuleFromBuildInfo(),
		Service:    s.cfg.service,
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		NumCPU:     runtime.NumCPU(),
		Uptime:     time.Since(startedAt),
		Window:     window,
	}
	b, err := analysis.Load(in, meta, analysis.Options{
		MainModule:   analysis.MainModuleFromBuildInfo(),
		MainPackage:  analysis.MainPackageFromBuildInfo(),
		UserPackages: s.cfg.userPackages,
		Exclude:      analysis.SelfMatcher(selfModule, selfModule+"/internal/testprog"),
	})
	if err != nil {
		return nil, fmt.Errorf("gopherscope: analyze: %w", err)
	}
	found, notEval, err := detector.Run(ctx, s.cfg.detectors, b, s.cfg.thresholds)
	if err != nil {
		return nil, fmt.Errorf("gopherscope: detect: %w", err)
	}
	fs := fuse(detector.Merge(found))
	warnings := b.Warnings()
	if v, ok := b.View(report.KindGoroutineLeak); ok && len(v.Match(func(analysis.StackSample) bool { return true })) == 0 {
		if msg, err := report.Message(s.cfg.lang, "goroutineleak_empty"); err == nil {
			warnings = append(warnings, msg)
		}
	}
	r := &report.Report{
		SchemaVersion: report.SchemaVersion,
		Session:       sess,
		Findings:      fs,
		NotEvaluated:  notEval,
		Warnings:      warnings,
		Thresholds:    s.cfg.thresholds.Values(),
		Summary:       summarize(fs),
		Profiles:      profileSummaries(b),
	}
	r.Localize(s.cfg.lang)
	return r, nil
}

// summarize counts the findings by severity and keeps the highest one (DER-02 §1).
func summarize(fs []report.Finding) report.Summary {
	sum := report.Summary{Counts: make(map[string]int64)}
	for _, f := range fs {
		sum.Counts[string(f.Severity)]++
		if sum.MaxSeverity == "" || f.Severity.Rank() > sum.MaxSeverity.Rank() {
			sum.MaxSeverity = f.Severity
		}
	}
	return sum
}

// sessionOf describes a session: its ID, its service, its instants, its recipe and its trigger. The ID is 128 random bits in hexadecimal, as
// DER-01 §1 item 6 requires.
func sessionOf(started time.Time, service, recipe string, window time.Duration, trigger report.Trigger) report.Session {
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	host, _ := os.Hostname()
	return report.Session{
		ID:         hex.EncodeToString(id),
		State:      report.StateDone,
		Service:    service,
		Recipe:     recipe,
		Trigger:    trigger,
		StartedAt:  started.UTC(),
		FinishedAt: time.Now().UTC(),
		Instance:   fmt.Sprintf("%s pid %d", host, os.Getpid()),
		GoVersion:  runtime.Version(),
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		NumCPU:     runtime.NumCPU(),
		UptimeNS:   int64(time.Since(startedAt)),
	}
}
