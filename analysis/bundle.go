// File bundle.go holds Meta, Load and Bundle: the profiles of one session read once, the newest portrait and the delta of each kind, the skipped profiles and the warm-up mark (RFC-0003 §3, §5 R1, R8, R11).

package analysis

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
	"github.com/google/pprof/profile"
)

// defaultWarmup is the warm-up time used when Options.Warmup is zero. It is the threshold analysis.warmup (RFC-0003 §10.1, R11).
const defaultWarmup = 60 * time.Second

// kindOrder is the fixed order in which Kinds lists the kinds (RFC-0003 §5 R10).
var kindOrder = []report.Kind{
	report.KindCPU, report.KindHeap, report.KindAllocs, report.KindGoroutine, report.KindGoroutineLeak,
	report.KindBlock, report.KindMutex, report.KindThreadCreate, report.KindTrace,
}

// Meta holds the facts about the process that produced the profiles: its Go version, main module, service and instance names,
// GOMAXPROCS, the number of CPUs, the uptime at the capture and the window of the capture (DER-02 §2).
// An Uptime of zero means the uptime is unknown, and it counts as warm-up: Load sets the warm-up mark for it (RFC-0003 §10.1,
// 2026-11-26). This lowers the confidence of the regime detectors, which is the safe side (PRJ-04 §6 rule 4).
type Meta struct {
	GoVersion  string
	MainModule string
	Service    string
	Instance   string
	GOMAXPROCS int
	NumCPU     int
	Uptime     time.Duration
	Window     time.Duration
}

// portrait is one profile of a kind kept for the delta: its view, its bytes (parsed again only for the delta) and its TakenAt.
type portrait struct {
	view    *ProfileView
	data    []byte
	takenAt time.Time
}

// Bundle holds the profiles of one session by kind: the newest portrait of each kind (View), the delta of the two portraits
// of a kind (Delta), the goroutine dump (Dump), the kinds skipped at capture, and the warnings of the reading. It is built by Load
// and not changed afterwards.
type Bundle struct {
	meta     Meta
	warmup   bool
	views    map[report.Kind]*ProfileView
	deltas   map[report.Kind]*ProfileView
	spans    map[report.Kind]time.Duration
	dump     *GoroutineDump
	dumpAt   time.Time
	skipped  map[report.Kind]string
	warnings []string
	// trace holds the bytes of the execution trace until Trace reads them once (RFC-0008 §4.1, §5 R5); see trace.go.
	trace     []byte
	opts      Options
	traceOnce sync.Once
	traceSum  *tracex.Summary
	traceErr  error
}

// Load reads the profiles of one session. Each Input is parsed and attributed (R1 to R3). An Input that fails is left out and
// is named in Warnings, so the valid ones are still read; Load returns an error only when no profile can be read, and the error
// then satisfies errors.Is(err, ErrInvalidProfile) for an invalid profile. An Input with Skipped set is listed by Skipped and is not
// an error. For each kind the two portraits with the oldest and the newest TakenAt are kept, and their delta is computed (R8).
// The warm-up mark is set when meta.Uptime is below opts.Warmup, or below 60 s when opts.Warmup is zero (R11).
func Load(in []Input, meta Meta, opts Options) (*Bundle, error) {
	if opts.Warmup == 0 {
		opts.Warmup = defaultWarmup
	}
	b := &Bundle{
		meta:    meta,
		warmup:  meta.Uptime < opts.Warmup,
		views:   make(map[report.Kind]*ProfileView),
		deltas:  make(map[report.Kind]*ProfileView),
		spans:   make(map[report.Kind]time.Duration),
		skipped: make(map[report.Kind]string),
		opts:    opts,
	}
	portraits := make(map[report.Kind][]portrait)
	var errs []error
	for _, x := range in {
		// The size and the mask are applied here, before parse and before the portrait keeps the bytes, so the view and the delta read the
		// same masked profile (RFC-0012 §5 R5, R9). A failed mask keeps the bytes: parse then refuses them, and no label reaches the report.
		if opts.MaxProfileBytes > 0 && int64(len(x.Data)) > opts.MaxProfileBytes {
			x.Skipped = "profile larger than max_profile_bytes"
			b.warnings = append(b.warnings, fmt.Sprintf("perfil %s ignorado: %s", strings.TrimSpace(string(x.Kind)+" "+x.Name), x.Skipped))
		}
		if x.Skipped != "" {
			b.skipped[x.Kind] = x.Skipped
			continue
		}
		// The trace is not a pprof profile: its bytes are kept for tracex and never parsed here (RFC-0008 §10.1, 2026-11-27).
		if x.Kind == report.KindTrace {
			b.trace = x.Data
			continue
		}
		if x.Kind != report.KindTrace && len(opts.MaskedKeys) > 0 && len(x.Data) > 0 {
			if masked, err := MaskProfileBytes(x.Data, opts.MaskedKeys); err == nil {
				x.Data = masked
			}
		}
		// The newest dump wins; with equal TakenAt (the CLI gives none) the later input wins, which is the later portrait.
		if x.Kind == report.KindGoroutine && len(x.Text) > 0 && (b.dump == nil || !x.TakenAt.Before(b.dumpAt)) {
			d := parseGoroutineDump(x.Text)
			d.attribute(opts)
			d.exclude(opts.Exclude)
			b.dump, b.dumpAt = d, x.TakenAt
		}
		// A dump without profile bytes is not a profile to parse: no warning, but it alone still yields no portrait.
		if x.Kind == report.KindGoroutine && len(x.Text) > 0 && len(x.Data) == 0 {
			errs = append(errs, fmt.Errorf("goroutine dump %s carries no profile", x.Name))
			continue
		}
		v, err := parse(x)
		if err != nil {
			errs = append(errs, err)
			b.warnings = append(b.warnings, fmt.Sprintf("perfil %s ignorado: %v", strings.TrimSpace(string(x.Kind)+" "+x.Name), err))
			continue
		}
		v.attribute(opts)
		v.exclude(opts.Exclude)
		// An explicit TakenAt prevails; without one, the TimeNanos of the profile orders the portraits (the CLI gives no TakenAt).
		takenAt := x.TakenAt
		if takenAt.IsZero() {
			takenAt = v.takenAt
		}
		portraits[v.Kind()] = append(portraits[v.Kind()], portrait{view: v, data: x.Data, takenAt: takenAt})
	}
	if len(portraits) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	for _, k := range slices.Sorted(maps.Keys(portraits)) {
		ps := portraits[k]
		slices.SortStableFunc(ps, func(x, y portrait) int { return x.takenAt.Compare(y.takenAt) })
		if len(ps) > 2 {
			ps = []portrait{ps[0], ps[len(ps)-1]}
		}
		b.views[k] = ps[len(ps)-1].view
		if len(ps) == 2 {
			dv, err := deltaView(k, ps[0], ps[1], opts)
			if err != nil {
				b.warnings = append(b.warnings, fmt.Sprintf("diferença de %s não calculada: %v", k, err))
				continue
			}
			b.deltas[k] = dv
			b.spans[k] = ps[1].takenAt.Sub(ps[0].takenAt)
		}
	}
	return b, nil
}

// deltaView returns the view of the delta of the portraits a (older) and c (newer) of kind k, attributed with opts (R8).
// shortcut: each profile is parsed a second time here, because parse returns only the view; upgrade if the parse of a session shows up in a profile.
func deltaView(k report.Kind, a, c portrait, opts Options) (*ProfileView, error) {
	pa, err := profile.ParseData(a.data)
	if err != nil {
		return nil, err
	}
	pc, err := profile.ParseData(c.data)
	if err != nil {
		return nil, err
	}
	d, err := delta(pa, pc)
	if err != nil {
		return nil, err
	}
	v := newView(k, d)
	v.delta = true
	v.attribute(opts)
	v.exclude(opts.Exclude)
	return v, nil
}

// View returns the newest portrait of kind, and false when the session has no profile of that kind.
func (b *Bundle) View(kind report.Kind) (*ProfileView, bool) {
	v, ok := b.views[kind]
	return v, ok
}

// Delta returns the difference between the newest and the oldest portrait of kind, b − a by stack (R8). It returns false when the
// session has fewer than two portraits of that kind, or when they could not be subtracted (see Warnings).
func (b *Bundle) Delta(kind report.Kind) (*ProfileView, bool) {
	v, ok := b.deltas[kind]
	return v, ok
}

// DeltaSpan returns the time between the two portraits that Delta subtracts for kind (the difference of their TakenAt), and
// false when Delta returns false for kind. The rate of a delta is its value over this span, not over the window of a CPU profile
// (RFC-0005 §5 R1; RFC-0003 §10.1, 2026-11-26).
func (b *Bundle) DeltaSpan(kind report.Kind) (time.Duration, bool) {
	d, ok := b.spans[kind]
	return d, ok
}

// Meta returns the facts about the process that were given to Load.
func (b *Bundle) Meta() Meta { return b.meta }

// Dump returns the goroutine dump that Load read from the newest goroutine Input with Text, attributed with the session Options, and
// false when no such Input was given. The dump is not changed by the caller.
func (b *Bundle) Dump() (*GoroutineDump, bool) { return b.dump, b.dump != nil }

// Warmup reports whether the process was in warm-up at the capture (R11). The detectors of a regime read it and lower their confidence.
func (b *Bundle) Warmup() bool { return b.warmup }

// Kinds returns the kinds that have a View, in the order of kindOrder, and then the other kinds sorted by name.
func (b *Bundle) Kinds() []report.Kind {
	ks := make([]report.Kind, 0, len(b.views))
	for k := range b.views {
		ks = append(ks, k)
	}
	slices.SortFunc(ks, func(x, y report.Kind) int {
		return cmp.Or(cmp.Compare(rank(x), rank(y)), cmp.Compare(x, y))
	})
	return ks
}

// rank returns the position of k in kindOrder, or len(kindOrder) for a kind that is not in it.
func rank(k report.Kind) int {
	if i := slices.Index(kindOrder, k); i >= 0 {
		return i
	}
	return len(kindOrder)
}

// Skipped returns the reason of each kind that was skipped at capture, as given in Input.Skipped. The result is a copy.
func (b *Bundle) Skipped() map[report.Kind]string { return maps.Clone(b.skipped) }

// Warnings returns the messages about the profiles that were left out or whose delta could not be computed. The slice must not be modified.
func (b *Bundle) Warnings() []string { return b.warnings }
