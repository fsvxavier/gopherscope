// File summary.go holds Summarize: it reads an execution trace as a stream with golang.org/x/exp/trace and keeps only the summary,
// never the events (RFC-0008 §3, §4.1, §5 R4 and R5; ADR-0007 §2 and §3). It is the only file that imports the experimental package.

package tracex

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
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
// and the collector) are left out, because RFC-0008 §5 R3 looks for a synchronization point of the user. TopRunnable holds the longest
// waits of the goroutines that were ready and waited for a processor, by reason and stack; the runtime's are left out, and so are the
// waits whose stack has only runtime frames. A wait with no stack counts in RunnableWait only (RFC-0008 §10.1, BE-F5-013). When the
// read stops early, Partial is true; Warning says why, and says also when a table was full.
type Summary struct {
	Duration     time.Duration
	Procs        int
	ProcBusy     time.Duration
	RunnableWait Histogram
	GCRanges     []Range
	TopWaits     []Wait
	TopRunnable  []Wait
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
	w     *waitEntry
}

// waitEntry is an entry of the wait tables: the Wait, and the key that names it in its table. The key lets the wake-up of a goroutine
// find its runnable entry without building the key again (BE-F5-015).
type waitEntry struct {
	Wait
	key string
}

// rangeKey names an open range: its name and the resource it is scoped to.
type rangeKey struct {
	name  string
	scope exptrace.ResourceID
}

// readyWait is a goroutine that is runnable now: when it became so, its stack (the one of the transition, or of the block that ends
// there), and the reason of the transition.
type readyWait struct {
	start  exptrace.Time
	reason string
	stack  []Frame
	// key is the key of the block that this wake-up ends, when keyed is set: a wake-up from a block has it, the others build theirs.
	key   string
	keyed bool
}

// accumulator folds the events of one trace into the summary. Its tables are bounded by maxEntries: it keeps counters, a histogram,
// the GC ranges, the wait tables of the blocked and the runnable goroutines, and nothing else about the events.
type accumulator struct {
	events       int
	first, last  exptrace.Time
	seen         bool
	procsMetric  uint64
	procsSeen    map[exptrace.ProcID]bool
	procStart    map[exptrace.ProcID]exptrace.Time
	procBusy     time.Duration
	runnableFrom map[exptrace.GoID]readyWait
	runnable     Histogram
	open         map[exptrace.GoID]openWait
	waits        map[string]*waitEntry
	runWaits     map[string]*waitEntry
	keyBuf       []byte  // the key of the wait in progress, reused by tableWait (BE-F5-015)
	scratch      []Frame // the frames of the block in progress, reused by wait; a table keeps a copy (BE-F5-015)
	openRanges   map[rangeKey]exptrace.Time
	gc           []Range
	// droppedOpen, droppedRunnable and droppedGC count what a full table refused; evicted and evictedRun count the entries
	// pruneTable removed from the blocked and the runnable tables.
	droppedOpen, droppedRunnable, droppedGC, evicted, evictedRun int
	// runtimeSet holds the goroutines of the runtime and of the trace reader (systemEntry), and pending the runnable waits of the goroutines
	// that began with no stack and are not classified yet (RFC-0008 §10.1, BE-F5-014). Both are bounded by maxEntries: pendingWaits
	// counts the waits held in pending. droppedRuntime counts the transitions of runtime goroutines the set refused (per transition, not per goroutine), droppedPending the goroutines
	// that found the pending table full, and countedNow the pending waits counted at once because the table of waits was full.
	runtimeSet                                               map[exptrace.GoID]struct{}
	pending                                                  map[exptrace.GoID][]time.Duration
	pendingWaits, droppedRuntime, countedNow, droppedPending int
}

// profStackDepth is the depth of the stacks that the runtime keeps for the trace: debug.profstackdepth, 128 by default. The runtime
// keeps the frames from the leaf, so a deeper stack loses its root (RFC-0008 §10.1, BE-F5-014, Lacuna (e)).
const profStackDepth = 128

// systemEntry reports whether fn, the function that a goroutine starts from, makes it a goroutine of the runtime or of the trace reader:
// runtime/trace.* and runtime.*, except the five functions that the runtime runs for the user (RFC-0008 §10.1, BE-F5-014). The
// internal/trace tool of Go keeps only runtime.main as its exception; runtime.isSystemGoroutine of Go 1.27.4 also keeps corostart and
// handleAsyncEvent, and runFinalizers and runCleanups are the user's there, so they are the user's here too.
func systemEntry(fn string) bool {
	if strings.HasPrefix(fn, "runtime/trace.") {
		return true
	}
	if !strings.HasPrefix(fn, "runtime.") {
		return false
	}
	switch fn {
	case "runtime.main", "runtime.corostart", "runtime.handleAsyncEvent", "runtime.runFinalizers", "runtime.runCleanups":
		return false
	}
	return true
}

// rootOf returns the root of st, its last frame, and whether st classifies a goroutine: it has frames and fewer than profStackDepth of
// them. The whole stack is read, not the copy of maxStackFrames, so the root of a deep stack is not the copy's last frame (BE-F5-014).
func rootOf(st exptrace.Stack) (string, bool) {
	var root string
	n := 0
	for f := range st.Frames() {
		if n++; n == profStackDepth {
			return "", false
		}
		root = f.Func
	}
	return root, n > 0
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
		a.runnableFrom = map[exptrace.GoID]readyWait{}
		a.open = map[exptrace.GoID]openWait{}
		a.runtimeSet = map[exptrace.GoID]struct{}{}
		a.pending = map[exptrace.GoID][]time.Duration{}
	}
	// A stack that classifies the goroutine comes first, so that the wait that ends in this transition is judged by it.
	root, classified := rootOf(stack)
	if to != exptrace.GoNotExist && classified {
		a.classify(id, root)
	}
	// The ready stack is read before the block that ends here is closed below, because a Waiting -> Runnable transition has none.
	if to == exptrace.GoRunnable {
		if len(a.runnableFrom) < maxEntries {
			rw := a.readyStack(id, from, reason, stack)
			rw.start = t
			a.runnableFrom[id] = rw
		} else {
			a.droppedRunnable++
		}
	}
	if to == exptrace.GoRunning {
		if s, ok := a.runnableFrom[id]; ok {
			a.readyEnded(id, s, t.Sub(s.start))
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
	// A goroutine that starts with no stack waits for the stack that classifies it: its runnable waits are pending until then.
	if from == exptrace.GoUndetermined && !classified && to != exptrace.GoNotExist {
		a.openPending(id)
	}
	if to == exptrace.GoNotExist {
		delete(a.runnableFrom, id)
		delete(a.open, id)
		delete(a.runtimeSet, id)
		a.flush(id)
	}
}

// classify applies the stack that classifies goroutine id (RFC-0008 §10.1, BE-F5-014). A root of the runtime puts the goroutine in the
// set and drops its pending waits, because they are the runtime's; a full set counts them instead. Any other root makes the goroutine
// the program's: its pending waits go to the histogram now, and the goroutine leaves the set.
func (a *accumulator) classify(id exptrace.GoID, root string) {
	if !systemEntry(root) {
		delete(a.runtimeSet, id)
		a.flush(id)
		return
	}
	if _, ok := a.runtimeSet[id]; !ok {
		if len(a.runtimeSet) >= maxEntries {
			a.droppedRuntime++
			a.flush(id)
			return
		}
		a.runtimeSet[id] = struct{}{}
	}
	a.discard(id)
}

// readyEnded accounts the ready wait d of goroutine id, which ends in running. A goroutine of the runtime is not counted. A goroutine
// with pending waits keeps this one (it has no stack yet, so it cannot reach TopRunnable), or counts it at once when the table is full.
// The others count as they always did, and the runnable waits with a stack also go to the table of the runnable waits.
func (a *accumulator) readyEnded(id exptrace.GoID, s readyWait, d time.Duration) {
	if _, ok := a.runtimeSet[id]; ok {
		return
	}
	if _, ok := a.pending[id]; ok {
		if a.pendingWaits < maxEntries {
			a.pending[id] = append(a.pending[id], d)
			a.pendingWaits++
			return
		}
		a.countedNow++
		a.runnable.add(d)
		return
	}
	a.runnable.add(d)
	a.addRunnable(s, d)
}

// openPending opens the pending entry of goroutine id, which began with no stack. A full table refuses the goroutine, which then counts
// its waits at once.
func (a *accumulator) openPending(id exptrace.GoID) {
	if _, ok := a.runtimeSet[id]; ok {
		return // a runtime goroutine that shows a stackless status again is still the runtime's
	}
	if _, ok := a.pending[id]; ok {
		return
	}
	if len(a.pending) >= maxEntries {
		a.droppedPending++
		return
	}
	a.pending[id] = nil
}

// flush adds the pending waits of goroutine id to the histogram and removes its entry: the goroutine is the program's, or it ended, or
// it is no longer tracked.
func (a *accumulator) flush(id exptrace.GoID) {
	for _, d := range a.pending[id] {
		a.runnable.add(d)
	}
	a.pendingWaits -= len(a.pending[id])
	delete(a.pending, id)
}

// discard removes the pending waits of goroutine id without counting them: they are the runtime's.
func (a *accumulator) discard(id exptrace.GoID) {
	a.pendingWaits -= len(a.pending[id])
	delete(a.pending, id)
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

// wait returns the entry of a block: the entry of its reason and stack, created on the first block with that pair. When the table is
// full, the shortest half is evicted first (see pruneTable), and the time that an evicted wait still accrues is lost.
func (a *accumulator) wait(reason string, stack exptrace.Stack) *waitEntry {
	if a.waits == nil {
		a.waits = map[string]*waitEntry{}
	}
	a.scratch = fillFrames(a.scratch[:0], stack)
	return tableWait(a.waits, &a.evicted, &a.keyBuf, reason, a.scratch)
}

// readyStack returns what a goroutine that becomes runnable carries: its stack and its reason. A transition from waiting has neither,
// so the stack, the reason and the key of the block that ends there are taken: the block is still open when this is called, and its
// reason lets the filter of runtimeWait drop a runtime block that wakes up (RFC-0008 §10.1, BE-F5-013). Other transitions carry their
// own stack, copied, because it must outlive the event (BE-F5-015).
func (a *accumulator) readyStack(id exptrace.GoID, from exptrace.GoState, reason string, stack exptrace.Stack) readyWait {
	if from == exptrace.GoWaiting {
		if o, ok := a.open[id]; ok {
			return readyWait{reason: o.w.Reason, stack: o.w.Stack, key: o.w.key, keyed: true}
		}
		return readyWait{reason: reason}
	}
	return readyWait{reason: reason, stack: copyFrames(stack)}
}

// addRunnable adds the d of one runnable wait to the table of the runnable waits, by reason and stack. A wait with no stack, or with
// only runtime frames, is left out: those are the runtime's own waits, and the table is for the program (RFC-0008 §5 R2). A wake-up from
// a block finds its entry by the key of that block, so it builds no key; the others build theirs in the scratch buffer (BE-F5-015).
func (a *accumulator) addRunnable(s readyWait, d time.Duration) {
	if len(s.stack) == 0 || runtimeWait(s.reason) || runtimeOnly(s.stack) {
		return
	}
	if a.runWaits == nil {
		a.runWaits = map[string]*waitEntry{}
	}
	var w *waitEntry
	if s.keyed {
		w = tableEntry(a.runWaits, &a.evictedRun, s.key, s.reason, s.stack)
	} else {
		w = tableWait(a.runWaits, &a.evictedRun, &a.keyBuf, s.reason, s.stack)
	}
	w.Total += d
	w.Count++
}

// tableWait returns the entry of reason and frames in tbl, created on the first use of that pair. The key is built in *buf, which the
// caller reuses: a string is made from it only for an entry that is new, so a wait that is already in the table costs no allocation
// for its key.
func tableWait(tbl map[string]*waitEntry, evicted *int, buf *[]byte, reason string, frames []Frame) *waitEntry {
	*buf = appendWaitKey((*buf)[:0], reason, frames)
	if w, ok := tbl[string(*buf)]; ok {
		return w
	}
	return tableEntry(tbl, evicted, string(*buf), reason, frames)
}

// tableEntry returns the entry of key in tbl, created when it is not there. When tbl is full, its shortest half is evicted first, and
// the count of the evicted entries is added to evicted. The frames are cloned for an entry that is new, so the caller may pass a scratch
// slice; an empty stack stays nil, as it was before.
func tableEntry(tbl map[string]*waitEntry, evicted *int, key, reason string, frames []Frame) *waitEntry {
	if w, ok := tbl[key]; ok {
		return w
	}
	if len(tbl) >= maxEntries {
		*evicted += pruneTable(tbl, maxEntries/2)
	}
	var stack []Frame
	if len(frames) > 0 {
		stack = slices.Clone(frames)
	}
	w := &waitEntry{Wait: Wait{Reason: reason, Stack: stack}, key: key}
	tbl[key] = w
	return w
}

// pruneTable keeps the keep waits of tbl with the largest totals, drops the others and returns how many it dropped.
func pruneTable(tbl map[string]*waitEntry, keep int) int {
	keys := sortedKeys(tbl)
	drop := keys[min(keep, len(keys)):]
	for _, k := range drop {
		delete(tbl, k)
	}
	return len(drop)
}

// sortedWaitKeys returns the keys of the blocked waits, the longest total first (see sortedKeys).
func (a *accumulator) sortedWaitKeys() []string {
	return sortedKeys(a.waits)
}

// sortedKeys returns the keys of tbl, the longest total first. Equal totals are ordered by key, which begins with the reason and then
// the stack, so that the order is the same on every run.
func sortedKeys(tbl map[string]*waitEntry) []string {
	keys := make([]string, 0, len(tbl))
	for k := range tbl {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y string) int {
		if c := cmp.Compare(tbl[y].Total, tbl[x].Total); c != 0 {
			return c
		}
		return strings.Compare(x, y)
	})
	return keys
}

// runtimeOnly reports whether every frame of stack is the runtime's own code (runtime.*), so that the wait is not the program's.
func runtimeOnly(stack []Frame) bool {
	for _, f := range stack {
		if !strings.HasPrefix(f.Function, "runtime.") {
			return false
		}
	}
	return true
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
	if a.droppedRuntime > 0 {
		out = append(out, fmt.Sprintf("%d runtime goroutine transitions not tracked: the set of %d is full, their waits are counted", a.droppedRuntime, maxEntries))
	}
	if a.droppedPending > 0 {
		out = append(out, fmt.Sprintf("%d goroutines not kept pending: the table of %d is full, their waits are counted at once", a.droppedPending, maxEntries))
	}
	if a.countedNow > 0 {
		out = append(out, fmt.Sprintf("%d pending waits counted at once: the table of %d waits is full", a.countedNow, maxEntries))
	}
	if a.droppedGC > 0 {
		out = append(out, fmt.Sprintf("%d GC ranges not kept: the table of %d is full", a.droppedGC, maxEntries))
	}
	if a.evicted > 0 {
		out = append(out, fmt.Sprintf("%d wait entries evicted: the table of %d is full", a.evicted, maxEntries))
	}
	if a.evictedRun > 0 {
		out = append(out, fmt.Sprintf("%d runnable wait entries evicted: the table of %d is full", a.evictedRun, maxEntries))
	}
	return out
}

// summary closes the intervals that are still open at the end of the trace and returns the summary.
func (a *accumulator) summary() *Summary {
	// The waits still pending at the end of the trace are the program's: nothing classified their goroutines (BE-F5-014, G10).
	for id := range a.pending {
		a.flush(id)
	}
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
			s.TopWaits = append(s.TopWaits, w.Wait)
			if len(s.TopWaits) == topWaitCount {
				break
			}
		}
	}
	// The runtime's waits were left out when they were added, so the cut below takes only the program's.
	for _, k := range sortedKeys(a.runWaits) {
		s.TopRunnable = append(s.TopRunnable, a.runWaits[k].Wait)
		if len(s.TopRunnable) == topWaitCount {
			break
		}
	}
	s.Warning = joinWarnings(a.warnings()...)
	return s
}

// copyFrames copies at most maxStackFrames frames of st into a slice of its own, so that no table of the trace is kept.
func copyFrames(st exptrace.Stack) []Frame {
	return fillFrames(nil, st)
}

// fillFrames appends to dst at most maxStackFrames frames of st, and returns the extended slice (BE-F5-015: wait fills a scratch slice).
func fillFrames(dst []Frame, st exptrace.Stack) []Frame {
	for f := range st.Frames() {
		if len(dst) == maxStackFrames {
			break
		}
		dst = append(dst, Frame{Function: f.Func, File: f.File, Line: int(f.Line)})
	}
	return dst
}

// appendWaitKey appends to dst the key of a wait, which identifies it by its reason and its stack so that the same blocking point adds
// to the same entry: the reason, then for each frame a zero byte, the function, a zero byte, the file and the line after a colon. The
// bytes are the ones fmt wrote before BE-F5-015. They matter: sortedKeys breaks ties of totals by key and pruneTable evicts by the same
// order, so a different key would change TopWaits and TopRunnable, not only their order.
func appendWaitKey(dst []byte, reason string, frames []Frame) []byte {
	dst = append(dst, reason...)
	for _, f := range frames {
		dst = append(dst, 0)
		dst = append(dst, f.Function...)
		dst = append(dst, 0)
		dst = append(dst, f.File...)
		dst = append(dst, ':')
		dst = strconv.AppendInt(dst, int64(f.Line), 10)
	}
	return dst
}
