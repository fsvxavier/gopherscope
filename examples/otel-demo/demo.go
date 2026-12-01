// File demo.go holds the demonstration of examples/otel-demo (RFC-0017 §5 R9, §10.1): one session of the library for each recipe, in sequence, each under a
// request span, with the loads of its area running during its window and waited for before the session ends. The loads themselves are in
// the demo_<área>.go files.

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"

	otelscope "github.com/fsvxavier/gopherscope/integrations/otel"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// demoLoad is one load of the demonstration. It runs until ctx ends, calls done when it returns (the session waits for it), and releases what it kept, so that no goroutine of
// the load outlives its session (RFC-0017 §5 R9, item 1).
type demoLoad func(ctx context.Context, done func())

// demoSession is one session of the demonstration: the recipe it collects, the thresholds that its window needs (RFC-0017 §5 R9, item 2),
// the loads that run during its window, and the time the loads run before the window starts.
type demoSession struct {
	name       string
	recipe     collector.Recipe
	thresholds detector.Thresholds
	mutex      bool
	warmup     time.Duration
	// loadsFor, when not zero, ends the loads that long after they start instead of when the window ends.
	loadsFor time.Duration
	loads    []demoLoad
}

// demoSessions lists the sessions in the order they run. The trace codes are split in two sessions because rt.sched_latency and
// conc.low_parallelism each set GOMAXPROCS to a value of their own (internal/testprog/oversub and serial), and two values cannot hold in the
// same process at once.
func demoSessions() []demoSession {
	cpuKinds := []report.Kind{report.KindCPU}
	allocKinds := []report.Kind{report.KindCPU, report.KindAllocs}
	heapKinds := []report.Kind{report.KindCPU, report.KindHeap, report.KindAllocs}
	heapPair := []report.Kind{report.KindHeap}
	return []demoSession{
		{
			name: "cpu-hot",
			// One second here, in cpu-logging and in block, so that the test binary of the example fits in 30 s with -race; alloc keeps two,
			// because with one cpu.gc_pressure missed once in six runs (RFC-0017 §10.1, 2026-12-01).
			recipe: collector.Recipe{Name: "demo-cpu-hot", Window: time.Second, Kinds: cpuKinds},
			loads:  []demoLoad{demoBusyLoop, demoHotPath, demoNPlusOne},
		},
		{
			name:   "cpu-logging",
			recipe: collector.Recipe{Name: "demo-cpu-logging", Window: time.Second, Kinds: cpuKinds},
			loads:  []demoLoad{demoLogging, demoSerialize},
		},
		{
			name:   "alloc",
			recipe: collector.Recipe{Name: "demo-alloc", Window: 2 * time.Second, Kinds: allocKinds},
			// cpu.gc_share 0.20: the GC share of the session measured 0.264 to 0.311 against the default 0.25 (RFC-0017 §10.1, 2026-12-01).
			thresholds: detector.Thresholds{"cpu.gc_share": 0.20},
			loads:      []demoLoad{demoGCPressure, demoRegexCompile},
		},
		{
			name: "heap-churn",
			recipe: collector.Recipe{
				Name: "demo-heap-churn", Window: 2 * time.Second, Kinds: heapKinds,
				Pair: heapPair, PairGap: time.Second, ForceGC: true,
			},
			// mem.churn_share 0.05: read_all and string_concat stay in the total of the window, so the share of the churn site measured
			// 0.069 to 0.116 across the runs of RFC-0017 §10.1 (2026-11-30 and 2026-12-01) against the default 0.10.
			thresholds: detector.Thresholds{"mem.readall_min_bytes": 8 << 20, "mem.concat_min_objects": 1e4, "mem.churn_share": 0.05},
			// The loads end 100 ms before the window does, so no slice of the churn site is allocated during the GC of the second heap
			// snapshot: one allocated there counts as in use, and the retained fraction of the site reached 0.093 against
			// mem.churn_retained_ratio 0.05; with the loads stopped it stayed at 0.0037 or less (RFC-0017 §10.1, 2026-12-01).
			loadsFor: 1900 * time.Millisecond,
			loads:    []demoLoad{demoAllocChurn, demoStringConcat, demoReadAll},
		},
		{
			name: "heap-leak",
			recipe: collector.Recipe{
				Name: "demo-heap-leak", Window: 2 * time.Second, Kinds: heapKinds,
				Pair: heapPair, PairGap: time.Second, ForceGC: true,
			},
			thresholds: detector.Thresholds{"mem.leak_min_growth_bytes": 1 << 20, "mem.escape_min_objects": 1e5},
			loads:      []demoLoad{demoLeak, demoHeapEscape},
		},
		{
			name: "goroutine-conc",
			recipe: collector.Recipe{
				Name: "demo-goroutine-conc", Window: 2 * time.Second,
				Kinds: []report.Kind{report.KindGoroutine, report.KindThreadCreate},
				Pair:  []report.Kind{report.KindGoroutine}, PairGap: time.Second,
			},
			thresholds: detector.Thresholds{"conc.stuck_min_minutes": 0},
			warmup:     200 * time.Millisecond,
			loads:      []demoLoad{demoDeadlock, demoThreadCreation},
		},
		{
			name: "goroutine-leak",
			recipe: collector.Recipe{
				Name: "demo-goroutine-leak", Window: 2 * time.Second,
				Kinds: []report.Kind{report.KindGoroutine},
				Pair:  []report.Kind{report.KindGoroutine}, PairGap: time.Second,
			},
			loads: []demoLoad{demoGoroutineLeak},
		},
		{
			// No pair here: io.slow_external_call with a pair fires only when its site grows, and the requests are in flight before the
			// first snapshot (RFC-0007 §5 R1), so the count alone must fire it, as in problem-io-slow-external-call.
			name: "goroutine-io",
			recipe: collector.Recipe{
				Name: "demo-goroutine-io", Window: 2 * time.Second,
				Kinds: []report.Kind{report.KindGoroutine},
			},
			warmup: 200 * time.Millisecond,
			loads:  []demoLoad{demoConnPool, demoSlowCall},
		},
		{
			name: "block",
			recipe: collector.Recipe{
				Name: "demo-block", Window: time.Second,
				Kinds: []report.Kind{report.KindBlock, report.KindMutex},
				Pair:  []report.Kind{report.KindBlock, report.KindMutex}, PairGap: time.Second,
			},
			mutex: true,
			loads: []demoLoad{demoChannelBlock, demoMutexContention},
		},
		{
			name: "trace",
			// One second: under -race the session took 7.9 s with a window of two and 4.1 s to 4.4 s with one, and both rules of the
			// session judge a share, not a duration (RFC-0017 §10.1, 2026-11-30).
			recipe: collector.Recipe{Name: "demo-trace", TraceWindow: time.Second, Kinds: []report.Kind{report.KindTrace}},
			// conc.parallel_min_util 0.40: with the GC load in the same session the use of the processors measured 0.27 to 0.30 against the
			// default 0.30, strict, and the binary without -race missed the code (RFC-0017 §10.1, 2026-11-30).
			thresholds: detector.Thresholds{"conc.parallel_min_util": 0.40},
			loads:      []demoLoad{demoGCLatency, demoLowParallelism},
		},
		{
			name:   "trace-sched",
			recipe: collector.Recipe{Name: "demo-trace-sched", TraceWindow: 2 * time.Second, Kinds: []report.Kind{report.KindTrace}},
			// The warm-up puts the workers of demoSchedLatency to work before the trace starts.
			warmup: 200 * time.Millisecond,
			loads:  []demoLoad{demoSchedLatency},
		},
	}
}

// runDemo runs the sessions of the demonstration in order and returns their reports. The telemetry of each session goes to endpoint when it is
// not empty, and to w otherwise (RFC-0017 §5 R8, R9). When check is not nil, it receives the goroutine count before each session and the
// count once the goroutines of its loads have ended. A session that fails does not stop the others; the errors are joined.
func runDemo(lang, endpoint string, w io.Writer, check func(session string, before, after int)) ([]*report.Report, error) {
	var reports []*report.Report
	var errs []error
	for _, sess := range demoSessions() {
		before := runtime.NumGoroutine()
		r, err := runDemoSession(sess, lang, endpoint, w)
		if r != nil {
			reports = append(reports, r)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", sess.name, err))
		}
		if check != nil {
			check(sess.name, before, settleGoroutines(before))
		}
	}
	return reports, errors.Join(errs...)
}

// settleGoroutines waits up to two seconds for the goroutine count to fall back to before, because a goroutine that has been released still
// takes a moment to end, and returns the count it reaches. It is a measurement of the end of the session, not a synchronization.
func settleGoroutines(before int) int {
	deadline := time.Now().Add(2 * time.Second)
	n := runtime.NumGoroutine()
	for n > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		n = runtime.NumGoroutine()
	}
	return n
}

// runDemoSession runs one session: it starts the loads of sess under the request span, waits the warm-up, runs the window with the recipe,
// then ends the loads and waits for them, and shuts the telemetry down. The mutex profile fraction and GOMAXPROCS are put back when it ends.
func runDemoSession(sess demoSession, lang, endpoint string, w io.Writer) (*report.Report, error) {
	tel, err := newTelemetry(endpoint, w)
	if err != nil {
		return nil, err
	}
	opts := []gopherscope.Option{
		gopherscope.WithLang(lang),
		gopherscope.WithObserver(otelscope.Observer(
			otelscope.WithTracerProvider(tel.tp), otelscope.WithMeterProvider(tel.mp), otelscope.WithLoggerProvider(tel.lp))),
	}
	if sess.thresholds != nil {
		opts = append(opts, gopherscope.WithThresholds(sess.thresholds))
	}
	s, err := gopherscope.New(opts...)
	if err != nil {
		return nil, errors.Join(err, tel.shutdown(context.Background()))
	}
	prevProcs := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(prevProcs)
	if sess.mutex {
		prev := runtime.SetMutexProfileFraction(1)
		defer runtime.SetMutexProfileFraction(prev)
	}
	ctx, span := otelscope.NewTracerProvider(tel.tp).Tracer("example").Start(context.Background(), "GET /demo/"+sess.name)
	var cancel context.CancelFunc
	if sess.loadsFor > 0 {
		ctx, cancel = context.WithTimeout(ctx, sess.warmup+sess.loadsFor)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	var wg sync.WaitGroup
	for _, load := range sess.loads {
		wg.Add(1)
		// The load is the goroutine itself, with no closure of this package around it: the detectors read the outermost frame of this package.
		go load(ctx, wg.Done)
	}
	time.Sleep(sess.warmup)
	r, runErr := s.Run(context.Background(), sess.recipe)
	cancel()
	wg.Wait()
	span.End()
	// The deadline keeps an endpoint that does not answer from holding the exit, as in runScenario.
	sctx, stop := context.WithTimeout(context.Background(), shutdownTimeout)
	defer stop()
	return r, errors.Join(runErr, tel.shutdown(sctx))
}
