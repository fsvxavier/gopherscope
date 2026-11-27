// File summary.go holds Summarize: it reads an execution trace as a stream with golang.org/x/exp/trace and keeps only the summary,
// never the events (RFC-0008 §3, §4.1, §5 R4 and R5; ADR-0007 §2 and §3). It is the only file that imports the experimental package.

package tracex

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	exptrace "golang.org/x/exp/trace"
)

// thMaxTraceBytes is the declared threshold of the bytes read from one trace (RFC-0008 §5, ADR-0013).
const thMaxTraceBytes = "trace.max_trace_bytes"

// gomaxprocsMetric is the metric of the trace that holds GOMAXPROCS (runtime/metrics name, Go 1.26 and 1.27).
const gomaxprocsMetric = "/sched/gomaxprocs:threads"

// Memory bounds of the accumulator. They cap what Summary keeps, so that a long trace does not grow the summary; they are not
// detection limits. A wait key beyond maxWaitKeys evicts the shortest waits, and the GC ranges beyond maxGCRanges are not kept.
const (
	maxStackFrames = 12
	maxWaitKeys    = 4000
	maxGCRanges    = 4096
	topWaitCount   = 20
)

func init() {
	detector.DeclareThreshold(thMaxTraceBytes, 256<<20, "bytes", detector.Domain{Min: 0, Max: math.Inf(1)})
}

// Summary is what Summarize extracts from one trace in a single pass (RFC-0008 §4.1). Duration runs from the first event to the
// last one. ProcBusy is the time that the processors spent running a goroutine, added over all of them. Procs is GOMAXPROCS as the
// trace recorded it. GCRanges holds the collection cycles, the stop-the-world pauses and the assists (Range.Assist), in trace order.
// TopWaits holds the longest waits, with their reason and stack. When the read stops early, Partial is true and Warning says why.
type Summary struct {
	Duration     time.Duration
	Procs        int
	ProcBusy     time.Duration
	RunnableWait Histogram
	GCRanges     []Range
	TopWaits     []Wait
	EventsRead   int
	BytesRead    int64
	Partial      bool
	Warning      string
}

// Range is a named interval of the trace, with its start and end measured from the first event. Assist marks a mark assist: an
// allocation that made the goroutine help the collector.
type Range struct {
	Name       string
	Start, End time.Duration
	Assist     bool
}

// Wait is the total time that goroutines spent blocked for one reason and one stack, with the number of such waits. Stack holds at
// most maxStackFrames frames, the innermost first.
type Wait struct {
	Reason string
	Total  time.Duration
	Count  int64
	Stack  []Frame
}

// Frame is one frame of a copied stack. The trace keeps its stacks in tables of its own, so a Frame is copied out of them.
type Frame struct {
	Function string
	File     string
	Line     int
}

// Summarize reads the execution trace in r as a stream and returns its summary. The byte limit is the declared threshold
// trace.max_trace_bytes (256 MiB by default): past it the read stops and the summary is partial, with a warning (R4). A read that
// fails in the middle returns the partial summary and an error that is ErrTruncated (R5); a stream that is not a trace returns
// ErrUnsupported and no summary. A cancelled ctx stops the read and returns ctx.Err(). Summarize never panics.
// Example: a trace of 2 s on 4 processors whose goroutines run half the time gives Duration 2 s, Procs 4 and ProcBusy 4 s.
func Summarize(ctx context.Context, r io.Reader) (*Summary, error) {
	return summarize(ctx, r, defaultLimit())
}

// defaultLimit returns the value in use of trace.max_trace_bytes: the declared default, since Summarize takes no thresholds.
func defaultLimit() int64 {
	return int64(detector.Thresholds{}.Get(thMaxTraceBytes))
}

// summarize is Summarize with an explicit byte limit, so that the tests can read past a small limit.
func summarize(ctx context.Context, r io.Reader, limit int64) (s *Summary, err error) {
	defer func() {
		if p := recover(); p != nil {
			s, err = nil, fmt.Errorf("%w: reader panic: %v", ErrUnsupported, p)
		}
	}()
	lr := &limitReader{ctx: ctx, r: r, max: limit}
	tr, err := exptrace.NewReader(lr)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	a := &accumulator{}
	var readErr error
	for {
		ev, e := tr.ReadEvent()
		if e == io.EOF {
			break
		}
		if e != nil {
			readErr = e
			break
		}
		a.add(ev)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	s = a.summary()
	s.BytesRead = lr.n
	switch {
	case lr.exceeded:
		s.Partial = true
		s.Warning = fmt.Sprintf("trace read stopped at trace.max_trace_bytes (%d bytes)", limit)
	case readErr != nil:
		s.Partial = true
		s.Warning = fmt.Sprintf("trace truncated after %d events: %v", s.EventsRead, readErr)
		return s, fmt.Errorf("%w: %v", ErrTruncated, readErr)
	}
	return s, nil
}

// limitReader hands out at most max bytes and stops the trace reader at that point. It returns the cancellation of ctx on the next
// read, so a read that is blocked in the input ends as soon as the next read comes in. exceeded is set when the input has more bytes
// past the limit, so that a trace of exactly max bytes is not reported as partial.
type limitReader struct {
	ctx      context.Context
	r        io.Reader
	max      int64
	n        int64
	exceeded bool
}

// Read implements io.Reader over the first max bytes of the input.
func (l *limitReader) Read(p []byte) (int, error) {
	if err := l.ctx.Err(); err != nil {
		return 0, err
	}
	if l.n >= l.max {
		var one [1]byte
		k, err := l.r.Read(one[:])
		if k > 0 {
			l.exceeded = true
			return 0, io.EOF
		}
		if err != nil && err != io.EOF {
			return 0, err
		}
		return 0, io.EOF
	}
	if rest := l.max - l.n; int64(len(p)) > rest {
		p = p[:rest]
	}
	k, err := l.r.Read(p)
	l.n += int64(k)
	return k, err
}

// pendingWait is a goroutine that is blocked now: when it started, the reason and the stack of the transition that blocked it.
type pendingWait struct {
	start  exptrace.Time
	reason string
	stack  []Frame
}

// rangeKey names an open range: its name and the resource it is scoped to.
type rangeKey struct {
	name  string
	scope exptrace.ResourceID
}

// accumulator folds the events of one trace into the summary. It keeps counters, a histogram, the GC ranges and the wait table,
// and nothing else about the events.
type accumulator struct {
	events       int
	first, last  exptrace.Time
	seen         bool
	procsMetric  uint64
	procsSeen    map[exptrace.ProcID]bool
	procStart    map[exptrace.ProcID]exptrace.Time
	procBusy     time.Duration
	runnableFrom map[exptrace.GoID]exptrace.Time
	runnable     Histogram
	waitFrom     map[exptrace.GoID]pendingWait
	waits        map[string]*Wait
	openRanges   map[rangeKey]exptrace.Time
	gc           []Range
}

// add folds one event into the accumulator.
func (a *accumulator) add(ev exptrace.Event) {
	t := ev.Time()
	if !a.seen {
		a.first, a.seen = t, true
	}
	a.last = t
	a.events++
	switch ev.Kind() {
	case exptrace.EventMetric:
		if m := ev.Metric(); m.Name == gomaxprocsMetric && m.Value.Kind() == exptrace.ValueUint64 {
			a.procsMetric = m.Value.Uint64()
		}
	case exptrace.EventStateTransition:
		st := ev.StateTransition()
		switch st.Resource.Kind {
		case exptrace.ResourceProc:
			from, to := st.Proc()
			a.proc(st.Resource.Proc(), from, to, t)
		case exptrace.ResourceGoroutine:
			from, to := st.Goroutine()
			a.goroutine(st.Resource.Goroutine(), from, to, t, st.Reason, st.Stack)
		}
	case exptrace.EventRangeBegin, exptrace.EventRangeActive:
		rg := ev.Range()
		if a.openRanges == nil {
			a.openRanges = map[rangeKey]exptrace.Time{}
		}
		a.openRanges[rangeKey{rg.Name, rg.Scope}] = t
	case exptrace.EventRangeEnd:
		a.endRange(ev.Range(), t)
	}
}

// proc accounts the running time of one processor: from the moment it starts running a goroutine to the moment it stops.
func (a *accumulator) proc(id exptrace.ProcID, from, to exptrace.ProcState, t exptrace.Time) {
	if a.procsSeen == nil {
		a.procsSeen = map[exptrace.ProcID]bool{}
		a.procStart = map[exptrace.ProcID]exptrace.Time{}
	}
	a.procsSeen[id] = true
	if to == exptrace.ProcRunning {
		a.procStart[id] = t
	}
	if from == exptrace.ProcRunning {
		if s, ok := a.procStart[id]; ok {
			a.procBusy += t.Sub(s)
			delete(a.procStart, id)
		}
	}
}

// goroutine accounts the runnable wait of a goroutine (from runnable to running) and its blocked waits. The resource of the
// transition is the goroutine whose state changes; the event's own goroutine is the one before the transition.
func (a *accumulator) goroutine(id exptrace.GoID, from, to exptrace.GoState, t exptrace.Time, reason string, stack exptrace.Stack) {
	if a.runnableFrom == nil {
		a.runnableFrom = map[exptrace.GoID]exptrace.Time{}
		a.waitFrom = map[exptrace.GoID]pendingWait{}
	}
	if to == exptrace.GoRunnable {
		a.runnableFrom[id] = t
	}
	if to == exptrace.GoRunning {
		if s, ok := a.runnableFrom[id]; ok {
			a.runnable.add(t.Sub(s))
			delete(a.runnableFrom, id)
		}
	}
	if to == exptrace.GoWaiting && from != exptrace.GoWaiting {
		a.waitFrom[id] = pendingWait{start: t, reason: reason, stack: copyFrames(stack)}
	}
	if from == exptrace.GoWaiting && to != exptrace.GoWaiting {
		if p, ok := a.waitFrom[id]; ok {
			a.addWait(p, t.Sub(p.start))
			delete(a.waitFrom, id)
		}
	}
	if to == exptrace.GoNotExist {
		delete(a.runnableFrom, id)
		delete(a.waitFrom, id)
	}
}

// endRange closes the range opened with the same name and scope. Only the collection cycles, the stop-the-world pauses and the assists
// are kept (RFC-0008 §5 R1): the background sweep runs on every processor and would fill the table, so it is not kept.
func (a *accumulator) endRange(rg exptrace.Range, t exptrace.Time) {
	key := rangeKey{rg.Name, rg.Scope}
	start, ok := a.openRanges[key]
	if !ok {
		return
	}
	delete(a.openRanges, key)
	if !gcRange(rg.Name) || len(a.gc) >= maxGCRanges {
		return
	}
	a.gc = append(a.gc, Range{
		Name:   rg.Name,
		Start:  start.Sub(a.first),
		End:    t.Sub(a.first),
		Assist: rg.Name == "GC mark assist",
	})
}

// gcRange reports whether a range of this name is kept in GCRanges: the concurrent mark phase, the assists and the stop-the-world
// pauses of the collector. The names are the ones the Go 1.26 and 1.27 traces record (RFC-0008 §10.1).
func gcRange(name string) bool {
	return name == "GC concurrent mark phase" || name == "GC mark assist" || strings.HasPrefix(name, "stop-the-world (GC ")
}

// addWait adds a wait of duration d to its key, which is the reason and the stack. When the table is full, it keeps the longest
// half of its waits, so the table stays within maxWaitKeys.
func (a *accumulator) addWait(p pendingWait, d time.Duration) {
	if a.waits == nil {
		a.waits = map[string]*Wait{}
	}
	key := waitKey(p.reason, p.stack)
	w, ok := a.waits[key]
	if !ok {
		if len(a.waits) >= maxWaitKeys {
			a.pruneWaits(maxWaitKeys / 2)
		}
		w = &Wait{Reason: p.reason, Stack: p.stack}
		a.waits[key] = w
	}
	w.Total += d
	w.Count++
}

// pruneWaits keeps the keep waits with the largest totals, and drops the others.
func (a *accumulator) pruneWaits(keep int) {
	type entry struct {
		key string
		w   *Wait
	}
	all := make([]entry, 0, len(a.waits))
	for k, w := range a.waits {
		all = append(all, entry{k, w})
	}
	slices.SortFunc(all, func(x, y entry) int { return cmp.Compare(y.w.Total, x.w.Total) })
	for _, e := range all[min(keep, len(all)):] {
		delete(a.waits, e.key)
	}
}

// summary closes the intervals that are still open at the end of the trace and returns the summary.
func (a *accumulator) summary() *Summary {
	s := &Summary{EventsRead: a.events, RunnableWait: a.runnable, GCRanges: a.gc}
	busy := a.procBusy
	if a.seen {
		s.Duration = a.last.Sub(a.first)
		for _, start := range a.procStart {
			busy += a.last.Sub(start)
		}
		for id, p := range a.waitFrom {
			a.addWait(p, a.last.Sub(p.start))
			delete(a.waitFrom, id)
		}
	}
	s.ProcBusy = busy
	s.Procs = int(a.procsMetric)
	if s.Procs == 0 {
		s.Procs = len(a.procsSeen)
	}
	all := make([]*Wait, 0, len(a.waits))
	for _, w := range a.waits {
		all = append(all, w)
	}
	slices.SortFunc(all, func(x, y *Wait) int { return cmp.Compare(y.Total, x.Total) })
	for _, w := range all[:min(topWaitCount, len(all))] {
		s.TopWaits = append(s.TopWaits, *w)
	}
	return s
}

// copyFrames copies at most maxStackFrames frames of st into a slice of its own, so that no table of the trace is kept.
func copyFrames(st exptrace.Stack) []Frame {
	var out []Frame
	for f := range st.Frames() {
		if len(out) == maxStackFrames {
			break
		}
		out = append(out, Frame{Function: f.Func, File: f.File, Line: int(f.Line)})
	}
	return out
}

// waitKey identifies a wait by its reason and its stack, so that the same blocking point adds to the same entry.
func waitKey(reason string, stack []Frame) string {
	var b strings.Builder
	b.WriteString(reason)
	for _, f := range stack {
		b.WriteByte(0)
		b.WriteString(f.Function)
		b.WriteByte(0)
		b.WriteString(f.File)
		fmt.Fprintf(&b, ":%d", f.Line)
	}
	return b.String()
}
