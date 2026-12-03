// File main.go is the calibration tool of BE-F4-006 (ADR-0013, PRJ-11). For each threshold of a sample pair it runs the defective
// sample, its corrected version and the healthy reference live, and reads the evidence value the detector gives. Each session runs
// with the threshold under test set to 0, the bottom of its domain, so the detector reports every site it measures; the value of a
// site is then the measurement, and the default is judged against it.
//
// The verdict keeps the default when the defective sample's smallest value is at least 1,5 times the default and the corrected
// sample's and the reference's largest value is at least 1,5 times below it (ADR-0013 §4; BE-F4-006 Lacuna 1). A threshold that
// cannot meet that is a gap for PRJ-11, and is not tuned to fit.
//
// Usage: GOTOOLCHAIN=go1.26.0 go run ./tools/calibrate -out calibration.md. Each Go toolchain gets its own section (-append).

package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	_ "github.com/fsvxavier/gopherscope/detector/cpu"
	_ "github.com/fsvxavier/gopherscope/detector/mem"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/churn"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/gcpressure"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/jsonheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/logspam"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/reference"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/regexloop"
	"github.com/fsvxavier/gopherscope/report"
)

// window is the length of each live session (PRJ-08 §2).
const window = 2 * time.Second

// reps is how many sessions each side runs.
const reps = 3

// minMargin is the margin each side must keep (ADR-0013 §4; BE-F4-006 Lacuna 1).
const minMargin = 1.5

// target is one threshold to calibrate: the sample that must trigger it, the code it must produce, the threshold, and the kinds
// the sample is collected with.
type target struct {
	prog    string
	code    string
	thr     string
	metric  string // the Evidence.Metric that the threshold judges
	capture testprog.Capture
}

// targets is the set calibrated in this round: the cpu and mem rules with a sample pair (PRJ-08 §3). The other thresholds are
// listed in the report as not calibrated, with the reason.
// cpuCapture is the capture of the cpu samples: one live window of 2 s (PRJ-08 §2), as the cpu live tests take it.
var cpuCapture = testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: window}

// memCapture is the capture of the mem samples, as detector/mem takes it for its live tests: a heap pair and a cpu profile.
var memCapture = testprog.Capture{
	Kinds:   []report.Kind{report.KindCPU, report.KindHeap},
	Window:  1500 * time.Millisecond,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

var targets = []target{
	{"hotpath", "cpu.hot_path", "cpu.hot_flat_share", "flat_share", cpuCapture},
	{"jsonheavy", "cpu.serialization", "cpu.serialization_share", "share", cpuCapture},
	{"regexloop", "cpu.regex_compile", "cpu.regex_share", "share", cpuCapture},
	{"logspam", "cpu.logging", "cpu.logging_share", "share", cpuCapture},
	{"gcpressure", "cpu.gc_pressure", "cpu.gc_share", "gc_share", cpuCapture},
	{"churn", "mem.alloc_churn", "mem.churn_share", "alloc_share", memCapture},
}

// calTB is the testing.TB that testprog.Collect needs outside a test. Collect calls only Helper and Fatalf; any other method of
// testing.TB panics, because the tool does not use it.
type calTB struct{ testing.TB }

// Helper does nothing: the tool has no test stack to mark.
func (calTB) Helper() {}

// Fatalf panics with the message; collect turns the panic into an error.
func (calTB) Fatalf(format string, args ...any) { panic(fmt.Sprintf(format, args...)) }

// measurement is a value of evidence and whether any was found.
type measurement struct {
	value float64
	found bool
}

// larger returns the measurement with the larger value, keeping the found one when only one has a value.
func larger(a measurement, v float64) measurement {
	if !a.found || v > a.value {
		return measurement{value: v, found: true}
	}
	return a
}

// run runs the program live once at threshold 0 and returns two values: the largest evidence value at the marked line (atLine),
// and the largest evidence value over every site of the code (maxAll). A finding of the code at another place counts only for
// maxAll.
func run(p testprog.Program, fixed bool, t target, line int) (atLine, maxAll measurement, err error) {
	in, err := collect(p, fixed, t.capture)
	if err != nil {
		return atLine, maxAll, err
	}
	th := detector.DefaultThresholds()
	th[t.thr] = 0
	b, err := analysis.Load(in, analysis.Meta{GoVersion: runtime.Version(), Uptime: time.Hour, Window: window},
		analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		return atLine, maxAll, err
	}
	fs, _, err := detector.Run(context.Background(), detector.Default(), b, th)
	if err != nil {
		return atLine, maxAll, err
	}
	for _, f := range fs {
		if f.Code != t.code {
			continue
		}
		// A process-level finding (the gc rule) has no location; it is the sample's finding, so it counts at the marked line too.
		atMark := (f.Location.Line == line && strings.HasSuffix(f.Location.File, p.Source)) || (f.Location.File == "" && f.Location.Line == 0)
		for _, e := range f.Evidence {
			if verboseRun {
				fmt.Fprintf(os.Stderr, "  [%s fixed=%v] %s:%d metric=%s value=%.6g threshold=%.6g\n", t.code, fixed, f.Location.File, f.Location.Line, e.Metric, e.Value, e.Threshold)
			}
			if e.Threshold != 0 || e.Metric != t.metric {
				continue
			}
			maxAll = larger(maxAll, e.Value)
			if atMark {
				atLine = larger(atLine, e.Value)
			}
		}
	}
	return atLine, maxAll, nil
}

// verboseRun makes run print each evidence of the measured code to stderr (the -v flag).
var verboseRun bool

// collect runs the program live for one window and returns its inputs. A failure of the harness panics inside Collect; it comes
// back here as an error.
func collect(p testprog.Program, fixed bool, c testprog.Capture) (in []analysis.Input, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("harness: %v", r)
		}
	}()
	return testprog.Collect(calTB{}, p, fixed, c), nil
}

// row is one line of the calibration table.
type row struct {
	t       target
	cur     float64     // the default in use
	def     measurement // smallest value of the defective sample at its marked line, over the reps
	defOK   bool        // the marked line fired in every rep
	ref     float64     // largest value of the corrected sample and of the reference, over the reps (0 when none fired)
	prop    float64     // proposed default, 0 when the default is kept
	verdict string
}

// calibrate measures one target: reps sessions of the defective sample at its marked line, and reps of the corrected sample and
// of the reference, keeping the largest value of each.
func calibrate(t target) (row, error) {
	p, ok := testprog.Get(t.prog)
	if !ok {
		return row{}, fmt.Errorf("cobaia %s não registrado", t.prog)
	}
	marks, err := testprog.Expectations(p.Source)
	if err != nil {
		return row{}, err
	}
	line := 0
	for _, m := range marks {
		if m.Code == t.code {
			line = m.Line
		}
	}
	if line == 0 {
		return row{}, fmt.Errorf("cobaia %s sem marcação de %s", t.prog, t.code)
	}
	r := row{t: t, cur: detector.DefaultThresholds()[t.thr], defOK: true}
	r.def.value = math.Inf(1)
	for i := 0; i < reps; i++ {
		atLine, _, err := run(p, false, t, line)
		if err != nil {
			return row{}, err
		}
		if !atLine.found {
			r.defOK = false
			continue
		}
		if atLine.value < r.def.value {
			r.def = measurement{value: atLine.value, found: true}
		}
	}
	ref, _ := testprog.Get("reference")
	for _, side := range []struct {
		p     testprog.Program
		fixed bool
	}{{p, true}, {ref, false}} {
		for i := 0; i < reps; i++ {
			_, maxAll, err := run(side.p, side.fixed, t, 0)
			if err != nil {
				return row{}, err
			}
			if maxAll.found && maxAll.value > r.ref {
				r.ref = maxAll.value
			}
		}
	}
	r.judge()
	return r, nil
}

// judge sets the verdict of the row. The default is kept when both margins hold. Otherwise the proposal is the geometric mean of the
// two groups, rounded to two significant figures, and it is taken only when the rounded value keeps both margins; if not, the
// threshold is a gap for PRJ-11.
func (r *row) judge() {
	if !r.defOK {
		r.verdict = "lacuna: o trecho marcado não disparou em todas as sessões"
		return
	}
	ml := r.def.value / r.cur
	mr := math.Inf(1)
	if r.ref > 0 {
		mr = r.cur / r.ref
	}
	if ml >= minMargin && mr >= minMargin {
		r.verdict = fmt.Sprintf("confirmado (margens %.2f e %s)", ml, fmtMargin(mr))
		return
	}
	if r.ref <= 0 || r.def.value <= r.ref {
		r.verdict = "lacuna PRJ-11: os dois grupos não se separam"
		return
	}
	p := round2(math.Sqrt(r.def.value * r.ref))
	if r.def.value/p >= minMargin && p/r.ref >= minMargin {
		r.prop = p
		r.verdict = fmt.Sprintf("revisar: %g → %g", r.cur, p)
		return
	}
	r.verdict = "lacuna PRJ-11: nenhum padrão dá 1,5 de margem dos dois lados"
}

// round2 rounds v to two significant figures, so the proposed default is a readable number.
func round2(v float64) float64 {
	if v == 0 {
		return 0
	}
	d := math.Pow(10, math.Floor(math.Log10(math.Abs(v)))-1)
	return math.Round(v/d) * d
}

// fmtMargin prints a margin, or "∞" when the other group has no value above zero.
func fmtMargin(m float64) string {
	if math.IsInf(m, 1) {
		return "∞"
	}
	return fmt.Sprintf("%.2f", m)
}

// write appends one section to the report: the Go toolchain, the table of the rows, and the note on the synthetic reference.
func write(path string, appendMode bool, rows []row) error {
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendMode {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n## Go %s (%s/%s), %d CPUs\n\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	fmt.Fprintf(&b, "Sessões de %v, %d por lado, sem -race. Os valores são a evidência medida com o limiar em teste levado a 0.\n\n", window, reps)
	b.WriteString("| Limiar | Padrão | Cobaia (código) | Menor medido no trecho marcado | Margem | Maior medido na versão corrigida ou na referência | Margem | Proposto | Veredito |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|\n")
	for _, r := range rows {
		ml := r.def.value / r.cur
		mr := math.Inf(1)
		if r.ref > 0 {
			mr = r.cur / r.ref
		}
		prop := "—"
		if r.prop != 0 {
			prop = fmt.Sprintf("%g", r.prop)
		}
		fmt.Fprintf(&b, "| %s | %g | %s (%s) | %.4g | %.2f | %.4g | %s | %s | %s |\n",
			r.t.thr, r.cur, r.t.prog, r.t.code, r.def.value, ml, r.ref, fmtMargin(mr), prop, r.verdict)
	}
	b.WriteString("\nServiço sintético: a referência não representa todo serviço real (PRJ-11). Ajuste de limiar por serviço usa `WithThresholds`.\n")
	_, err = f.WriteString(b.String())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// main calibrates the targets and writes the section of the report.
func main() {
	out := flag.String("out", "calibration.md", "arquivo do relatório")
	app := flag.Bool("append", false, "acrescenta uma seção ao relatório em vez de sobrescrevê-lo")
	only := flag.String("only", "", "calibra só o limiar com este nome")
	verbose := flag.Bool("v", false, "mostra cada evidência do código medido (para escolher a métrica do limiar)")
	flag.Parse()
	verboseRun = *verbose
	var rows []row
	for _, t := range targets {
		if *only != "" && t.thr != *only {
			continue
		}
		r, err := calibrate(t)
		if err != nil {
			fmt.Fprintf(os.Stderr, "calibrate %s: %v\n", t.thr, err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "%s: def=%.4g ref=%.4g padrão=%g → %s\n", t.thr, r.def.value, r.ref, r.cur, r.verdict)
		rows = append(rows, r)
	}
	if err := write(*out, *app, rows); err != nil {
		fmt.Fprintf(os.Stderr, "escrever %s: %v\n", *out, err)
		os.Exit(1)
	}
}
