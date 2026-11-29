// File options.go holds the functional options of New and the checks that make New fail early (RFC-0001 §5 R1), and the security settings
// of the API: the authorizer, the insecure switch, the limits, the store, the masked labels and the size of a profile (RFC-0012 §3, §4.1,
// §5). An option that is invalid returns an error, and the error names the option.

package gopherscope

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"runtime/trace"
	"slices"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/httpapi"
	"github.com/fsvxavier/gopherscope/report"
)

// defaultMaxProfileBytes is the largest profile the analysis reads (RFC-0012 §5 R9, PRJ-09 §3).
const defaultMaxProfileBytes = 64 << 20

// errNoAuthorizer is the refusal of an API with neither an authorizer nor WithInsecureNoAuth: the API is closed by default (ADR-0011).
var errNoAuthorizer = errors.New("gopherscope: no authorizer configured; the API is closed (ADR-0011)")

// config is the configuration of a Scope, set by New from the defaults and the options.
type config struct {
	lang            string
	service         string
	userPackages    []string
	thresholds      detector.Thresholds
	detectors       []detector.Detector
	logger          *slog.Logger
	authorizer      Authorizer
	insecure        bool
	limits          Limits
	store           httpapi.Store
	maxProfileBytes int64
	maskedKeys      []string
	flight          *trace.FlightRecorderConfig // nil when WithFlightRecorder is not given (RFC-0008 §5 R6)
	exporters       []report.Exporter           // WithExporter, in order; New keeps one per format (RFC-0011 §4.1)
	trustProxy      bool                        // set by WithTrustProxy: the API reads X-Forwarded-Prefix (RFC-0009 §5 R3)
	observers       []func(Event)               // WithObserver, in order of registration (RFC-0014 §4.1)
	exemplarKeys    []string                    // WithExemplarLabels: the label keys that give the exemplars of a finding (RFC-0014 §5 R10)
	suppressions    []detector.Suppression      // WithSuppression, in order: the first rule that matches a problem silences it (FR-028)
	trigger         *Trigger                    // WithTrigger, with its defaults filled; nil without the option (RFC-0012 §5 R8)
}

// WithObserver registers fn to receive the events of every session and of every request the API refuses: the start and the end of each
// session, the end of each step, and EventDenied (RFC-0014 §4.1, §5 R1). It can be given more than once; the observers are called in the
// order they were registered, and a panic in one of them does not stop the others or the session. fn runs in the goroutine of the session
// (EventDenied: in the goroutine of the refused request, so several calls can run at once and fn must be safe for concurrent use), with
// the label gopherscope=1, so it must return quickly: nothing bounds how long it takes, a slow fn delays the session or the refusal, and
// it must not block on the session. A nil fn is an error.
func WithObserver(fn func(Event)) Option {
	return func(c *config) error {
		if fn == nil {
			return errors.New("gopherscope: option WithObserver: nil function")
		}
		c.observers = append(c.observers, fn)
		return nil
	}
}

// WithExemplarLabels sets the pprof label keys that give the exemplars of a finding: for each finding of a profile that carries labels
// (cpu, goroutine, goroutineleak), the samples at its location are grouped by the value of the first key present (RFC-0014 §5 R10). The
// default is "trace_id" and "span_id". Without keys, or with an empty key, it is an error.
func WithExemplarLabels(keys ...string) Option {
	return func(c *config) error {
		if len(keys) == 0 {
			return errors.New("gopherscope: option WithExemplarLabels: no key given")
		}
		for _, k := range keys {
			if k == "" {
				return errors.New("gopherscope: option WithExemplarLabels: empty key")
			}
		}
		c.exemplarKeys = slices.Clone(keys)
		return nil
	}
}

// WithTrustProxy lets the API read the X-Forwarded-Prefix header that a proxy in front of it sends, so that the links of its responses
// carry the public prefix (RFC-0009 §5 R3). Use it only behind a proxy that sets the header itself: without one, any client can send it.
func WithTrustProxy() Option {
	return func(c *config) error {
		c.trustProxy = true
		return nil
	}
}

// Option configures a Scope. It returns an error when the value it was given is not valid, and New returns that error.
type Option func(*config) error

// WithLang sets the language of the humanized text: "pt-BR" (the default), "en-US" or "es-ES" (RFC-0015 §4.1, ADR-0025).
// The languages are those of report.Langs.
func WithLang(lang string) Option {
	return func(c *config) error {
		if !slices.Contains(report.Langs(), lang) {
			return fmt.Errorf("gopherscope: option WithLang: unknown language %q", lang)
		}
		c.lang = lang
		return nil
	}
}

// WithService sets the name of the service that the report shows (DER-02 §2). It has no default and no check.
func WithService(name string) Option {
	return func(c *config) error {
		c.service = name
		return nil
	}
}

// WithUserPackages adds import path prefixes whose frames count as user code, besides the main module (RFC-0003 §5 R2). An empty
// prefix is an error.
func WithUserPackages(prefixes ...string) Option {
	return func(c *config) error {
		for _, p := range prefixes {
			if p == "" {
				return fmt.Errorf("gopherscope: option WithUserPackages: empty prefix")
			}
		}
		c.userPackages = append(c.userPackages, prefixes...)
		return nil
	}
}

// WithThresholds sets the thresholds in use; a name that the map does not set keeps its default (ADR-0013). A value that fails
// detector.Thresholds.Validate is an error.
func WithThresholds(t detector.Thresholds) Option {
	return func(c *config) error {
		if err := t.Validate(); err != nil {
			return fmt.Errorf("gopherscope: option WithThresholds: %w", err)
		}
		c.thresholds = t
		return nil
	}
}

// WithDetectors replaces the detectors of the default catalog by ds (RFC-0003 §4.1), so the list is the whole set that runs. To add a
// rule of the user to the native ones, give both: WithDetectors(append(detector.Default(), mine)...); detector.Run sorts them together
// by code (RFC-0003 §5 R10). The native detectors of detector.Default are accepted. A detector of the user must declare a code that is
// not in the catalog, because the report has no text or guide for a code of the catalog other than the native one; a code repeated in
// the list is an error too. A panic in Detect does not end the session: its rule is listed as not evaluated (RFC-0012 §5 R7). A finding
// without title, location or evidence is discarded with a warning (PRJ-04 §6).
func WithDetectors(ds ...detector.Detector) Option {
	return func(c *config) error {
		catalog := map[string]bool{}
		for _, code := range report.Codes() {
			catalog[code] = true
		}
		native := map[string]reflect.Type{}
		for _, n := range detector.Default() {
			native[n.Code()] = reflect.TypeOf(n)
		}
		seen := map[string]bool{}
		for _, d := range ds {
			if d == nil {
				return fmt.Errorf("gopherscope: option WithDetectors: nil detector")
			}
			code := d.Code()
			if seen[code] {
				return fmt.Errorf("gopherscope: option WithDetectors: code %q is repeated", code)
			}
			seen[code] = true
			if t, ok := native[code]; ok && reflect.TypeOf(d) == t {
				continue
			}
			if catalog[code] {
				return fmt.Errorf("gopherscope: option WithDetectors: code %q is already in the catalog", code)
			}
		}
		c.detectors = ds
		return nil
	}
}

// WithSuppression silences the problems with code in the functions whose full name starts with functionPrefix; an empty prefix silences
// every function of the code (RFC-0003 §5 R9, PRJ-03 FR-028). reason is the justification the report keeps, and it cannot be empty. The
// code cannot be empty either: a rule with no code would silence the whole report, and New refuses it. New also refuses a code that is
// neither in the catalog nor in WithDetectors. The first rule that matches a problem silences it. The silenced problems go to
// Report.Suppressed with their reason and rule, out of the main list. It can be given more than once.
func WithSuppression(code, functionPrefix, reason string) Option {
	return func(c *config) error {
		switch {
		case code == "":
			return fmt.Errorf("gopherscope: option WithSuppression: empty code, the rule would silence the whole report")
		case strings.TrimSpace(reason) == "":
			return fmt.Errorf("gopherscope: option WithSuppression: the justification of %s is required", code)
		}
		c.suppressions = append(c.suppressions, detector.Suppression{Code: code, FunctionPrefix: functionPrefix, Reason: reason})
		return nil
	}
}

// WithLogger sets the logger of the library (RFC-0001 §5 R5). A nil logger is an error; the default discards every record, so the
// library never writes to the standard output.
func WithLogger(l *slog.Logger) Option {
	return func(c *config) error {
		if l == nil {
			return fmt.Errorf("gopherscope: option WithLogger: nil logger")
		}
		c.logger = l
		return nil
	}
}

// Authorizer decides whether a request may use the API (RFC-0012 §4.1, ADR-0011). It returns nil to allow the request and an error to
// refuse it; the error goes to the log and never to the response. To name the actor of the audit log, it calls WithActor on the context
// of the request it receives: the name is kept whatever the authorizer does with the returned context.
type Authorizer func(r *http.Request) error

// WithAuthorizer sets the authorizer of the API. Without it, and without WithInsecureNoAuth, every request is refused (ADR-0011). A nil
// authorizer is an error.
func WithAuthorizer(a Authorizer) Option {
	return func(c *config) error {
		if a == nil {
			return fmt.Errorf("gopherscope: option WithAuthorizer: nil authorizer")
		}
		c.authorizer = a
		return nil
	}
}

// WithInsecureNoAuth lets every request through the API, with no actor. It is for local runs and tests only: New logs a Warn record
// gopherscope.insecure, and it cannot be combined with WithAuthorizer.
func WithInsecureNoAuth() Option {
	return func(c *config) error {
		c.insecure = true
		return nil
	}
}

// actorSlotKey is the context key of the slot in which WithActor names the actor of a request.
type actorSlotKey struct{}

// actorSlot is the place where a name given to WithActor waits for the API to read it.
type actorSlot struct{ name string }

// WithActor names the actor of the request for the audit log (RFC-0012 §8). Inside an Authorizer, the name goes into the slot that the
// adapter put in the context, so it reaches the API even when the authorizer drops the returned context. Elsewhere, the name is kept in
// the returned context for ActorFrom.
func WithActor(ctx context.Context, name string) context.Context {
	if slot, ok := ctx.Value(actorSlotKey{}).(*actorSlot); ok {
		slot.name = name
		return ctx
	}
	return context.WithValue(ctx, actorSlotKey{}, &actorSlot{name: name})
}

// ActorFrom returns the name given to WithActor for ctx, or "" when none was given.
func ActorFrom(ctx context.Context) string {
	slot, ok := ctx.Value(actorSlotKey{}).(*actorSlot)
	if !ok {
		return ""
	}
	return slot.name
}

// Limits are the limits of the API (RFC-0012 §3, PRJ-09 §3). Each one is applied where its name says; WithLimits fills the zero ones.
type Limits struct {
	MinInterval    time.Duration // between the end of a session and the start of the next one (RFC-0012 §5 R2)
	MaxCPUWindow   time.Duration // the largest window of a recipe (R3)
	MaxTraceWindow time.Duration // the largest window of a recipe with the execution trace (R3)
	MaxSessions    int           // the sessions kept in memory (R6)
	MaxStoreBytes  int64         // the bytes the kept sessions hold (R6)
}

// DefaultLimits returns the limits of PRJ-09 §3: one minute between sessions, a CPU window of at most two minutes, a trace window of at
// most thirty seconds, five sessions kept and 64 MiB of them.
func DefaultLimits() Limits {
	return Limits{MinInterval: 60 * time.Second, MaxCPUWindow: 120 * time.Second, MaxTraceWindow: 30 * time.Second,
		MaxSessions: 5, MaxStoreBytes: 64 << 20}
}

// WithLimits sets the limits of the API. A zero field keeps the default of that field, so WithLimits(Limits{}) is DefaultLimits. A
// negative field is an error.
func WithLimits(l Limits) Option {
	return func(c *config) error {
		if l.MinInterval < 0 || l.MaxCPUWindow < 0 || l.MaxTraceWindow < 0 || l.MaxSessions < 0 || l.MaxStoreBytes < 0 {
			return fmt.Errorf("gopherscope: option WithLimits: negative limit")
		}
		d := DefaultLimits()
		if l.MinInterval == 0 {
			l.MinInterval = d.MinInterval
		}
		if l.MaxCPUWindow == 0 {
			l.MaxCPUWindow = d.MaxCPUWindow
		}
		if l.MaxTraceWindow == 0 {
			l.MaxTraceWindow = d.MaxTraceWindow
		}
		if l.MaxSessions == 0 {
			l.MaxSessions = d.MaxSessions
		}
		if l.MaxStoreBytes == 0 {
			l.MaxStoreBytes = d.MaxStoreBytes
		}
		c.limits = l
		return nil
	}
}

// WithTrigger runs a recipe by itself when the Condition of t fires, and keeps its report in the store (RFC-0012 §5 R8). It is the only
// option that makes New start a goroutine: one, which reads the metrics every Every and ends with Close. Every is 30 s when zero, and at
// least 5 s otherwise. Cooldown is the time after a session starts in which the trigger does not fire again: zero means Every, and a
// Cooldown shorter than Every is an error. A nil Condition is an error. A fire that finds another session running, or the MinInterval not
// passed, is logged and skipped, with no queue. MinInterval counts from the end of the last session of the trigger or of the HTTP API, and the
// HTTP API counts the sessions of the trigger the same way; a direct Run is not counted.
func WithTrigger(t Trigger) Option {
	return func(c *config) error {
		if t.Condition == nil {
			return errors.New("gopherscope: option WithTrigger: nil Condition")
		}
		if t.Every == 0 {
			t.Every = defaultEvery
		}
		if t.Every < minEvery {
			return fmt.Errorf("gopherscope: option WithTrigger: Every %v is below %v", t.Every, minEvery)
		}
		if t.Cooldown == 0 {
			t.Cooldown = t.Every
		}
		if t.Cooldown < t.Every {
			return fmt.Errorf("gopherscope: option WithTrigger: Cooldown %v is shorter than Every %v", t.Cooldown, t.Every)
		}
		c.trigger = &t
		return nil
	}
}

// WithStore sets the store of the sessions. It replaces the in-memory store that WithLimits sizes, so a service can keep sessions
// elsewhere (RFC-0012 §5 R6). A nil store is an error.
func WithStore(st httpapi.Store) Option {
	return func(c *config) error {
		if st == nil {
			return fmt.Errorf("gopherscope: option WithStore: nil store")
		}
		c.store = st
		return nil
	}
}

// WithMaxProfileBytes sets the largest profile the analysis reads (RFC-0012 §5 R9). A larger profile is skipped with a warning, and the
// other profiles are analysed. A value that is not positive is an error.
func WithMaxProfileBytes(n int64) Option {
	return func(c *config) error {
		if n <= 0 {
			return fmt.Errorf("gopherscope: option WithMaxProfileBytes: %d is not positive", n)
		}
		c.maxProfileBytes = n
		return nil
	}
}

// WithMaskedLabels sets the label keys whose values are masked with *** (RFC-0012 §5 R5), in place of analysis.DefaultMaskedKeys. A key
// is sensitive when it contains one of these words, compared without case. An empty word is an error.
func WithMaskedLabels(keys ...string) Option {
	return func(c *config) error {
		for _, k := range keys {
			if k == "" {
				return fmt.Errorf("gopherscope: option WithMaskedLabels: empty key")
			}
		}
		c.maskedKeys = slices.Clone(keys)
		return nil
	}
}

// WithFlightRecorder keeps a flight recorder for the Scope, from New until Close, so a session can take the recent trace of the process
// without opening a window (RFC-0008 §5 R6). Only one recorder may exist in the process: New fails with an error that wraps
// collector.ErrFlightActive when the application or another Scope already has one. A negative MinAge is an error.
func WithFlightRecorder(cfg trace.FlightRecorderConfig) Option {
	return func(c *config) error {
		if cfg.MinAge < 0 {
			return fmt.Errorf("gopherscope: option WithFlightRecorder: negative MinAge %v", cfg.MinAge)
		}
		c.flight = &cfg
		return nil
	}
}

// WithExporter adds a report format to the API, beyond the JSON that is always served (RFC-0011 §4.1, ADR-0010). Its Format is the
// extension of the route: "csv", "docx" or "pdf". The CSV exporter is registered by default; a WithExporter of the same format replaces
// it (RFC-0011 §10.1). Two WithExporter options of the same format make New fail. A nil exporter, a format that is not one of the three,
// and json are errors: json is served by the library and cannot be replaced.
func WithExporter(e report.Exporter) Option {
	return func(c *config) error {
		if e == nil {
			return fmt.Errorf("gopherscope: option WithExporter: nil exporter")
		}
		switch f := e.Format(); f {
		case "csv", "docx", "pdf":
			c.exporters = append(c.exporters, e)
		default:
			return fmt.Errorf("gopherscope: option WithExporter: format %q is not served; the formats are csv, docx and pdf (json is always served)", f)
		}
		return nil
	}
}
