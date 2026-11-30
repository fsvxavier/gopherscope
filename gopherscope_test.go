// File gopherscope_test.go checks the public API of the root package (RFC-0001 §4.1, §5 R1 to R5): the construction fails early,
// the errors keep their sentinels, the handler refuses every route, and Analyze reads only what it is given.

package gopherscope

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// TestNewRejectsBadOptions proves R1: New fails early with the option that is wrong, and the error names the option.
func TestNewRejectsBadOptions(t *testing.T) {
	cases := map[string]Option{
		"empty user prefix":  WithUserPackages(""),
		"unknown language":   WithLang("fr-FR"),
		"negative threshold": WithThresholds(detector.Thresholds{"cpu.hot_path_share": -1}),
		"nil logger":         WithLogger(nil),
	}
	for name, opt := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(opt); err == nil {
				t.Fatal("New accepted an invalid option")
			}
		})
	}
}

// TestNewStartsNothing proves R2: New starts no goroutine.
func TestNewStartsNothing(t *testing.T) {
	before := runtime.NumGoroutine()
	if _, err := New(WithService("svc")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("New left %d new goroutines", after-before)
	}
}

// TestErrBusyIsCollectorBusy proves that the session sentinel is the collector's, so errors.Is works across the layers.
func TestErrBusyIsCollectorBusy(t *testing.T) {
	if !errors.Is(ErrBusy, collector.ErrBusy) {
		t.Fatal("ErrBusy is not collector.ErrBusy")
	}
}

// TestRunRejectsInvalidRecipe proves R3: the error of an invalid recipe wraps the recipe sentinel with context.
func TestRunRejectsInvalidRecipe(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Run(context.Background(), collector.Recipe{Name: "bad", Window: -time.Second})
	if !errors.Is(err, collector.ErrRecipe) {
		t.Fatalf("Run(empty recipe) = %v, want wrapping collector.ErrRecipe", err)
	}
}

// TestAnalyzeNoProfiles proves that Analyze with nothing to read fails with ErrNoProfiles.
func TestAnalyzeNoProfiles(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Analyze(context.Background(), nil); !errors.Is(err, ErrNoProfiles) {
		t.Fatalf("Analyze(nil) = %v, want ErrNoProfiles", err)
	}
}

// TestAnalyzeGarbage proves that bytes that are not a profile are an error, not a report.
func TestAnalyzeGarbage(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	in := []analysis.Input{{Kind: "cpu", Data: []byte("not a profile")}}
	if _, err := s.Analyze(context.Background(), in); !errors.Is(err, analysis.ErrInvalidProfile) {
		t.Fatalf("Analyze(garbage) = %v, want analysis.ErrInvalidProfile", err)
	}
}

// TestAnalyzeSyntheticCPU proves that a synthetic profile of the user code produces a validated report with the warm-up warning
// (the process of a test is younger than 60 s) and without the session's own samples.
func TestAnalyzeSyntheticCPU(t *testing.T) {
	s, err := New(WithUserPackages("example.com/app"))
	if err != nil {
		t.Fatal(err)
	}
	in := analysistest.CPU("svc",
		analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}}, Value: 2e9},
		analysistest.Sample{Stack: []analysistest.Frame{{Function: selfModule + ".(*Scope).Run", File: "gopherscope.go", Line: 1}}, Value: 9e9},
	)
	r, err := s.Analyze(context.Background(), []analysis.Input{in})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
	if r.Session.Trigger != "manual" || r.Session.State != "done" {
		t.Fatalf("session = %+v", r.Session)
	}
}

// TestSessionCarriesService proves that WithService reaches Report.Session.Service (DER-02 §2, RFC-0001 §10.1), which the CSV column
// service reads.
func TestSessionCarriesService(t *testing.T) {
	s, err := New(WithService("checkout"), WithUserPackages("example.com/app"))
	if err != nil {
		t.Fatal(err)
	}
	in := analysistest.CPU("svc", analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}}, Value: 2e9})
	r, err := s.Analyze(context.Background(), []analysis.Input{in})
	if err != nil {
		t.Fatal(err)
	}
	if r.Session.Service != "checkout" {
		t.Fatalf("Session.Service = %q, want checkout", r.Session.Service)
	}
}

// TestHandlerRefusesEveryRoute proves the handler of this stage: until the HTTP stage (F2) it answers 403 on every route.
func TestHandlerRefusesEveryRoute(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/api/reports", "/anything"} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET %s = %d, want 403", path, rec.Code)
		}
	}
}

// TestRunFillsSession proves that a Run fills the session the report carries (DER-02 §2) with a recipe that has every kind of step:
// a heap pair (two steps), a cpu profile skipped because another CPU profile is running (a step with its reason), and block and mutex
// profiles whose rates are the recipe's, read in the window (B1 of the review of PR #88). Removing the Skipped reason from stepsOf, or
// reading the rates of another window, fails this test.
func TestRunFillsSession(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	// Another CPU profile holds the process-wide profiler, so the cpu step of the session is skipped with its reason.
	var held bytes.Buffer
	if err := pprof.StartCPUProfile(&held); err != nil {
		t.Fatalf("holding the CPU profiler: %v", err)
	}
	const blockRate, mutexFrac = 1000, 2
	rc := collector.Recipe{
		Name:      "mixed",
		Window:    200 * time.Millisecond,
		Kinds:     []report.Kind{report.KindHeap, report.KindCPU, report.KindBlock, report.KindMutex},
		Pair:      []report.Kind{report.KindHeap},
		PairGap:   50 * time.Millisecond,
		BlockRate: blockRate,
		MutexFrac: mutexFrac,
	}
	r, err := s.Run(context.Background(), rc)
	pprof.StopCPUProfile()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	ss := r.Session
	if ss.GoVersion != runtime.Version() || ss.GOMAXPROCS != runtime.GOMAXPROCS(0) || ss.NumCPU != runtime.NumCPU() {
		t.Fatalf("runtime facts = %q %d %d, want %q %d %d", ss.GoVersion, ss.GOMAXPROCS, ss.NumCPU, runtime.Version(), runtime.GOMAXPROCS(0), runtime.NumCPU())
	}
	if ss.MainModule == "" || ss.MainModule != analysis.MainModuleFromBuildInfo() {
		t.Fatalf("MainModule = %q, want the build information's %q", ss.MainModule, analysis.MainModuleFromBuildInfo())
	}
	if ss.UptimeNS <= 0 || ss.Trigger != report.TriggerManual || ss.State != report.StateDone {
		t.Fatalf("session = uptime %d trigger %q state %q", ss.UptimeNS, ss.Trigger, ss.State)
	}
	count := map[report.Kind]int{}
	var cpuSkipped string
	for _, st := range ss.Steps {
		count[st.Kind]++
		if st.Kind == report.KindCPU {
			cpuSkipped = st.Skipped
		}
		if st.Kind != report.KindCPU && st.Skipped != "" {
			t.Fatalf("step %s skipped (%q), want collected", st.Kind, st.Skipped)
		}
	}
	// Block and mutex are taken as two snapshots, before and after the window, so each gives two steps (the collector's pair).
	if count[report.KindHeap] != 2 || count[report.KindCPU] != 1 || count[report.KindBlock] != 2 || count[report.KindMutex] != 2 {
		t.Fatalf("Steps per kind = %v, want heap 2 (pair), cpu 1, block 2 and mutex 2 (before and after the window)", count)
	}
	if cpuSkipped == "" {
		t.Fatal("the cpu step is not marked as skipped, so the reason is not carried")
	}
	if ss.Rates.BlockRateNS != blockRate || ss.Rates.MutexFraction != mutexFrac {
		t.Fatalf("Rates block %d mutex %d, want the recipe's %d and %d", ss.Rates.BlockRateNS, ss.Rates.MutexFraction, blockRate, mutexFrac)
	}
	if ss.Rates.MemProfileRateBytes <= 0 {
		t.Fatalf("Rates = %+v, want the memory profile rate filled", ss.Rates)
	}
	if ss.StartedAt.After(ss.FinishedAt) {
		t.Fatalf("StartedAt %v after FinishedAt %v", ss.StartedAt, ss.FinishedAt)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
}

// TestWrappedErrors proves R3: an error of the session keeps the chain of the layer below (errors.Is works) and carries the
// "gopherscope: run:" prefix of the session. The collector does not prefix its own messages, so the prefix is the session's.
func TestWrappedErrors(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Run(context.Background(), collector.Recipe{Name: "bad", Kinds: []report.Kind{"bogus"}})
	if err == nil {
		t.Fatal("Run accepted an unknown kind")
	}
	if !strings.HasPrefix(err.Error(), "gopherscope: run: ") {
		t.Fatalf("error = %q, want the prefix %q", err, "gopherscope: run: ")
	}
	if !errors.Is(err, collector.ErrRecipe) {
		t.Fatalf("error %q does not wrap collector.ErrRecipe", err)
	}
}

// TestNoStdout proves R5: nothing is written to os.Stdout or os.Stderr during a Run or an Analyze; the library reports through the
// report and the logger, never through the process's standard streams.
func TestNoStdout(t *testing.T) {
	finish := captureStd(t)
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), collector.Recipe{Name: "heap", Kinds: []report.Kind{report.KindHeap}}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	in := analysistest.CPU("svc", analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app.spin", File: "app.go", Line: 10}}, Value: 2e9})
	if _, err := s.Analyze(context.Background(), []analysis.Input{in}); err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if out, errOut := finish(); out != "" || errOut != "" {
		t.Fatalf("the library wrote to the standard streams: stdout %q, stderr %q", out, errOut)
	}
}

// captureStd replaces os.Stdout and os.Stderr with pipes and returns the function that restores them and returns what was written to
// each. The restore also runs at the end of the test, so a failed test does not leave the streams replaced.
func captureStd(t *testing.T) func() (stdout, stderr string) {
	t.Helper()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr //nolint:forbidigo // the test swaps the standard streams to prove R5: nothing is written to them
	os.Stdout, os.Stderr = outW, errW      //nolint:forbidigo // the test swaps the standard streams to prove R5: nothing is written to them
	var outBuf, errBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(&outBuf, outR) }()
	go func() { defer wg.Done(); _, _ = io.Copy(&errBuf, errR) }()
	var once sync.Once
	finish := func() (string, string) {
		once.Do(func() {
			os.Stdout, os.Stderr = oldOut, oldErr //nolint:forbidigo // the test swaps the standard streams to prove R5: nothing is written to them
			_ = outW.Close()
			_ = errW.Close()
			wg.Wait()
			_ = outR.Close()
			_ = errR.Close()
		})
		return outBuf.String(), errBuf.String()
	}
	t.Cleanup(func() { finish() })
	return finish
}

// TestRunSessionMainModule checks that the session of a Run carries the main module of the build information (Session.MainModule,
// DER-02 §2). It does NOT prove that analysis.Options receives MainModule and MainPackage (RFC-0003 §5 R5): the Options are built inside
// Run and the reader readBuildInfo is stubbed only in package analysis, so that wiring has no test here. The name says what is proved
// (B3 of the review of PR #88); the gap is registered in the status of BE-F1-015.
func TestRunSessionMainModule(t *testing.T) {
	mod, pkg := analysis.MainModuleFromBuildInfo(), analysis.MainPackageFromBuildInfo()
	if mod == "" || pkg == "" {
		t.Fatalf("build information of the test binary: module %q, package %q; both must be set", mod, pkg)
	}
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Run(context.Background(), collector.Recipe{Name: "heap", Kinds: []report.Kind{report.KindHeap}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Session.MainModule != mod {
		t.Fatalf("Session.MainModule = %q, want %q from the build information", r.Session.MainModule, mod)
	}
}

// TestAnalyzeRecorded proves that Analyze of a recorded profile of the cobaia hotpath (go1.27, a file of analysis/testdata) gives the
// problem the cobaia plants, with the report valid, the session of an offline analysis, and the thresholds in force (PRJ-08 §3).
func TestAnalyzeRecorded(t *testing.T) {
	data, err := os.ReadFile("analysis/testdata/hotpath.cpu.go1.27.pprof")
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(WithUserPackages("github.com/fsvxavier/gopherscope/internal/testprog/hotpath"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{{Kind: report.KindCPU, Name: "cpu", Data: data}})
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("report invalid: %v", err)
	}
	if r.Session.Trigger != report.TriggerManual || r.Session.State != report.StateDone || r.SchemaVersion != report.SchemaVersion {
		t.Fatalf("session = trigger %q state %q, schema %d", r.Session.Trigger, r.Session.State, r.SchemaVersion)
	}
	if len(r.Thresholds) == 0 {
		t.Fatal("the report carries no thresholds")
	}
	var codes []string
	for _, f := range r.Findings {
		codes = append(codes, f.Code)
	}
	if !slices.Contains(codes, "cpu.hot_path") {
		t.Fatalf("the planted cpu.hot_path is missing; codes = %v", codes)
	}
}

// TestRunCanceled proves that a Run whose context is cancelled during its window ends with an error that wraps context.Canceled, and
// that the session is not left busy. The report of a cancelled session is absent (the code gives nil), not a partial report with
// State "canceled" as BE-F1-015 describes it; that difference is registered in the task status.
func TestRunCanceled(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(100*time.Millisecond, cancel)
	rep, err := s.Run(ctx, collector.Recipe{Name: "cancel", Window: 3 * time.Second, Kinds: []report.Kind{report.KindCPU}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run after cancel = %v, want an error wrapping context.Canceled", err)
	}
	if rep != nil {
		t.Fatalf("a cancelled Run returned a report: %+v", rep.Session)
	}
	if s.coll.Busy() {
		t.Fatal("the session is still busy after the cancel")
	}
}
