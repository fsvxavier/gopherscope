// File gopherscope_panic_test.go checks what a session does with a failure and with sensitive data (RFC-0012 §5 R5, R7, R9, §9 T5, T7):
// a panic in a detector does not end the process and leaves the mutex rate as it was; a panic on the analysis path becomes an error;
// the labels that are sensitive are masked in the report and in the raw profile that a download serves; a profile above the size
// limit is skipped with a warning.

package gopherscope

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/render/csv"
	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// panicDetector is a rule that always panics, to test the path of a broken rule.
type panicDetector struct{}

// Code implements detector.Detector.
func (panicDetector) Code() string { return "test.panic" }

// Needs implements detector.Detector.
func (panicDetector) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect implements detector.Detector: it panics.
func (panicDetector) Detect(context.Context, *analysis.Bundle, detector.Thresholds) ([]report.Finding, error) {
	panic("boom")
}

// TestRecoverPanic: a panic in the analysis path is an error of the call, and the process keeps running.
func TestRecoverPanic(t *testing.T) {
	err := func() (err error) {
		defer recoverPanic(&err)
		panic("render broke")
	}()
	if err == nil || !strings.Contains(err.Error(), "render broke") {
		t.Errorf("err = %v, want the panic as an error", err)
	}
}

// TestDetectorPanic (T7, R7): a rule that panics is listed as not evaluated with its reason, the session still ends, the mutex rate is the
// one there was before, the process lives, and the next session works.
func TestDetectorPanic(t *testing.T) {
	s, err := New(WithDetectors(panicDetector{}))
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := collector.Named("cpu-high")
	rc.Window = 200 * time.Millisecond

	before := runtime.SetMutexProfileFraction(-1)
	runtime.SetMutexProfileFraction(before)

	rep, err := s.Run(context.Background(), rc)
	if err != nil {
		t.Fatalf("Run: %v; a rule panic is a result of the rule, not an error of the session", err)
	}
	var seen bool
	for _, ne := range rep.NotEvaluated {
		if ne.Code == "test.panic" && strings.Contains(ne.Reason, "panic: boom") {
			seen = true
		}
	}
	if !seen {
		t.Errorf("not evaluated %+v does not name the panic of test.panic", rep.NotEvaluated)
	}
	if after := runtime.SetMutexProfileFraction(-1); after != before {
		t.Errorf("mutex fraction after the session %d, want the one before it %d", after, before)
	} else {
		runtime.SetMutexProfileFraction(after)
	}
	if _, err := s.Run(context.Background(), rc); err != nil {
		t.Errorf("the next session failed: %v", err)
	}
}

// spin burns CPU for a moment, so the labelled goroutine of TestMaskEverywhere shows in the profile. The sink keeps the loop from
// being optimized away.
var sink int

func spin() {
	x := 0
	for i := range 100000 {
		x += i
	}
	sink = x
}

// TestMaskEverywhere (T5, R5): a sensitive label in the profiles of a session is masked in the report and in the raw profile that a
// download serves; the original value appears in neither.
func TestMaskEverywhere(t *testing.T) {
	const secret = "secret-42"
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		pprof.Do(context.Background(), pprof.Labels("user_id", secret), func(context.Context) {
			for {
				select {
				case <-stop:
					return
				default:
					spin()
				}
			}
		})
	}()

	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := collector.Named("cpu-high")
	rc.Window = 500 * time.Millisecond
	rep, raws, err := s.session(context.Background(), rc, sessionMeta{trigger: report.TriggerManual})
	close(stop)
	<-done
	if err != nil {
		t.Fatalf("session: %v", err)
	}

	body, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte(secret)) {
		t.Errorf("the report carries the value of user_id")
	}

	// The HTML page of the report is one more output of the same report, so it must not carry the value either (T5, RFC-0010 §7).
	var page bytes.Buffer
	if err := html.Render(&page, rep, html.Options{Lang: "pt-BR"}); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page.Bytes(), []byte(secret)) {
		t.Errorf("the HTML page carries the value of user_id")
	}

	// The CSV is one more output of the report: the findings and the top tables carry no value either (RFC-0011 R2, T5).
	var file bytes.Buffer
	if err := csv.New().Export(context.Background(), &file, rep, report.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, ps := range rep.Profiles {
		if err := csv.WriteTop(&file, ps); err != nil {
			t.Fatal(err)
		}
	}
	if bytes.Contains(file.Bytes(), []byte(secret)) {
		t.Errorf("the CSV carries the value of user_id")
	}

	// The raw profile is gzip-compressed protobuf, and its string table holds the label values in plain text. The root package does not
	// import pprof/profile (ADR-0017), so the check reads the uncompressed bytes: the key is there, the value is not.
	for _, raw := range raws {
		if raw.Kind != report.KindCPU {
			continue
		}
		zr, err := gzip.NewReader(bytes.NewReader(raw.Data))
		if err != nil {
			t.Fatalf("the raw profile of a download is not gzip: %v", err)
		}
		plain, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(plain, []byte(secret)) {
			t.Fatalf("the raw profile carries the value of user_id")
		}
		if !bytes.Contains(plain, []byte("user_id")) {
			t.Fatalf("no user_id label reached the raw profile, so the mask was not tested")
		}
	}
}

// TestMaxProfileBytes (R9): a profile above WithMaxProfileBytes is not analysed; the report names it in its warnings, and the analysis
// does not fail.
func TestMaxProfileBytes(t *testing.T) {
	raw, err := os.ReadFile("analysis/testdata/heap.go1.27.pprof")
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(WithMaxProfileBytes(1024))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.Analyze(context.Background(), []analysis.Input{{Kind: report.KindHeap, Name: "heap", Data: raw}})
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	var named bool
	for _, w := range rep.Warnings {
		if strings.Contains(w, "max_profile_bytes") {
			named = true
		}
	}
	if !named {
		t.Errorf("warnings %v do not name the size limit", rep.Warnings)
	}
}

// TestMaskRaws (R5): a pprof profile that cannot be masked is dropped rather than kept with its labels; the execution trace and an empty
// profile are kept as they are; without masked keys nothing changes.
func TestMaskRaws(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	junk := []byte("not a profile")
	raws := []collector.Raw{
		{Kind: report.KindCPU, Data: junk},
		{Kind: report.KindTrace, Data: junk},
		{Kind: report.KindHeap},
	}
	s.maskRaws(raws)
	if raws[0].Data != nil {
		t.Errorf("a profile that cannot be masked was kept")
	}
	if string(raws[1].Data) != string(junk) {
		t.Errorf("the execution trace was changed")
	}
	if raws[2].Data != nil {
		t.Errorf("an empty profile gained data")
	}

	off, err := New(WithMaskedLabels())
	if err != nil {
		t.Fatal(err)
	}
	keep := []collector.Raw{{Kind: report.KindCPU, Data: junk}}
	off.maskRaws(keep)
	if string(keep[0].Data) != string(junk) {
		t.Errorf("with no masked keys the bytes changed")
	}
}
