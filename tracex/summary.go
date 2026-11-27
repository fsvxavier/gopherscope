// File summary.go holds Summarize: it reads an execution trace as a stream with golang.org/x/exp/trace and keeps only the summary,
// never the events (RFC-0008 §3, §4.1, §5 R4 and R5; ADR-0007 §2 and §3). It is the only file that imports the experimental package.

package tracex

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	exptrace "golang.org/x/exp/trace"
)

// DefaultMaxBytes is the default of trace.max_trace_bytes: the bytes read from one trace before the read stops (RFC-0008 §5, ADR-0013).
// The threshold is declared by the detectors of trace (detector/rt), and tracex does not import detector, so the import graph
// stays acyclic (RFC-0008 §10.1, 2026-11-27).
const DefaultMaxBytes int64 = 256 << 20

// gomaxprocsMetric is the metric of the trace that holds GOMAXPROCS (runtime/metrics name, Go 1.26 and 1.27).
const gomaxprocsMetric = "/sched/gomaxprocs:threads"

// maxEntries bounds every table of the accumulator that grows with the trace: the blocked goroutines, the runnable goroutines, the
// waits by reason and stack, and the GC ranges. It is a memory bound, not a detection limit (ADR-0013 §4 does not reach it). When a
// table is full, the entries beyond it are dropped or evicted, and counted in the Warning of the summary (RFC-0008 §3, §5 R5).
const maxEntries = 4096

// maxStackFrames is how many frames of a stack are copied; topWaitCount is how many waits TopWaits lists (RFC-0008 §4.1).
const (
	maxStackFrames = 12
	topWaitCount   = 20
)

// Summary is what Summarize extracts from one trace in a single pass (RFC-0008 §4.1). Duration runs from the first event to the
// last one. ProcBusy is the time that the processors spent running a goroutine, added over all of them. Procs is GOMAXPROCS as the
// trace recorded it. GCRanges holds the collection cycles, the stop-the-world pauses and the assists (Range.Assist), in trace order.
// TopWaits holds the longest waits of the program, with their reason and stack; the waits of the runtime itself (system goroutines
// and the collector) are left out, because RFC-0008 §5 R3 looks for a synchronization point of the user. When the read stops early,
// Partial is true; Warning says why, and says also when a table was full.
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

// Wait is the total time that goroutines of the program spent blocked for one reason and one stack, with the number of such waits.
// Total adds up the goroutines, so it can exceed Duration. A wait still open at the last event is closed there. Stack holds at most
// maxStackFrames frames, the innermost first.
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

// defaultLimit returns the value in use of trace.max_trace_bytes: DefaultMaxBytes, since Summarize takes no thresholds.
func defaultLimit() int64 {
	return DefaultMaxBytes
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
	var warn string
	switch {
	case lr.exceeded:
		s.Partial = true
		warn = fmt.Sprintf("trace read stopped at trace.max_trace_bytes (%d bytes)", limit)
	case readErr != nil:
		s.Partial = true
		s.Warning = joinWarnings(fmt.Sprintf("trace truncated after %d events: %v", s.EventsRead, readErr), s.Warning)
		return s, fmt.Errorf("%w: %v", ErrTruncated, readErr)
	}
	s.Warning = joinWarnings(warn, s.Warning)
	return s, nil
}

// joinWarnings joins the non-empty warnings with "; ".
func joinWarnings(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, "; ")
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

// openWait is a goroutine of the program that is blocked now: when it started, and the Wait its time goes to. The Wait is looked up
// when the goroutine blocks, so no stack is kept per goroutine.
type openWait struct {
	start exptrace.Time
	w     *Wait
}

// rangeKey names an open range: its name and the resource it is scoped to.
type rangeKey struct {
	name  string
	scope exptrace.ResourceID
}

// accumulator folds the events of one trace into the summary. Its tables are bounded by maxEntries: it keeps counters, a histogram,
// the GC ranges and the wait table, and nothing else about the events.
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
	open         map[exptrace.GoID]openWait
	waits        map[string]*Wait
	openRanges   map[rangeKey]exptrace.Time
	gc           []Range
	// droppedOpen, droppedRunnable and droppedGC count what a full table refused; evicted counts the waits pruneWaits removed.
	droppedOpen, droppedRunnable, droppedGC, evicted int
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
	// The interval that ends here is added before the one that starts: a Running -> Running transition closes one goroutine's run
	// and opens the next, and the reverse order lost the first (RFC-0008 §10.1, 2026-11-27, BE-F3-007).
	if from == exptrace.ProcRunning {
		if s, ok := a.procStart[id]; ok {
			a.procBusy += t.Sub(s)
			delete(a.procStart, id)
		}
	}
	if to == exptrace.ProcRunning {
		a.procStart[id] = t
	}
}

// goroutine accounts the runnable wait of a goroutine (from runnable to running) and its blocked waits. The resource of the
// transition is the goroutine whose state changes; the event's own goroutine is the one before the transition. A goroutine that
// finds its table full is not tracked, and is counted.
func (a *accumulator) goroutine(id exptrace.GoID, from, to exptrace.GoState, t exptrace.Time, reason string, stack exptrace.Stack) {
	if a.runnableFrom == nil {
		a.runnableFrom = map[exptrace.GoID]exptrace.Time{}
		a.open = map[exptrace.GoID]openWait{}
	}
	if to == exptrace.GoRunnable {
		if len(a.runnableFrom) < maxEntries {
			a.runnableFrom[id] = t
		} else {
			a.droppedRunnable++
		}
	}
	if to == exptrace.GoRunning {
		if s, ok := a.runnableFrom[id]; ok {
			a.runnable.add(t.Sub(s))
			delete(a.runnableFrom, id)
		}
	}
	if to == exptrace.GoWaiting && from != exptrace.GoWaiting {
		if len(a.open) < maxEntries {
			a.open[id] = openWait{start: t, w: a.wait(reason, stack)}
		} else {
			a.droppedOpen++
		}
	}
	if from == exptrace.GoWaiting && to != exptrace.GoWaiting {
		if o, ok := a.open[id]; ok {
			o.w.Total += t.Sub(o.start)
			o.w.Count++
			delete(a.open, id)
		}
	}
	if to == exptrace.GoNotExist {
		delete(a.runnableFrom, id)
		delete(a.open, id)
	}
}

// endRange closes the range opened with the same name and scope. Only the GC ranges that gcRange keeps are stored.
func (a *accumulator) endRange(rg exptrace.Range, t exptrace.Time) {
	key := rangeKey{rg.Name, rg.Scope}
	start, ok := a.openRanges[key]
	if !ok {
		return
	}
	delete(a.openRanges, key)
	if !gcRange(rg.Name) {
		return
	}
	if len(a.gc) >= maxEntries {
		a.droppedGC++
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
// pauses of the collector. The names are the ones the Go 1.26 and 1.27 traces record (RFC-0008 §10.1). The background sweep is not
// kept: it runs on every processor and would fill the table.
func gcRange(name string) bool {
	return name == "GC concurrent mark phase" || name == "GC mark assist" || strings.HasPrefix(name, "stop-the-world (GC ")
}

// runtimeWait reports whether a wait belongs to the runtime rather than to the program: a system goroutine, or the collector.
func runtimeWait(reason string) bool {
	return strings.HasPrefix(reason, "system goroutine") || strings.HasPrefix(reason, "GC ")
}

// wait returns the Wait of a block: the entry of its reason and stack, created on the first block with that pair. When the table is
// full, the shortest half is evicted first (see pruneWaits), and the time that an evicted wait still accrues is lost.
func (a *accumulator) wait(reason string, stack exptrace.Stack) *Wait {
	if a.waits == nil {
		a.waits = map[string]*Wait{}
	}
	frames := copyFrames(stack)
	key := waitKey(reason, frames)
	if w, ok := a.waits[key]; ok {
		return w
	}
	if len(a.waits) >= maxEntries {
		a.pruneWaits(maxEntries / 2)
	}
	w := &Wait{Reason: reason, Stack: frames}
	a.waits[key] = w
	return w
}

// pruneWaits keeps the keep waits with the largest totals and drops the others, counting them in evicted.
func (a *accumulator) pruneWaits(keep int) {
	keys := a.sortedWaitKeys()
	for _, k := range keys[min(keep, len(keys)):] {
		delete(a.waits, k)
		a.evicted++
	}
}

// sortedWaitKeys returns the keys of the waits, the longest total first. Equal totals are ordered by key, which begins with the reason
// and then the stack, so that the order is the same on every run.
func (a *accumulator) sortedWaitKeys() []string {
	keys := make([]string, 0, len(a.waits))
	for k := range a.waits {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y string) int {
		if c := cmp.Compare(a.waits[y].Total, a.waits[x].Total); c != 0 {
			return c
		}
		return strings.Compare(x, y)
	})
	return keys
}

// warnings describes the tables that were full: what they dropped or evicted, so that the summary does not pass for complete.
func (a *accumulator) warnings() []string {
	var out []string
	if a.droppedOpen > 0 {
		out = append(out, fmt.Sprintf("%d blocked goroutines not tracked: the table of %d is full", a.droppedOpen, maxEntries))
	}
	if a.droppedRunnable > 0 {
		out = append(out, fmt.Sprintf("%d runnable goroutines not tracked: the table of %d is full", a.droppedRunnable, maxEntries))
	}
	if a.droppedGC > 0 {
		out = append(out, fmt.Sprintf("%d GC ranges not kept: the table of %d is full", a.droppedGC, maxEntries))
	}
	if a.evicted > 0 {
		out = append(out, fmt.Sprintf("%d wait entries evicted: the table of %d is full", a.evicted, maxEntries))
	}
	return out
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
		for id, o := range a.open {
			o.w.Total += a.last.Sub(o.start)
			o.w.Count++
			delete(a.open, id)
		}
	}
	s.ProcBusy = busy
	s.Procs = int(a.procsMetric)
	if s.Procs == 0 {
		s.Procs = len(a.procsSeen)
	}
	for _, k := range a.sortedWaitKeys() {
		if w := a.waits[k]; !runtimeWait(w.Reason) {
			s.TopWaits = append(s.TopWaits, *w)
			if len(s.TopWaits) == topWaitCount {
				break
			}
		}
	}
	s.Warning = joinWarnings(a.warnings()...)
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
