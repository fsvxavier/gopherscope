// File harness.go runs a sample program under runtime/pprof, collects its profiles and reads recorded ones back for the analysis
// (PRJ-08 §2, §3; RFC-0003 §5 R7; ADR-0012 §4). It collects directly with runtime/pprof, not with the collector package.

package testprog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// maxWindow is the longest window of a live collection, so that a test stays under its -timeout 30s (PRJ-08 §2).
const maxWindow = 2 * time.Second

// Program is a sample with a planted defect. Run runs the defective version and Fixed the corrected one; each returns when its
// context ends. Source is the repository path of the file that holds the markers, as Expectations reads it.
type Program struct {
	Name   string
	Run    func(ctx context.Context)
	Fixed  func(ctx context.Context)
	Source string
	// Procs is the GOMAXPROCS that a trace is taken with. It is set before the trace starts, because the trace records it at its start
	// (RFC-0008 §10.1, 2026-11-27); 0 keeps the value in use.
	Procs int
}

// registry holds the programs by name. Register fills it in init, before any test runs.
var registry = map[string]Program{}

// Register adds p to the registry. It panics when the name is empty or already taken, so that a second sample cannot hide the first.
func Register(p Program) {
	if p.Name == "" {
		panic("testprog: programa sem nome")
	}
	if _, dup := registry[p.Name]; dup {
		panic("testprog: programa repetido: " + p.Name)
	}
	registry[p.Name] = p
}

// Get returns the program registered under name, and false when there is none.
func Get(name string) (Program, bool) {
	p, ok := registry[name]
	return p, ok
}

// Capture says what Collect takes from a run. Kinds lists the profile kinds. Window is how long the program runs and must be above 0
// and at most 2 s. With Pair, each instant kind (not cpu) is taken twice: once PairGap after the start and once at the end of the
// window, so PairGap must be between 0 and Window. The cpu profile covers the whole window and can come with a pair; it is never
// doubled (RFC-0005 §10.1, 2026-11-26).
type Capture struct {
	Kinds   []report.Kind
	Window  time.Duration
	Pair    bool
	PairGap time.Duration
}

// supported lists the kinds that Collect takes. trace and the other kinds are left out, because no sample needs them yet.
func supported(k report.Kind) bool {
	switch k {
	case report.KindCPU, report.KindHeap, report.KindAllocs, report.KindGoroutine, report.KindGoroutineLeak,
		report.KindBlock, report.KindMutex, report.KindThreadCreate:
		return true
	}
	return false
}

// collectGrace is how long Collect waits for the program to return after its window ends. A program that ignores its context
// fails the test after this grace (see Collect).
const collectGrace = 2 * time.Second

// Collect runs the defective version of p, or the corrected one when fixed is true, for c.Window, and returns one analysis.Input per
// kind: the snapshots first (the first portraits when Pair is set, then the last ones), then the cpu profile. It fails the test when the
// window is out of range, when a kind is not supported, or when the program is still running
// collectGrace after its window (it ignored its context). The block and mutex rates it sets are put back by the goroutine that runs the
// program, once that program returns, so they are never restored while the program still runs, also when the test fails (RFC-0003 §5 R7).
// The cpu profile is stopped by Collect itself. Collect changes the global profiling rates of the runtime, so it is not safe with
// t.Parallel: two tests that collect block or mutex profiles at the same time disturb each other.
func Collect(t testing.TB, p Program, fixed bool, c Capture) []analysis.Input {
	t.Helper()
	if c.Window <= 0 || c.Window > maxWindow {
		t.Fatalf("janela de %v fora do limite de 0 a %v (PRJ-08 §2)", c.Window, maxWindow)
	}
	if c.Pair && (c.PairGap <= 0 || c.PairGap >= c.Window) {
		t.Fatalf("PairGap %v tem de ficar entre 0 e a janela %v", c.PairGap, c.Window)
	}
	run := p.Run
	if fixed {
		run = p.Fixed
	}
	if run == nil {
		t.Fatalf("programa %s sem a versão pedida", p.Name)
	}
	cpu := false
	for _, k := range c.Kinds {
		if !supported(k) {
			t.Fatalf("tipo %q não é coletado pelo harness", k)
		}
		if k == report.KindCPU {
			cpu = true
		}
	}
	// The rates are set only after every kind is checked, so that a failed check leaves nothing changed.
	var restores []func()
	for _, k := range c.Kinds {
		switch k {
		case report.KindBlock:
			runtime.SetBlockProfileRate(1)
			restores = append(restores, func() { runtime.SetBlockProfileRate(0) }) // shortcut: SetBlockProfileRate has no getter, so the rate goes back to 0, its default.
		case report.KindMutex:
			old := runtime.SetMutexProfileFraction(1)
			restores = append(restores, func() { runtime.SetMutexProfileFraction(old) })
		}
	}
	undo := func() {
		for i := len(restores) - 1; i >= 0; i-- {
			restores[i]()
		}
	}

	var cpuBuf bytes.Buffer
	cpuOn := false
	defer func() {
		if cpuOn {
			pprof.StopCPUProfile()
		}
	}()
	if cpu {
		if err := pprof.StartCPUProfile(&cpuBuf); err != nil {
			undo()
			t.Fatalf("StartCPUProfile: %v", err)
		}
		cpuOn = true
	}

	// The program runs from Background, not from the labelled context of the harness, so its samples carry no gopherscope label (RFC-0003 §5 R7).
	ctx, cancel := context.WithTimeout(context.Background(), c.Window)
	defer cancel()
	done := make(chan struct{})
	go func() {
		// The rates go back here, after the program has returned, and before done is closed, so that Collect returns with them restored.
		defer close(done)
		defer undo()
		run(ctx)
	}()

	var out []analysis.Input
	pprof.Do(context.Background(), pprof.Labels("gopherscope", "1"), func(context.Context) {
		if c.Pair {
			time.Sleep(c.PairGap)
			out = append(out, snapshots(t, p.Name, c.Kinds, c.Window)...)
		}
		<-ctx.Done()
		select {
		case <-done:
		case <-time.After(collectGrace):
			t.Fatalf("programa %s ignorou o contexto: ainda roda %v depois da janela", p.Name, collectGrace)
		}
		out = append(out, snapshots(t, p.Name, c.Kinds, c.Window)...)
	})
	if cpuOn {
		pprof.StopCPUProfile()
		cpuOn = false
	}
	if cpu {
		out = append(out, analysis.Input{Kind: report.KindCPU, Name: p.Name, Data: cpuBuf.Bytes(), TakenAt: time.Now(), Duration: c.Window})
	}
	return out
}

// snapshots takes the instant profiles of kinds, skipping cpu, which is taken by Collect itself.
// A snapshot is Pair's first portrait when it runs before the end of the window, and the last one otherwise.
func snapshots(t testing.TB, name string, kinds []report.Kind, window time.Duration) []analysis.Input {
	t.Helper()
	var out []analysis.Input
	for _, k := range kinds {
		if k == report.KindCPU {
			continue
		}
		// The goroutineleak profile exists on Go 1.27, and on 1.26 only with GOEXPERIMENT=goroutineleakprofile (ADR-0008 §5): without it
		// there is no snapshot, and the caller gets none.
		if k == report.KindGoroutineLeak && pprof.Lookup(string(k)) == nil {
			continue
		}
		if k == report.KindHeap || k == report.KindAllocs {
			// The heap profile reports the state at the last completed GC; a collection makes the in-use figure current.
			// It does not change runtime.MemProfileRate (ADR-0006).
			runtime.GC()
		}
		var buf bytes.Buffer
		if err := pprof.Lookup(string(k)).WriteTo(&buf, 0); err != nil {
			t.Fatalf("perfil %s: %v", k, err)
		}
		in := analysis.Input{Kind: k, Name: name, Data: buf.Bytes(), TakenAt: time.Now(), Duration: window}
		if k == report.KindGoroutine {
			// The debug=2 dump of the same instant, which Bundle.Dump reads (RFC-0006 §3); the rules of the goroutine kind need it.
			var dump bytes.Buffer
			if err := pprof.Lookup(string(k)).WriteTo(&dump, 2); err != nil {
				t.Fatalf("perfil %s (dump): %v", k, err)
			}
			in.Text = dump.Bytes()
		}
		out = append(out, in)
	}
	return out
}

// LoadRecorded returns the recorded profile <prog>.<kind>.<goVersion>.pprof, for example hotpath.cpu.go1.27.pprof, from the testdata
// directories of the module (PRJ-08 §3). goVersion is the go1.X form, as runtime.Version gives it without the patch number. The test
// fails when there is no such file or more than one: run make record first.
func LoadRecorded(t testing.TB, prog string, kind report.Kind, goVersion string) analysis.Input {
	t.Helper()
	name := fmt.Sprintf("%s.%s.%s.pprof", prog, kind, goVersion)
	found, err := recordedFiles(name)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("%s: %d arquivos em testdata; quer 1 (rode make record)", name, len(found))
	}
	data, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	return analysis.Input{Kind: kind, Name: name, Data: data}
}

// recordedIdx is the index of the recorded files: the paths under every testdata directory of the module, by file name. It is built once
// per test binary, because a walk of the whole module from each call made the allocation tests slow on a large checkout.
var recordedIdx struct {
	once  sync.Once
	files map[string][]string
	err   error
}

// recordedFiles returns the paths of the recorded files called name under the testdata directories of the module.
func recordedFiles(name string) ([]string, error) {
	recordedIdx.once.Do(func() {
		root, err := moduleRoot()
		if err != nil {
			recordedIdx.err = err
			return
		}
		recordedIdx.files = map[string][]string{}
		recordedIdx.err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				// Hidden directories (.git, .claude, .github) hold no packages; skipping them keeps the walk short.
				if path != root && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Base(filepath.Dir(path)) == "testdata" {
				recordedIdx.files[d.Name()] = append(recordedIdx.files[d.Name()], path)
			}
			return nil
		})
	})
	return recordedIdx.files[name], recordedIdx.err
}

// moduleRoot returns the nearest directory above the working directory that holds go.mod. Tests run in their package
// directory and make record runs at the root, so both find the same root.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("testprog: go.mod não encontrado acima do diretório atual")
		}
		dir = parent
	}
}
