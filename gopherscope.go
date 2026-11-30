// File gopherscope.go holds the Scope, the entry point of the library: New builds it, Run collects and analyzes a recipe, Analyze
// analyzes profiles already taken, and Handler serves the web interface (RFC-0001 §4.1). The pipeline stages are wired in analyze. The
// Scope builds its HTTP API once, with one store and one runner for all the prefixes it is mounted under (RFC-0012 §5 R2, R6).

package gopherscope

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"runtime"
	"runtime/pprof"
	"slices"
	"sync"
	"sync/atomic"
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
	"github.com/fsvxavier/gopherscope/render/csv"
	"github.com/fsvxavier/gopherscope/render/docx"
	"github.com/fsvxavier/gopherscope/report"
)

// The thresholds of the exemplars (RFC-0014 §5 R10, R13): how many identifiers a finding keeps and the least share an identifier needs.
func init() {
	detector.DeclareThreshold("analysis.max_exemplars", 5, "count", detector.Domain{Min: 1, Max: math.Inf(1)})
	detector.DeclareThreshold("analysis.min_exemplar_share", 0.01, "ratio", detector.Domain{Min: 0, Max: 1})
}

// selfModule is the import path of this module. Its frames are the session itself and leave the analysis (RFC-0003 §5 R7).
const selfModule = "github.com/fsvxavier/gopherscope"

// startedAt is the time the package was initialized, taken as the start of the process for the uptime (RFC-0003 §5 R11).
var startedAt = time.Now()

// Scope is a configured GopherScope. It starts no goroutine and changes no sampling rate until Run is called (RFC-0001 §5 R2), except
// the goroutine of WithTrigger, which New starts only when that option is given (RFC-0012 §5 R8).
// Its flight recorder, when WithFlightRecorder gives one, runs from New until Close.
type Scope struct {
	cfg    config
	coll   *collector.Runner
	api    http.Handler      // the HTTP API, built once by New: one store and one runner for the whole Scope
	flight *collector.Flight // the flight recorder of WithFlightRecorder, nil without it (RFC-0008 §5 R6)
	closed chan struct{}     // closed by Close: it cancels the session in progress
	once   sync.Once
	// lastEnd is the end, in Unix nanoseconds, of the last session of the HTTP API or of the trigger. The MinInterval of both counts from
	// it (RFC-0012 §5 R2); a direct Run does not move it. Zero until one ends.
	lastEnd atomic.Int64
}

// New builds a Scope from the options. It fails early, with the option's error, when an option is not valid (RFC-0001 §5 R1). It fails
// too when WithAuthorizer and WithInsecureNoAuth are given together. It starts no goroutine unless WithTrigger is given.
func New(opts ...Option) (*Scope, error) {
	cfg := config{
		lang:            "pt-BR",
		thresholds:      detector.DefaultThresholds(),
		detectors:       detector.Default(),
		logger:          slog.New(slog.DiscardHandler),
		limits:          DefaultLimits(),
		maxProfileBytes: defaultMaxProfileBytes,
		maskedKeys:      slices.Clone(analysis.DefaultMaskedKeys),
		exemplarKeys:    []string{"trace_id", "span_id"},
	}
	for _, o := range opts {
		if err := o(&cfg); err != nil {
			return nil, err
		}
	}
	known := map[string]bool{}
	for _, code := range report.Codes() {
		known[code] = true
	}
	for _, d := range cfg.detectors {
		known[d.Code()] = true
	}
	for _, sp := range cfg.suppressions {
		if !known[sp.Code] {
			return nil, fmt.Errorf("gopherscope: option WithSuppression: code %q is neither in the catalog nor in WithDetectors", sp.Code)
		}
	}
	if cfg.insecure && cfg.authorizer != nil {
		return nil, fmt.Errorf("gopherscope: options WithAuthorizer and WithInsecureNoAuth cannot be given together")
	}
	exporters, err := exporterSet(cfg.exporters)
	if err != nil {
		return nil, err
	}
	if cfg.store == nil {
		cfg.store = httpapi.NewMemStore(cfg.limits.MaxSessions, cfg.limits.MaxStoreBytes)
	}
	s := &Scope{cfg: cfg, coll: collector.New(), closed: make(chan struct{})}
	if cfg.insecure {
		cfg.logger.Warn("gopherscope.insecure", "reason", "WithInsecureNoAuth: every request of the API is allowed")
	}
	s.api = httpapi.New(scopeService{s}, httpapi.Config{
		Logger:         cfg.logger,
		Busy:           s.coll.Busy,
		LastEnd:        s.lastSessionEnd,
		Lang:           cfg.lang,
		Store:          cfg.store,
		Authorize:      s.authorize,
		MinInterval:    cfg.limits.MinInterval,
		MaxCPUWindow:   cfg.limits.MaxCPUWindow,
		MaxTraceWindow: cfg.limits.MaxTraceWindow,
		TrustProxy:     cfg.trustProxy,
		Exporters:      exporters,
		OnDenied:       s.denied,
	})
	// The recorder is the last thing New starts: every option has been checked before it (RFC-0008 §5 R6).
	if cfg.flight != nil {
		f, err := collector.NewFlight(*cfg.flight)
		if err != nil {
			return nil, fmt.Errorf("gopherscope: option WithFlightRecorder: %w", err)
		}
		s.flight = f
	}
	// The trigger is the last thing New starts, so a failure above leaves no goroutine behind (RFC-0012 §5 R8).
	if cfg.trigger != nil {
		s.startTrigger(*cfg.trigger)
	}
	return s, nil
}

// lastSessionEnd returns the end of the last session of the API or the trigger, or the zero time when none has ended.
func (s *Scope) lastSessionEnd() time.Time {
	if n := s.lastEnd.Load(); n != 0 {
		return time.Unix(0, n)
	}
	return time.Time{}
}

// Close stops the trigger and the flight recorder of the Scope, and cancels the session in progress, which then ends with the cancellation
// (ADR-0006).
// It does not wait for that session, nor for the trigger goroutine, to return: both end on their own right after Close, and the goroutine
// cannot be waited for here because an Observer, which runs on it, may call Close itself. It can be called again.
func (s *Scope) Close() error {
	s.once.Do(func() { close(s.closed) })
	if s.flight == nil {
		return nil
	}
	return s.flight.Close()
}

// Run collects the profiles of the recipe in one session, analyzes them and returns the report. The session is the only one that
// runs in the process: a second call during it returns ErrBusy. Its own samples are excluded by the pprof label set here.
func (s *Scope) Run(ctx context.Context, rc collector.Recipe) (*report.Report, error) {
	rep, _, err := s.session(ctx, rc, sessionMeta{trigger: report.TriggerManual, parent: ctx})
	return rep, err
}

// sessionMeta is what a session is known by: its identifier and actor, its trigger, and the context of whoever asked for it (Event.Parent).
type sessionMeta struct {
	id      string
	actor   string
	trigger report.Trigger
	parent  context.Context
	limited bool // the session of the HTTP API or of the trigger: its end counts for MinInterval; a direct Run is not limited (RFC-0012 §5 R2)
}

// session collects the recipe, analyzes it and returns the report with the raw profiles it was made of. The raw profiles come back
// even when the collection or the analysis fails, so the HTTP API keeps them for a failed session (BE-F2-002). A panic on this path
// becomes the error of the session (RFC-0012 §5 R7). The raw profiles are masked before they are kept (R5).
func (s *Scope) session(ctx context.Context, rc collector.Recipe, m sessionMeta) (rep *report.Report, raws []collector.Raw, err error) {
	if m.id == "" {
		m.id = newSessionID()
	}
	started := time.Now()
	// Both defers run in reverse order: recoverPanic first turns a panic into err, then endEvent publishes the end of the session (RFC-0014 §5 R1).
	var began bool
	defer func() { s.endEvent(m, rc.Name, started, began, rep, err) }()
	defer recoverPanic(&err)
	// Close cancels the session: the goroutine below ends with the session, so it is not a permanent one (ADR-0006).
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-s.closed:
			cancel()
		case <-ctx.Done():
		}
	}()
	// The label marks the samples of the session (RFC-0003 §5 R7); the collector goroutines inherit it. The hooks use the labelled context,
	// so an observer called from a hook keeps the label, and Do restores the labels of the caller when it returns.
	// The rates of the window are read on the session goroutine, in the last StepDone, before CollectWith returns and frees the slot:
	// after that another session of the same Runner may have changed them (B1 of the review of PR #88).
	var rates collector.Rates
	pprof.Do(ctx, pprof.Labels(analysis.SelfLabel, "1"), func(lctx context.Context) {
		hooks := collector.Hooks{
			StepDone: func(st collector.StepDone) {
				rates = s.coll.LastRates()
				if len(s.cfg.observers) > 0 {
					s.publish(lctx, Event{Kind: EventStepEnd, Time: time.Now(), SessionID: m.id, Recipe: rc.Name, Trigger: string(m.trigger),
						Parent: m.parent, Step: &StepInfo{Name: st.Name, Start: st.Start, End: st.End, Skipped: st.Skipped}})
				}
			},
		}
		if len(s.cfg.observers) > 0 {
			hooks.Started = func() {
				began = true
				s.publish(lctx, Event{Kind: EventSessionStart, Time: time.Now(), SessionID: m.id, Recipe: rc.Name, Trigger: string(m.trigger), Parent: m.parent})
			}
		}
		raws, err = s.coll.CollectWith(lctx, rc, hooks)
	})
	// A session refused as busy never ran, so it does not move the end that MinInterval counts from (RFC-0012 §5 R2).
	if m.limited && !errors.Is(err, collector.ErrBusy) {
		defer func() { s.lastEnd.Store(now().UnixNano()) }()
	}
	// The raws are masked before the error is looked at: a cancelled or failed session keeps the profiles already taken, and a download
	// serves them in any final state (RFC-0012 §5 R5).
	s.maskRaws(raws)
	if err != nil {
		return nil, raws, fmt.Errorf("gopherscope: run: %w", err)
	}
	in := make([]analysis.Input, 0, len(raws))
	for _, r := range raws {
		// The trace goes in with its bytes: analysis keeps them for tracex and does not parse them as pprof (RFC-0008 §10.1, 2026-11-27).
		in = append(in, analysis.Input{Kind: r.Kind, Name: string(r.Kind), Data: r.Data, Text: r.Text, TakenAt: r.TakenAt, Duration: r.Duration, Skipped: r.Skipped})
	}
	analysisStart := time.Now()
	sess := sessionOf(m, started, s.cfg.service, rc.Name, rc.Window)
	sess.Steps = stepsOf(raws)
	// The main module is the profiled program's only on a live session; offline (the CLI) it would be the CLI's own module.
	sess.MainModule = analysis.MainModuleFromBuildInfo()
	sess.Rates = report.Rates{BlockRateNS: int64(rates.Block), MutexFraction: int64(rates.MutexFraction), MemProfileRateBytes: int64(runtime.MemProfileRate)}
	rep, err = s.analyze(ctx, in, sess, rc.Window)
	if err == nil && len(s.cfg.observers) > 0 {
		// The analysis is the last step: its end comes before the end of the session (RFC-0014 §4.1, §5 R1).
		s.publish(ctx, Event{Kind: EventStepEnd, Time: time.Now(), SessionID: m.id, Recipe: rc.Name, Trigger: string(m.trigger), Parent: m.parent,
			Step: &StepInfo{Name: "analyze", Start: analysisStart, End: time.Now()}})
	}
	return rep, raws, err
}

// maskRaws replaces the bytes of each raw pprof profile with the same profile with its sensitive labels masked (RFC-0012 §5 R5), so a
// download serves what the report was made of. The execution trace is not a pprof profile and is kept as it is. A profile that cannot
// be masked is dropped: it would not be analysed either, and its labels must not reach a download.
// A profile above max_profile_bytes is dropped first, before it is parsed, with the same reason Load gives (RFC-0012 §5 R9).
func (s *Scope) maskRaws(raws []collector.Raw) {
	for i := range raws {
		r := &raws[i]
		if s.cfg.maxProfileBytes > 0 && int64(len(r.Data)) > s.cfg.maxProfileBytes {
			r.Data, r.Text, r.Skipped = nil, nil, "profile larger than max_profile_bytes"
		}
	}
	if len(s.cfg.maskedKeys) == 0 {
		return
	}
	for i := range raws {
		r := &raws[i]
		if r.Kind == report.KindTrace || len(r.Data) == 0 {
			continue
		}
		masked, err := analysis.MaskProfileBytes(r.Data, s.cfg.maskedKeys)
		if err != nil {
			r.Data = nil
			continue
		}
		r.Data = masked
	}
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
	return s.analyze(ctx, in, sessionOf(sessionMeta{id: newSessionID(), trigger: report.TriggerManual}, time.Now(), s.cfg.service, "", 0), window)
}

// Handler returns the web interface. It is closed until an authorizer is configured: with neither WithAuthorizer nor WithInsecureNoAuth,
// every request gets 403 (ADR-0011), so no endpoint is open by default. The routes it serves are RFC-0009 §4.2.
func (s *Scope) Handler() http.Handler {
	return s.api
}

// HandlerAt returns the web interface mounted at basePath, for example "/debug/gopherscope" (RFC-0009 §5 R3). The requests carry the
// mount in their path, which the handler strips before it routes. The links and the Location headers carry the public prefix: the mount,
// unless WithTrustProxy is set and the proxy sends X-Forwarded-Prefix, which then names the public path. The store and the limits are
// the Scope's, so every mount shares one session at a time. It is closed like Handler. A basePath that is not a clean prefix panics, as
// a programming error.
func (s *Scope) HandlerAt(basePath string) http.Handler {
	return httpapi.Prefixed(s.api, basePath)
}

// denied is the OnDenied of the API: it publishes EventDenied for a request the API refused, with no session identifier (RFC-0014 §4.1).
func (s *Scope) denied(reason string, r *http.Request) {
	s.publish(r.Context(), Event{Kind: EventDenied, Time: time.Now(), Parent: r.Context(), Reason: reason})
}

// authorize is the Authorize of the API (RFC-0012 §5 R1). With WithInsecureNoAuth it allows the request with no actor. With an
// Authorizer it runs the authorizer on a request whose context has a slot for the actor, and returns the name that WithActor put there.
// With neither it refuses (ADR-0011).
func (s *Scope) authorize(r *http.Request) (string, error) {
	if s.cfg.insecure {
		return "", nil
	}
	if s.cfg.authorizer == nil {
		return "", errNoAuthorizer
	}
	slot := &actorSlot{}
	r = r.WithContext(context.WithValue(r.Context(), actorSlotKey{}, slot))
	if err := s.cfg.authorizer(r); err != nil {
		return "", err
	}
	return slot.name, nil
}

// scopeService is the httpapi.Service of a Scope. It runs a session as Run does, under the id and the actor of the request, and returns
// the raw profiles with the report (RFC-0009 §10.1).
type scopeService struct {
	s *Scope
}

// Session implements httpapi.Service. The report carries the id and the actor that the HTTP layer gave the session.
func (ss scopeService) Session(ctx context.Context, rc collector.Recipe, meta httpapi.Meta) httpapi.Result {
	rep, raws, err := ss.s.session(ctx, rc, sessionMeta{id: meta.ID, actor: meta.Actor, trigger: report.Trigger(meta.Trigger), parent: meta.Parent, limited: true})
	return httpapi.Result{Report: rep, Raw: raws, Err: err}
}

// analyze runs the stages after the collection: the normalization, the detectors, the fusion, and the localized text. A panic in any of
// them becomes its error (RFC-0012 §5 R7).
func (s *Scope) analyze(ctx context.Context, in []analysis.Input, sess report.Session, window time.Duration) (rep *report.Report, err error) {
	defer recoverPanic(&err)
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
		MainModule:      analysis.MainModuleFromBuildInfo(),
		MainPackage:     analysis.MainPackageFromBuildInfo(),
		UserPackages:    s.cfg.userPackages,
		Exclude:         analysis.SelfMatcher(selfModule, analysis.SelfExempt(selfModule)...),
		MaskedKeys:      s.cfg.maskedKeys,
		MaxProfileBytes: s.cfg.maxProfileBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("gopherscope: analyze: %w", err)
	}
	found, notEval, err := detector.Run(ctx, s.cfg.detectors, b, s.cfg.thresholds)
	if err != nil {
		return nil, fmt.Errorf("gopherscope: detect: %w", err)
	}
	found, dropped := keepComplete(found)
	fs, suppressed := detector.ApplySuppressions(fuse(detector.Merge(found)), s.cfg.suppressions)
	warnings := b.Warnings()
	if dropped > 0 {
		if msg, err := report.Message(s.cfg.lang, "custom_finding_discarded"); err == nil {
			warnings = append(warnings, msg)
		}
	}
	if s.attachExemplars(b.View, fs) {
		if msg, err := report.Message(s.cfg.lang, "exemplars_unavailable"); err == nil {
			warnings = append(warnings, msg)
		}
	}
	if v, ok := b.View(report.KindGoroutineLeak); ok && len(v.Match(func(analysis.StackSample) bool { return true })) == 0 {
		if msg, err := report.Message(s.cfg.lang, "goroutineleak_empty"); err == nil {
			warnings = append(warnings, msg)
		}
	}
	r := &report.Report{
		SchemaVersion: report.SchemaVersion,
		Session:       sess,
		Findings:      fs,
		Suppressed:    suppressed,
		NotEvaluated:  notEval,
		Warnings:      warnings,
		Thresholds:    s.cfg.thresholds.Values(),
		Summary:       summarize(fs),
		Profiles:      profileSummaries(b),
	}
	r.Localize(s.cfg.lang)
	return r, nil
}

// keepComplete drops the findings of a detector of the user that lack a title, a location or evidence (PRJ-04 §6, BE-F4-002), and
// returns the ones kept with how many it dropped. A finding of a code of the catalog is kept: its texts come from the catalog later.
func keepComplete(fs []report.Finding) (kept []report.Finding, dropped int) {
	catalog := map[string]bool{}
	for _, code := range report.Codes() {
		catalog[code] = true
	}
	for _, f := range fs {
		if catalog[f.Code] || (f.Title != "" && f.Location.Function != "" && len(f.Evidence) > 0) {
			kept = append(kept, f)
			continue
		}
		dropped++
	}
	return kept, dropped
}

// attachExemplars fills Finding.Exemplars for each finding, after the fusion, so the list is the one of the report (RFC-0014 §5 R10, R11).
// A finding of a profile that carries no labels gets no exemplars, and the result is true: the report then says once that the correlation
// with a trace does not exist for those profiles. The view lookup is the Bundle's View; a profile without a view gets nothing.
func (s *Scope) attachExemplars(view func(report.Kind) (*analysis.ProfileView, bool), fs []report.Finding) (noCorrelation bool) {
	limit := int(s.cfg.thresholds.Get("analysis.max_exemplars"))
	minShare := s.cfg.thresholds.Get("analysis.min_exemplar_share")
	for i := range fs {
		k := report.Kind(fs[i].Profile)
		if !analysis.CarriesLabels(k) {
			noCorrelation = true
			continue
		}
		if v, ok := view(k); ok {
			fs[i].Exemplars = analysis.Exemplars(v, fs[i].Location, s.cfg.exemplarKeys, limit, minShare)
		}
	}
	return noCorrelation
}

// recoverPanic turns a panic of the function that defers it into an error in *err, so a failure in the analysis or in the report never
// ends the process (RFC-0012 §5 R7). It must be deferred directly, because recover only works in the deferred call itself.
func recoverPanic(err *error) {
	if v := recover(); v != nil {
		*err = fmt.Errorf("gopherscope: panic: %v", v)
	}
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

// newSessionID returns a session identifier: 128 random bits in hexadecimal, as DER-01 §1 item 6 requires.
func newSessionID() string {
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return hex.EncodeToString(id)
}

// stepsOf returns one Step per profile of the recipe (DER-02 §2): its kind, its duration and size, and the reason it was skipped.
func stepsOf(raws []collector.Raw) []report.Step {
	steps := make([]report.Step, 0, len(raws))
	for _, r := range raws {
		steps = append(steps, report.Step{Kind: r.Kind, DurationNS: int64(r.Duration), Bytes: int64(len(r.Data)), Skipped: r.Skipped})
	}
	return steps
}

// sessionOf describes a session: its identifier and actor, its service, its instants, its recipe and its trigger.
func sessionOf(m sessionMeta, started time.Time, service, recipe string, window time.Duration) report.Session {
	host, _ := os.Hostname()
	return report.Session{
		ID:         m.id,
		Actor:      m.actor,
		State:      report.StateDone,
		Service:    service,
		Recipe:     recipe,
		Trigger:    m.trigger,
		StartedAt:  started.UTC(),
		FinishedAt: time.Now().UTC(),
		Instance:   fmt.Sprintf("%s pid %d", host, os.Getpid()),
		GoVersion:  runtime.Version(),
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		NumCPU:     runtime.NumCPU(),
		UptimeNS:   int64(time.Since(startedAt)),
	}
}

// exporterSet returns the exporters of the API by format. The CSV and DOCX exporters are there by default (RFC-0011 §4.1), and a
// WithExporter of the same format replaces one; two WithExporter options of one format are an error (RFC-0011 §4.1, §10.1).
func exporterSet(opts []report.Exporter) (map[string]report.Exporter, error) {
	set := map[string]report.Exporter{"csv": csv.New(), "docx": docx.New()}
	seen := map[string]bool{}
	for _, e := range opts {
		f := e.Format()
		if seen[f] {
			return nil, fmt.Errorf("gopherscope: option WithExporter: two exporters with format %q", f)
		}
		seen[f] = true
		set[f] = e
	}
	return set, nil
}
