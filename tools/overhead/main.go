// File main.go holds the measurement: the reference service and its load, the phases, the merge of the runs and the Markdown table.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// sessionWindow is the window of a session during the measurement. A session longer than the phase would end it, so the window is capped
// at the phase duration (see measure).
const sessionWindow = 5 * time.Second

// Windows of the real-use phases: the default of each recipe, not the measurement window above. The CPU default is the recipe window of
// collector/recipe.go (30 s); the trace default is the one of PRJ-09 §2 (5 s).
const (
	usoCPUWindow   = 30 * time.Second
	usoTraceWindow = 5 * time.Second
)

// usoRecipe returns the recipe of a real-use phase, "uso-cpu" or "uso-trace": one profile with its default window, started once per
// MinInterval (see pacedLoop). It is the duty cycle of a service that collects on a schedule, not the worst case of sessionLoop.
func usoRecipe(name string, d time.Duration) (collector.Recipe, bool) {
	switch name {
	case "uso-cpu":
		return collector.Recipe{Name: name, Window: min(usoCPUWindow, d), Kinds: []report.Kind{report.KindCPU}}, true
	case "uso-trace":
		w := min(usoTraceWindow, d)
		return collector.Recipe{Name: name, Window: w, TraceWindow: w, Kinds: []report.Kind{report.KindTrace}}, true
	}
	return collector.Recipe{}, false
}

// pacedLoop runs rc in sessions that start every interval, which is the MinInterval of PRJ-09 §3, and counts them until the phase ends.
// A session that outlasts its slot delays the next one; a session is never started after until.
func pacedLoop(sc *gopherscope.Scope, rc collector.Recipe, interval time.Duration) func(until time.Time) (int, error) {
	return func(until time.Time) (int, error) {
		n := 0
		for start := time.Now(); start.Before(until); start = start.Add(interval) {
			if wait := time.Until(start); wait > 0 {
				time.Sleep(wait)
			}
			t0 := time.Now()
			if _, err := sc.Run(context.Background(), rc); err != nil {
				return n, err
			}
			// The wall time of each session is logged: it is how an outlier of the per-session CPU is traced to one session (BE-F5-010).
			log.Printf("sessão %s: %.1f ms", rc.Name, float64(time.Since(t0))/float64(time.Millisecond))
			n++
		}
		return n, nil
	}
}

// warmup is the load run before the first baseline, which is not measured: the first requests open the connections and fill the caches,
// and a baseline taken on them is higher than the phases that follow.
const warmup = 5 * time.Second

// config is one batch of phases: how long each phase lasts, the request rate of the reference load, and the phases to run.
type config struct {
	duration time.Duration
	rate     int
	workers  int
	run      string
	phases   []string
	// interleave runs a baseline before each phase instead of one for the batch (segmentOrder).
	interleave bool
	// profile is the prefix of the CPU and block profiles of each segment; empty records none (a diagnostic run, not a measured round).
	profile string
}

// measurement is what one phase observed: the process CPU in percent of one core, the latency of the requests in milliseconds, the heap
// in use at the end and its highest sample, and the sessions that ran during the phase.
type measurement struct {
	CPUPercent float64 `json:"cpu_percent"`
	CPUSec     float64 `json:"cpu_seconds"`
	P50ms      float64 `json:"p50_ms"`
	P99ms      float64 `json:"p99_ms"`
	Requests   int     `json:"requests"`
	Errors     int     `json:"errors"`
	HeapMB     float64 `json:"heap_inuse_mb"`
	HeapPeakMB float64 `json:"heap_inuse_peak_mb"`
	Sessions   int     `json:"sessions"`
	WallS      float64 `json:"wall_s"`
}

// row is one phase of the measurement: the baseline of its batch and the session of the phase.
type row struct {
	Phase       string      `json:"phase"`
	Kind        string      `json:"kind"`
	Baseline    measurement `json:"baseline"`
	WithSession measurement `json:"with_session"`
	// Ranges is set only by merge: the lowest and highest value over the runs of the CPU and the p99 with the session, and of the CPU
	// without it, so the variation goes with the median.
	Ranges *ranges `json:"ranges,omitempty"`
	// CPUPerSessionMS is the CPU of one session in milliseconds, against the baseline of the row (cpuPerSessionMS); merge takes the median.
	CPUPerSessionMS float64 `json:"cpu_per_session_ms"`
}

// ranges holds the lowest and highest values over the runs of one phase.
type ranges struct {
	CPUWithMin float64 `json:"cpu_with_min"`
	CPUWithMax float64 `json:"cpu_with_max"`
	P99WithMin float64 `json:"p99_with_min"`
	P99WithMax float64 `json:"p99_with_max"`
	CPUBaseMin float64 `json:"cpu_base_min"`
	CPUBaseMax float64 `json:"cpu_base_max"`
	SessMinMS  float64 `json:"cpu_per_session_min_ms"`
	SessMaxMS  float64 `json:"cpu_per_session_max_ms"`
}

// result is the JSON the tool writes: the machine, the parameters, and one row per phase.
type result struct {
	Run         string      `json:"run"`
	Date        string      `json:"date"`
	GoVersion   string      `json:"go_version"`
	Machine     machine     `json:"machine"`
	DurationS   float64     `json:"duration_s"`
	RateRPS     int         `json:"rate_rps"`
	Workers     int         `json:"workers"`
	Runs        []string    `json:"runs,omitempty"`
	BaselineEnd measurement `json:"baseline_end"`
	Rows        []row       `json:"rows"`
	// Interleave, BaselineStart, DriftP99Pct and Discarded: the order of the segments, the first baseline, the change of its p99 up to the
	// last one (percent), and whether the round is over driftLimit and so is not counted by merge.
	Interleave    bool        `json:"interleave"`
	BaselineStart measurement `json:"baseline_start"`
	DriftP99Pct   float64     `json:"drift_p99_pct"`
	Discarded     bool        `json:"discarded"`
}

// machine describes where the numbers were taken, without host or user names.
type machine struct {
	OS         string  `json:"os"`
	Arch       string  `json:"arch"`
	CPUModel   string  `json:"cpu_model"`
	NumCPU     int     `json:"num_cpu"`
	GOMAXPROCS int     `json:"gomaxprocs"`
	MemTotalMB float64 `json:"mem_total_mb"`
}

// profileKinds returns the nine profiles of PRJ-09 §2, each one measured on its own.
func profileKinds() []string {
	return []string{"cpu", "heap", "allocs", "block", "mutex", "goroutine", "goroutineleak", "threadcreate", "trace"}
}

// payload is the body of one reference request: a little JSON, a map to allocate and a list of tags.
type payload struct {
	ID    int            `json:"id"`
	Tags  []string       `json:"tags"`
	Items map[string]int `json:"items"`
}

// service is the reference service: it decodes a JSON body, allocates a response, and takes one shared lock three times per request, so
// the load has serialization, allocation and lock contention, as a real service does.
type service struct {
	mu     sync.Mutex
	counts map[string]int
}

// ServeHTTP answers one reference request with the decoded body, doubled and upper-cased.
func (s *service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in payload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out := payload{ID: in.ID, Tags: make([]string, 0, len(in.Tags)), Items: make(map[string]int, len(in.Items))}
	for k, v := range in.Items {
		out.Items[k] = v * 2
	}
	for _, t := range in.Tags {
		out.Tags = append(out.Tags, strings.ToUpper(t))
	}
	for _, k := range [...]string{"a", "b", "c"} {
		s.mu.Lock()
		s.counts[k]++
		s.mu.Unlock()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// loader sends the reference requests at a fixed rate. Each request is timed from its scheduled tick, so a slow service adds to the
// latency instead of lowering the rate (no coordinated omission).
type loader struct {
	url     string
	tr      *http.Transport
	body    []byte
	rate    int
	workers int
}

// newPayload returns the encoded body of one reference request.
func newPayload() []byte {
	p := payload{ID: 7, Tags: []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta"}, Items: map[string]int{}}
	for i := range 64 {
		p.Items[fmt.Sprintf("item-%02d", i)] = i
	}
	b, err := json.Marshal(p)
	if err != nil {
		panic(err) // the payload is a fixed value; it cannot fail to encode
	}
	return b
}

// do sends one request and reports whether it answered 200.
// The requests go through the transport, not an http.Client: the load is loopback to the server of this process, and the outbound-HTTP
// rule of archtest r6 names the client.
func (l *loader) do() bool {
	req, err := http.NewRequest(http.MethodPost, l.url, bytes.NewReader(l.body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := l.tr.RoundTrip(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// run sends the requests for d and returns the latencies in milliseconds and the number of failed requests.
func (l *loader) run(d time.Duration) (lats []float64, failed int) {
	ticks := make(chan time.Time, 1024)
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for range l.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for at := range ticks {
				ok := l.do()
				ms := float64(time.Since(at)) / float64(time.Millisecond)
				mu.Lock()
				lats = append(lats, ms)
				if !ok {
					failed++
				}
				mu.Unlock()
			}
		}()
	}
	tk := time.NewTicker(time.Second / time.Duration(l.rate))
	defer tk.Stop()
	end := time.Now().Add(d)
	for t := range tk.C {
		if t.After(end) {
			break
		}
		ticks <- t
	}
	close(ticks)
	wg.Wait()
	return lats, failed
}

// heapInuse returns the heap in use, in bytes. ReadMemStats stops the world, so the sampler reads it once a second.
func heapInuse() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapInuse
}

// percentile returns the p-th percentile of the sorted values, by the nearest rank.
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := max(int(math.Ceil(p*float64(len(sorted))))-1, 0)
	return sorted[i]
}

// measurePhase runs the load for d and, when session is not nil, the session loop next to it. It returns what the phase observed. The CPU
// is the process CPU over the wall time of the phase; the session loop may run past d when its last session is still going, and the wall
// time includes that.
func measurePhase(l *loader, d time.Duration, session func(until time.Time) (int, error)) (measurement, error) {
	var (
		peak    uint64
		stop    = make(chan struct{})
		sampler sync.WaitGroup
		sess    int
		sessErr error
		sessWG  sync.WaitGroup
	)
	sampler.Add(1)
	go func() {
		defer sampler.Done()
		tk := time.NewTicker(time.Second)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				peak = max(peak, heapInuse())
			}
		}
	}()
	cpu0, t0 := cpuTime(), time.Now()
	if session != nil {
		sessWG.Add(1)
		go func() {
			defer sessWG.Done()
			sess, sessErr = session(t0.Add(d))
		}()
	}
	lats, failed := l.run(d)
	sessWG.Wait()
	wall := time.Since(t0)
	cpu := cpuTime() - cpu0
	close(stop)
	sampler.Wait()
	if sessErr != nil {
		return measurement{}, fmt.Errorf("session: %w", sessErr)
	}
	slices.Sort(lats)
	m := measurement{
		CPUPercent: float64(cpu) / float64(wall) * 100,
		CPUSec:     cpu.Seconds(),
		P50ms:      percentile(lats, 0.50),
		P99ms:      percentile(lats, 0.99),
		Requests:   len(lats),
		Errors:     failed,
		HeapMB:     float64(heapInuse()) / (1 << 20),
		HeapPeakMB: float64(max(peak, heapInuse())) / (1 << 20),
		Sessions:   sess,
		WallS:      wall.Seconds(),
	}
	return m, nil
}

// sessionLoop returns a session function for measurePhase: it runs rc in sessions back to back until the phase ends, and counts them.
// It is the worst case of the duty cycle, a session active all the time, not the cost of one session.
func sessionLoop(sc *gopherscope.Scope, rc collector.Recipe) func(until time.Time) (int, error) {
	return func(until time.Time) (int, error) {
		n := 0
		for time.Now().Before(until) {
			if _, err := sc.Run(context.Background(), rc); err != nil {
				return n, err
			}
			n++
		}
		return n, nil
	}
}

// limitsFor lifts the limits of PRJ-09 §3 to the phase duration: a direct Run is not limited by MinInterval, but the windows are, and a
// phase longer than the default window would otherwise be refused.
func limitsFor(d time.Duration) gopherscope.Limits {
	l := gopherscope.DefaultLimits()
	l.MaxCPUWindow = max(l.MaxCPUWindow, d)
	l.MaxTraceWindow = max(l.MaxTraceWindow, d)
	return l
}

// phaseRecipe returns the recipe that a phase name stands for: one profile alone, or one of the named recipes of PRJ-04 §4. The window
// is capped at the phase duration; the pair gap of a recipe is capped at half its window, as the recipe needs it shorter than the window.
func phaseRecipe(name string, d time.Duration) (collector.Recipe, string, error) {
	if rc, ok := usoRecipe(name, d); ok {
		return rc, "uso", nil
	}
	window := min(sessionWindow, d)
	if slices.Contains(profileKinds(), name) {
		k := report.Kind(name)
		rc := collector.Recipe{Name: "solo-" + name, Window: window, Kinds: []report.Kind{k}}
		if k == report.KindTrace {
			rc.TraceWindow = window
		}
		return rc, "profile", nil
	}
	rc, ok := collector.Named(name)
	if !ok {
		return collector.Recipe{}, "", fmt.Errorf("fase desconhecida: %q", name)
	}
	rc.Window = window
	if len(rc.Pair) > 0 {
		rc.PairGap = min(rc.PairGap, window/2)
	}
	if rc.TraceWindow > window {
		rc.TraceWindow = window
	}
	return rc, "recipe", nil
}

// baseLabel names a baseline segment of a batch in segmentOrder.
const baseLabel = "base"

// driftLimit is the largest change of the baseline p99 between the start and the end of a round that is still accepted, in percent. A
// round above it is discarded and repeated (BE-F5-010).
const driftLimit = 5.0

// blockRate is the sampling rate of the block profile when -profile is set: one event per microsecond blocked.
const blockRate = 1000

// segmentOrder returns the segments of a batch in the order they run. Without interleave: one baseline, the phases, and a last baseline.
// With interleave: each phase is preceded by its own baseline (base, phase, base, phase, ..., base), so each phase is read against the load
// next to it. Both end with a baseline, the one the drift of the round is read against.
func segmentOrder(phases []string, interleave bool) []string {
	var order []string
	if !interleave {
		order = append(order, baseLabel)
	}
	for _, p := range phases {
		if interleave {
			order = append(order, baseLabel)
		}
		order = append(order, p)
	}
	return append(order, baseLabel)
}

// driftPct returns the change of the p99 from start to end, in percent of start. A start of 0 ms gives +Inf when the end is not 0,
// because the change is then not defined as a fraction.
func driftPct(start, end measurement) float64 {
	if start.P99ms == 0 {
		if end.P99ms == 0 {
			return 0
		}
		return math.Inf(1)
	}
	return math.Abs(end.P99ms/start.P99ms-1) * 100
}

// markDrift sets the drift of a round, from its first baseline to its last, and discards the round when the drift is above driftLimit.
func markDrift(res *result) {
	res.DriftP99Pct = driftPct(res.BaselineStart, res.BaselineEnd)
	res.Discarded = res.DriftP99Pct > driftLimit
}

// cpuPerSessionMS returns the CPU that the sessions cost, in milliseconds per session: the CPU above the baseline for the wall time of the
// phase, divided by the sessions (section 2.2 of docs/overhead.md). It is 0 when no session ran.
func cpuPerSessionMS(base, with measurement) float64 {
	if with.Sessions == 0 || base.WallS == 0 {
		return 0
	}
	extra := with.CPUSec - base.CPUSec*with.WallS/base.WallS
	return extra / float64(with.Sessions) * 1000
}

// profiled runs fn and, when cfg.profile is set, records the CPU profile of the segment and then a snapshot of the block profile, in
// <profile>-<name>.cpu.pprof and <profile>-<name>.block.pprof. The block profile is cumulative, so the snapshot of a segment with a session
// is compared with the one before it (pprof -diff_base).
func profiled(cfg config, name string, fn func() (measurement, error)) (measurement, error) {
	if cfg.profile == "" {
		return fn()
	}
	f, err := os.Create(cfg.profile + "-" + name + ".cpu.pprof")
	if err != nil {
		return measurement{}, err
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		_ = f.Close()
		return measurement{}, err
	}
	m, err := fn()
	pprof.StopCPUProfile()
	err = errors.Join(err, f.Close())
	bf, berr := os.Create(cfg.profile + "-" + name + ".block.pprof")
	if berr != nil {
		return m, errors.Join(err, berr)
	}
	werr := pprof.Lookup("block").WriteTo(bf, 0)
	return m, errors.Join(werr, bf.Close())
}

// medianFloat returns the median of vals, without changing their order; 0 for no values.
func medianFloat(vals []float64) float64 {
	v := slices.Clone(vals)
	slices.Sort(v)
	n := len(v)
	switch {
	case n == 0:
		return 0
	case n%2 == 1:
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// measure runs the phases of cfg against one baseline of the batch, and returns the result. It starts one reference server for the
// batch, and a new Scope for each phase with a session.
func measure(cfg config) (result, error) {
	if cfg.phases == nil {
		cfg.phases = append(profileKinds(), collector.Names()...)
	}
	svc := &service{counts: map[string]int{}}
	srv := httptest.NewServer(svc)
	defer srv.Close()
	tr := &http.Transport{MaxIdleConnsPerHost: cfg.workers}
	defer tr.CloseIdleConnections()
	l := &loader{url: srv.URL, tr: tr, body: newPayload(), rate: cfg.rate, workers: cfg.workers}

	res := result{Run: cfg.run, Date: time.Now().UTC().Format(time.RFC3339), GoVersion: runtime.Version(),
		Machine: machineInfo(), DurationS: cfg.duration.Seconds(), RateRPS: cfg.rate, Workers: cfg.workers, Interleave: cfg.interleave}
	// The segments run in the order of segmentOrder. The first baseline is the start of the drift of the round and the last one its end
	// (baseline_start, baseline_end); each phase is read against the baseline taken just before it.
	l.run(min(warmup, cfg.duration))
	if cfg.profile != "" {
		runtime.SetBlockProfileRate(blockRate)
		defer runtime.SetBlockProfileRate(0) // the block profile is off again when measure returns (BE-F5-010)
	}
	var base measurement
	for i, seg := range segmentOrder(cfg.phases, cfg.interleave) {
		name := fmt.Sprintf("%02d-%s", i, seg)
		if seg == baseLabel {
			m, err := profiled(cfg, name, func() (measurement, error) { return measurePhase(l, cfg.duration, nil) })
			if err != nil {
				return result{}, fmt.Errorf("baseline: %w", err)
			}
			if i == 0 {
				res.BaselineStart = m
			}
			base = m
			continue
		}
		rc, kind, err := phaseRecipe(seg, cfg.duration)
		if err != nil {
			return result{}, err
		}
		sc, err := gopherscope.New(gopherscope.WithService("overhead"), gopherscope.WithLimits(limitsFor(cfg.duration)))
		if err != nil {
			return result{}, err
		}
		loop := sessionLoop(sc, rc)
		if kind == "uso" {
			loop = pacedLoop(sc, rc, gopherscope.DefaultLimits().MinInterval)
		}
		with, err := profiled(cfg, name, func() (measurement, error) { return measurePhase(l, cfg.duration, loop) })
		cerr := sc.Close()
		if err != nil {
			return result{}, fmt.Errorf("%s: %w", seg, err)
		}
		if cerr != nil {
			return result{}, cerr
		}
		log.Printf("fase %s (%s): cpu %.1f%% sem sessão, %.1f%% com; p99 %.2f ms e %.2f ms; sessões %d", seg, kind,
			base.CPUPercent, with.CPUPercent, base.P99ms, with.P99ms, with.Sessions)
		res.Rows = append(res.Rows, row{Phase: seg, Kind: kind, Baseline: base, WithSession: with, CPUPerSessionMS: cpuPerSessionMS(base, with)})
	}
	res.BaselineEnd = base
	markDrift(&res)
	return res, nil
}

// machineInfo reads the CPU model and the memory of the machine from /proc, where they are; the fields stay empty elsewhere.
func machineInfo() machine {
	m := machine{OS: runtime.GOOS, Arch: runtime.GOARCH, NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0)}
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for line := range strings.Lines(string(b)) {
			if v, ok := strings.CutPrefix(line, "model name"); ok {
				m.CPUModel = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), ":"))
				break
			}
		}
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for line := range strings.Lines(string(b)) {
			if v, ok := strings.CutPrefix(line, "MemTotal:"); ok {
				var kb float64
				_, _ = fmt.Sscanf(strings.TrimSpace(v), "%f", &kb)
				m.MemTotalMB = kb / 1024
				break
			}
		}
	}
	return m
}

// merge reads the batch files of several runs and returns the median of each phase over the runs, with the range of the CPU and the p99
// across them, so the variation goes with the number.
func merge(paths []string) (result, error) {
	var runs []result
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return result{}, err
		}
		var r result
		if err := json.Unmarshal(b, &r); err != nil {
			return result{}, fmt.Errorf("%s: %w", p, err)
		}
		if r.Discarded {
			// A round over driftLimit is not counted; it is repeated, and its file stays as the record of the attempt.
			log.Printf("%s: rodada descartada (deriva de p99 %.1f%%)", p, r.DriftP99Pct)
			continue
		}
		runs = append(runs, r)
	}
	if len(runs) == 0 {
		return result{}, errors.New("nenhuma rodada aceita para mesclar")
	}
	out := result{Run: "mediana", Date: time.Now().UTC().Format(time.RFC3339), GoVersion: runs[0].GoVersion, Machine: runs[0].Machine,
		DurationS: runs[0].DurationS, RateRPS: runs[0].RateRPS, Workers: runs[0].Workers, Interleave: runs[0].Interleave}
	var starts, ends []row
	for _, r := range runs {
		if !slices.Contains(out.Runs, r.Run) {
			out.Runs = append(out.Runs, r.Run)
		}
		starts = append(starts, row{Baseline: r.BaselineStart})
		ends = append(ends, row{Baseline: r.BaselineEnd})
	}
	out.BaselineStart = medianOf(starts, func(r row) measurement { return r.Baseline })
	out.BaselineEnd = medianOf(ends, func(r row) measurement { return r.Baseline })
	names := []string{}
	byPhase := map[string][]row{}
	for _, r := range runs {
		for _, rw := range r.Rows {
			if _, seen := byPhase[rw.Phase]; !seen {
				names = append(names, rw.Phase)
			}
			byPhase[rw.Phase] = append(byPhase[rw.Phase], rw)
		}
	}
	for _, name := range names {
		rws := byPhase[name]
		m := row{Phase: name, Kind: rws[0].Kind}
		m.Baseline = medianOf(rws, func(r row) measurement { return r.Baseline })
		m.WithSession = medianOf(rws, func(r row) measurement { return r.WithSession })
		ps := make([]float64, 0, len(rws))
		for _, r := range rws {
			ps = append(ps, r.CPUPerSessionMS)
		}
		m.CPUPerSessionMS = medianFloat(ps)
		m.Ranges = rangesOf(rws)
		out.Rows = append(out.Rows, m)
	}
	return out, nil
}

// rangesOf returns the lowest and highest values of the CPU and the p99 over the rows of one phase.
func rangesOf(rws []row) *ranges {
	lo := func(f func(row) float64) float64 {
		v := math.Inf(1)
		for _, r := range rws {
			v = min(v, f(r))
		}
		return v
	}
	hi := func(f func(row) float64) float64 {
		v := math.Inf(-1)
		for _, r := range rws {
			v = max(v, f(r))
		}
		return v
	}
	cw := func(r row) float64 { return r.WithSession.CPUPercent }
	pw := func(r row) float64 { return r.WithSession.P99ms }
	cb := func(r row) float64 { return r.Baseline.CPUPercent }
	ps := func(r row) float64 { return r.CPUPerSessionMS }
	return &ranges{CPUWithMin: lo(cw), CPUWithMax: hi(cw), P99WithMin: lo(pw), P99WithMax: hi(pw), CPUBaseMin: lo(cb), CPUBaseMax: hi(cb),
		SessMinMS: lo(ps), SessMaxMS: hi(ps)}
}

// medianOf returns the field-wise median of the measurements that pick returns for each row.
func medianOf(rws []row, pick func(row) measurement) measurement {
	col := func(f func(measurement) float64) float64 {
		v := make([]float64, 0, len(rws))
		for _, r := range rws {
			v = append(v, f(pick(r)))
		}
		slices.Sort(v)
		n := len(v)
		if n%2 == 1 {
			return v[n/2]
		}
		return (v[n/2-1] + v[n/2]) / 2
	}
	return measurement{
		CPUPercent: col(func(m measurement) float64 { return m.CPUPercent }),
		CPUSec:     col(func(m measurement) float64 { return m.CPUSec }),
		P50ms:      col(func(m measurement) float64 { return m.P50ms }),
		P99ms:      col(func(m measurement) float64 { return m.P99ms }),
		Requests:   int(col(func(m measurement) float64 { return float64(m.Requests) })),
		Errors:     int(col(func(m measurement) float64 { return float64(m.Errors) })),
		HeapMB:     col(func(m measurement) float64 { return m.HeapMB }),
		HeapPeakMB: col(func(m measurement) float64 { return m.HeapPeakMB }),
		Sessions:   int(col(func(m measurement) float64 { return float64(m.Sessions) })),
		WallS:      col(func(m measurement) float64 { return m.WallS }),
	}
}

// writeTable renders the result as a Markdown table: per phase, the CPU and p99 without and with the session, the change, the CPU that
// the sessions cost per session (the CPU above the baseline for the wall time of the phase, divided by the sessions), and the heap peak.
func writeTable(res result) string {
	var b strings.Builder
	if res.BaselineEnd.WallS > 0 && len(res.Rows) > 0 {
		fmt.Fprintf(&b, "Linha de base do lote: CPU %.1f%% e p99 %.2f ms no início; CPU %.1f%% e p99 %.2f ms no fim.\n\n",
			res.BaselineStart.CPUPercent, res.BaselineStart.P99ms, res.BaselineEnd.CPUPercent, res.BaselineEnd.P99ms)
		if res.Run != "mediana" {
			fmt.Fprintf(&b, "Deriva da rodada (p99 do início ao fim): %+.1f%%; descartada: %t.\n\n", res.DriftP99Pct, res.Discarded)
		}
	}
	fmt.Fprintf(&b, "| Fase | Tipo | CPU sem sessão (%%) | CPU com sessão (%%) | Δ CPU (pontos) | p99 sem (ms) | p99 com (ms) | Δ p99 (%%) | CPU por sessão (ms) | Heap pico com sessão (MB) | Sessões | Faixa CPU com sessão (%%) | Faixa p99 com sessão (ms) |\n")
	fmt.Fprintf(&b, "|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, r := range res.Rows {
		dp99 := 0.0
		if r.Baseline.P99ms > 0 {
			dp99 = (r.WithSession.P99ms/r.Baseline.P99ms - 1) * 100
		}
		perSession := r.CPUPerSessionMS
		cr, pr := "-", "-"
		if r.Ranges != nil {
			cr = fmt.Sprintf("%.1f–%.1f", r.Ranges.CPUWithMin, r.Ranges.CPUWithMax)
			pr = fmt.Sprintf("%.2f–%.2f", r.Ranges.P99WithMin, r.Ranges.P99WithMax)
		}
		fmt.Fprintf(&b, "| %s | %s | %.1f | %.1f | %+.1f | %.2f | %.2f | %+.1f | %.2f | %.1f | %d | %s | %s |\n", r.Phase, r.Kind,
			r.Baseline.CPUPercent, r.WithSession.CPUPercent, r.WithSession.CPUPercent-r.Baseline.CPUPercent,
			r.Baseline.P99ms, r.WithSession.P99ms, dp99, perSession, r.WithSession.HeapPeakMB, r.WithSession.Sessions, cr, pr)
	}
	return b.String()
}

// run parses the flags and runs the batch or the merge.
func run() error {
	if err := cpuSupported(); err != nil {
		return err
	}
	var (
		duration = flag.Duration("duration", 60*time.Second, "duração de cada fase")
		rate     = flag.Int("rate", 300, "requisições por segundo da carga de referência")
		workers  = flag.Int("workers", 16, "goroutines que enviam a carga")
		phases   = flag.String("phases", "", "fases separadas por vírgula (perfis e receitas); vazio roda todas")
		runID    = flag.String("run", "run-1", "identificador da rodada, gravado no JSON")
		out      = flag.String("out", "overhead.json", "arquivo JSON de saída")
		table    = flag.String("table", "", "arquivo Markdown de saída; vazio grava o .md ao lado do JSON")
		merges   = flag.String("merge", "", "arquivos JSON de rodadas a medianizar, separados por vírgula; com ele não há medição")
		inter    = flag.Bool("interleave", false, "uma base antes de cada fase (base, fase, base, ...), em vez de uma base para o lote")
		profile  = flag.String("profile", "", "prefixo dos perfis de CPU e de bloqueio de cada segmento; diagnóstico, fora das rodadas medidas")
	)
	flag.Parse()
	var res result
	var err error
	if *merges != "" {
		res, err = merge(strings.Split(*merges, ","))
	} else {
		cfg := config{duration: *duration, rate: *rate, workers: *workers, run: *runID, interleave: *inter, profile: *profile}
		if *phases != "" {
			cfg.phases = strings.Split(*phases, ",")
		}
		res, err = measure(cfg)
	}
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	tp := *table
	if tp == "" {
		tp = strings.TrimSuffix(*out, ".json") + ".md"
	}
	return os.WriteFile(tp, []byte(writeTable(res)), 0o644)
}

// main runs the tool and exits with status 1 on the first error.
func main() {
	if err := run(); err != nil {
		log.Printf("overhead: %v", err)
		os.Exit(1)
	}
}
