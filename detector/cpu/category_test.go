// File category_test.go checks the category rules cpu.serialization, cpu.regex_compile and cpu.logging (RFC-0004 §5 R2, R3, R5, R7) on
// synthetic profiles: the three cases of PRJ-08 §3 for each rule, the reflect split, the warm-up of R3, the order of R7 and the
// text of each code.

package cpu

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// catBundle loads samples as the cpu profile of a session of window W and the given uptime. The main module is example.com/svc, and
// the package app is user code too, so that the plan's names app/api.Render and app/h.Handle are user frames (origin.go, R2).
func catBundle(t testing.TB, uptime time.Duration, samples ...analysistest.Sample) *analysis.Bundle {
	t.Helper()
	meta := analysis.Meta{GoVersion: "go1.27", Uptime: uptime, Window: window}
	in := analysistest.CPU("test", samples...)
	b, err := analysis.Load([]analysis.Input{in}, meta, analysis.Options{MainModule: "example.com/svc", UserPackages: []string{"app"}})
	if err != nil {
		t.Fatalf("analysis.Load: %v", err)
	}
	return b
}

// hourBundle is catBundle for a process that is not in warm-up.
func hourBundle(t testing.TB, samples ...analysistest.Sample) *analysis.Bundle {
	t.Helper()
	return catBundle(t, time.Hour, samples...)
}

// runCat applies the category rule c to b with the default thresholds and fails the test on an error.
func runCat(t testing.TB, c category, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, err := categoryRule{c}.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("%s: Detect: %v", c.code, err)
	}
	return fs
}

// other is the rest of a 10 s profile: a stdlib sample with no user frame, so it charges no site of any rule.
func other(value int64) analysistest.Sample {
	return smp(value, analysistest.Frame{Function: "sort.Ints", File: "sort.go", Line: 1})
}

// serialStack is one sample of value ns in encoding/json under the user function app/api.Render (line 4), with the reflect frame
// on the leaf when withReflect is true.
func serialStack(value int64, withReflect bool) analysistest.Sample {
	if withReflect {
		return smp(value, fr("reflect.Value.Field", 1), fr("encoding/json.(*encodeState).reflectValue", 2),
			fr("encoding/json.Marshal", 3), fr("app/api.Render", 4))
	}
	return smp(value, fr("encoding/json.Marshal", 3), fr("app/api.Render", 4))
}

// TestSerializationFires is R2: 20 % of T in encoding/json under app/api.Render gives cpu.serialization at that site, with the share
// and the reflect share as evidence.
func TestSerializationFires(t *testing.T) {
	fs := runCat(t, serialization, hourBundle(t, serialStack(2e9, true), other(8e9)))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	f := fs[0]
	if f.Code != "cpu.serialization" || f.Location.Function != "app/api.Render" || f.Location.Line != 4 {
		t.Fatalf("finding em %s:%d code %s; quer app/api.Render:4 cpu.serialization", f.Location.Function, f.Location.Line, f.Code)
	}
	if len(f.Evidence) != 2 || f.Evidence[0].Metric != "share" || f.Evidence[0].Threshold != 0.15 || f.Evidence[1].Metric != "reflect_share" {
		t.Fatalf("evidence = %+v; quer share (limiar 0.15) e reflect_share", f.Evidence)
	}
	if math.Abs(f.Evidence[0].Value-0.20) > 1e-9 {
		t.Fatalf("share = %v; quer 0.20", f.Evidence[0].Value)
	}
}

// TestSerializationNotFires: 14 % of T is below the 15 % threshold, so no finding.
func TestSerializationNotFires(t *testing.T) {
	if fs := runCat(t, serialization, hourBundle(t, serialStack(1.4e9, true), other(8.6e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com 14%%", fs)
	}
}

// TestSerializationExact: 15.0 % of T is the threshold itself, and the rule compares with >, so no finding.
func TestSerializationExact(t *testing.T) {
	if fs := runCat(t, serialization, hourBundle(t, serialStack(1.5e9, true), other(8.5e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com 15%%", fs)
	}
}

// TestReflectSplit: 20 % of T is serialization, and 8 % of T of it has reflect on the stack, so reflect_share is 0.08.
func TestReflectSplit(t *testing.T) {
	fs := runCat(t, serialization, hourBundle(t, serialStack(8e8, true), serialStack(1.2e9, false), other(8e9)))
	if len(fs) != 1 || len(fs[0].Evidence) != 2 {
		t.Fatalf("findings = %+v; quer 1 com 2 evidências", fs)
	}
	if got := fs[0].Evidence[1].Value; math.Abs(got-0.08) > 1e-9 {
		t.Fatalf("reflect_share = %v; quer 0.08", got)
	}
}

// TestSerializationStdlibOnly: serialization with no user frame has no site to charge, so it gives no finding.
func TestSerializationStdlibOnly(t *testing.T) {
	if fs := runCat(t, serialization, hourBundle(t, stdJSON(9e9), other(1e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum sem quadro do usuário", fs)
	}
}

// TestRegexFires is R3: 3 % of T in regexp.MustCompile called from app/h.Handle gives cpu.regex_compile with high confidence.
func TestRegexFires(t *testing.T) {
	regex := smp(3e8, fr("regexp/syntax.Parse", 1), fr("regexp.compile", 2), fr("regexp.MustCompile", 3), fr("app/h.Handle", 4))
	fs := runCat(t, regexCompile, hourBundle(t, regex, other(9.7e9)))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v; quer 1", fs)
	}
	if fs[0].Code != "cpu.regex_compile" || fs[0].Location.Function != "app/h.Handle" || fs[0].Confidence != report.ConfidenceHigh {
		t.Fatalf("finding = %+v; quer cpu.regex_compile em app/h.Handle com confiança high", fs[0])
	}
}

// TestRegexNotFires: 1.9 % of T is below the 2 % threshold.
func TestRegexNotFires(t *testing.T) {
	regex := smp(1.9e8, fr("regexp.MustCompile", 3), fr("app/h.Handle", 4))
	if fs := runCat(t, regexCompile, hourBundle(t, regex, other(9.81e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com 1,9%%", fs)
	}
}

// TestRegexExact: 2.0 % of T is the threshold, and the rule compares with >, so no finding.
func TestRegexExact(t *testing.T) {
	regex := smp(2e8, fr("regexp.MustCompile", 3), fr("app/h.Handle", 4))
	if fs := runCat(t, regexCompile, hourBundle(t, regex, other(9.8e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com 2,0%%", fs)
	}
}

// TestRegexWarmup is R3 with R11: the same 3 % in a process that is in warm-up still fires, with confidence low, because compiling
// at start-up is correct (PRJ-04 §6 regra 4).
func TestRegexWarmup(t *testing.T) {
	regex := smp(3e8, fr("regexp.MustCompile", 3), fr("app/h.Handle", 4))
	b := catBundle(t, 10*time.Second, regex, other(9.7e9))
	if !b.Warmup() {
		t.Fatal("Bundle.Warmup() = false com uptime de 10 s; quer true")
	}
	fs := runCat(t, regexCompile, b)
	if len(fs) != 1 || fs[0].Confidence != report.ConfidenceLow || fs[0].Subtype != "warmup" {
		t.Fatalf("findings = %+v; quer 1 com confiança low e subtipo warmup", fs)
	}
}

// TestLoggingFires is R5: 12 % of T in log/slog under app/svc.Do gives cpu.logging with medium confidence.
func TestLoggingFires(t *testing.T) {
	logSample := smp(1.2e9, fr("log/slog.(*Logger).log", 1), fr("app/svc.Do", 2))
	fs := runCat(t, logging, hourBundle(t, logSample, other(8.8e9)))
	if len(fs) != 1 || fs[0].Code != "cpu.logging" || fs[0].Confidence != report.ConfidenceMedium || fs[0].Location.Function != "app/svc.Do" {
		t.Fatalf("findings = %+v; quer 1 cpu.logging em app/svc.Do com confiança medium", fs)
	}
}

// TestLoggingExact: 10.0 % of T is the threshold, so no finding.
func TestLoggingExact(t *testing.T) {
	logSample := smp(1e9, fr("log/slog.(*Logger).log", 1), fr("app/svc.Do", 2))
	if fs := runCat(t, logging, hourBundle(t, logSample, other(9e9))); len(fs) != 0 {
		t.Fatalf("findings = %+v; quer nenhum com 10%%", fs)
	}
}

// TestSprintfOutsideLog is R5: fmt.Sprintf alone is not logging, but the same call under a logger library (zap here) is.
func TestSprintfOutsideLog(t *testing.T) {
	plain := smp(1.2e9, fr("fmt.Sprintf", 1), fr("app/svc.Do", 2))
	if fs := runCat(t, logging, hourBundle(t, plain, other(8.8e9))); len(fs) != 0 {
		t.Fatalf("fmt.Sprintf fora de pacote de log virou logging: %+v", fs)
	}
	viaZap := smp(1.2e9, fr("fmt.Sprintf", 1), fr("go.uber.org/zap.(*SugaredLogger).log", 2), fr("app/svc.Do", 3))
	if fs := runCat(t, logging, hourBundle(t, viaZap, other(8.8e9))); len(fs) != 1 {
		t.Fatalf("fmt.Sprintf sob zap = %+v; quer cpu.logging", fs)
	}
}

// TestNoDoubleCount is R7: 35 % of T is memmove under encoding/json under app/api.Render. Without R7, cpu.hot_path would report the
// data-structure share at Render (35 % > 30 %); with R7 the serialization samples are charged and cpu.hot_path gives nothing. The
// same holds when cpu.hot_path runs alone, because R7 is a property of the profile, not of the rules given to Run.
func TestNoDoubleCount(t *testing.T) {
	mem := smp(3.5e9, analysistest.Frame{Function: "runtime.memmove", File: "memmove.s", Line: 1},
		fr("encoding/json.Marshal", 3), fr("app/api.Render", 4))
	b := hourBundle(t, mem, other(6.5e9))
	if fs := runCat(t, serialization, b); len(fs) != 1 {
		t.Fatalf("serialization = %+v; quer 1 em app/api.Render", fs)
	}
	if fs := run(t, hotPath{}, b); len(fs) != 0 {
		t.Fatalf("cpu.hot_path com amostras de serialização = %+v; quer nenhum (R7)", fs)
	}
	all := []detector.Detector{hotPath{}, categoryRule{serialization}}
	fs, _, err := detector.Run(context.Background(), all, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Code == "cpu.hot_path" {
			t.Fatalf("Run: cpu.hot_path = %+v; quer nenhum", f)
		}
	}
}

// TestOrder is R7 (RFC-0004 §5 R7): the rules that charge samples run in this order before cpu.hot_path.
func TestOrder(t *testing.T) {
	got := fmt.Sprint(Order())
	want := "[cpu.regex_compile cpu.serialization cpu.logging cpu.gc_pressure cpu.busy_loop cpu.hot_path]"
	if got != want {
		t.Fatalf("Order() = %s; quer %s", got, want)
	}
}

// TestOrderIndependent: Run gives the same findings whatever the order of the rules it is given, because each rule computes the
// samples that the rules before it charge (RFC-0004 §5 R7).
func TestOrderIndependent(t *testing.T) {
	b := hourBundle(t, serialStack(2e9, true), smp(9.5e9-2e9, fr("main.spin", 10), fr("main.worker", 4)))
	forward := []detector.Detector{categoryRule{regexCompile}, categoryRule{serialization}, categoryRule{logging}, busyLoop{}, hotPath{}}
	reverse := []detector.Detector{hotPath{}, busyLoop{}, categoryRule{logging}, categoryRule{serialization}, categoryRule{regexCompile}}
	a, _, errA := detector.Run(context.Background(), forward, b, detector.DefaultThresholds())
	c, _, errC := detector.Run(context.Background(), reverse, b, detector.DefaultThresholds())
	if errA != nil || errC != nil {
		t.Fatalf("Run: %v, %v", errA, errC)
	}
	if key(a) != key(c) {
		t.Fatalf("ordem direta = %s; invertida = %s", key(a), key(c))
	}
}

// key summarizes findings by code and site, in the order given.
func key(fs []report.Finding) string {
	var parts []string
	for _, f := range fs {
		parts = append(parts, fmt.Sprintf("%s@%s:%d", f.Code, f.Location.Function, f.Location.Line))
	}
	return strings.Join(parts, ",")
}

// TestCategoryIdle: a category rule on a profile below cpu.min_cpu_total is not evaluable, with the same reason as the other rules.
func TestCategoryIdle(t *testing.T) {
	b := hourBundle(t, serialStack(5e8, true))
	_, err := categoryRule{serialization}.Detect(context.Background(), b, detector.DefaultThresholds())
	if err == nil || err.Error() != "idle: cpu total 500ms below 1s" {
		t.Fatalf("erro = %v; quer not-evaluable com o motivo idle", err)
	}
}

// TestYAMLOutOfCatalog documents the shortcut of the serialization catalog: gopkg.in/yaml.v3 is not matched, because pkgOf cuts the
// name at the first dot of its last element (detector/symbols.go).
func TestYAMLOutOfCatalog(t *testing.T) {
	s := analysis.StackSample{Stack: []analysis.Frame{{Function: "gopkg.in/yaml.v3.Marshal"}}}
	if detector.Symbols("serialization").Matcher("go1.27")(s) {
		t.Fatal("gopkg.in/yaml.v3.Marshal casou o catálogo serialization; o atalho diz que não casa")
	}
}

// TestCategoryText renders each category finding in both languages: the title carries the percentage of the evidence, and the
// runbook is the guide of the code (RFC-0015 §9 T1).
func TestCategoryText(t *testing.T) {
	ser := runCat(t, serialization, hourBundle(t, serialStack(2e9, true), other(8e9)))
	rx := runCat(t, regexCompile, hourBundle(t, smp(3e8, fr("regexp.MustCompile", 3), fr("app/h.Handle", 4)), other(9.7e9)))
	lg := runCat(t, logging, hourBundle(t, smp(1.2e9, fr("log/slog.(*Logger).log", 1), fr("app/svc.Do", 2)), other(8.8e9)))
	warm := runCat(t, regexCompile, catBundle(t, 10*time.Second, smp(3e8, fr("regexp.MustCompile", 3), fr("app/h.Handle", 4)), other(9.7e9)))
	if len(ser) != 1 || len(rx) != 1 || len(lg) != 1 || len(warm) != 1 {
		t.Fatalf("serialização = %d, regex = %d, logging = %d, aquecimento = %d; quer 1 em cada", len(ser), len(rx), len(lg), len(warm))
	}
	cases := []struct {
		f     report.Finding
		lang  string
		want  string
		guide string
	}{
		{ser[0], "pt-BR", "Serialização consome 20%", "cpu-serialization"},
		{ser[0], "en-US", "Serialization uses 20%", "cpu-serialization"},
		{rx[0], "pt-BR", "Regex compilada a cada requisição consome 3%", "cpu-regex-compile"},
		{rx[0], "en-US", "Regex compiled on every request uses 3%", "cpu-regex-compile"},
		{warm[0], "pt-BR", "Compilação de regex no aquecimento consome 3%", "cpu-regex-compile"},
		{warm[0], "en-US", "Regex compilation during warm-up uses 3%", "cpu-regex-compile"},
		{lg[0], "pt-BR", "Log em caminho crítico consome 12%", "cpu-logging"},
		{lg[0], "en-US", "Logging on a critical path uses 12%", "cpu-logging"},
	}
	for _, c := range cases {
		txt, err := report.RenderText(c.f, c.lang)
		if err != nil {
			t.Fatalf("%s %s: %v", c.f.Code, c.lang, err)
		}
		if !strings.Contains(txt.Title, c.want) {
			t.Fatalf("%s %s: título %q; quer conter %q", c.f.Code, c.lang, txt.Title, c.want)
		}
		if txt.Runbook != c.guide {
			t.Fatalf("%s %s: guia %q; quer %q", c.f.Code, c.lang, txt.Runbook, c.guide)
		}
	}
}

// TestCategoryDegenerate: a session without a cpu profile, a profile without the value cpu, a zero total and a zero window give no
// finding and no claim, and a value that is missing is an error of Detect (the rules never fail on an empty session, RFC-0012 §5 R7).
func TestCategoryDegenerate(t *testing.T) {
	th := detector.DefaultThresholds()
	heap := bundleWith(t, window, analysistest.Profile("heap", report.KindHeap, "inuse_space", "bytes", smp(10, fr("main.hot", 10))))
	cl := &claims{taken: map[int]bool{}}
	if fs := detectCategory(heap, serialization, cl, th); len(fs) != 0 {
		t.Fatalf("categoria sem perfil cpu = %+v; quer nenhum", fs)
	}
	if fs := busyCharge(heap, th, cl); len(fs) != 0 || len(cl.taken) != 0 {
		t.Fatalf("laço sem perfil cpu = %+v, marcadas %v; quer nada", fs, cl.taken)
	}
	if fs, err := (categoryRule{serialization}).Detect(context.Background(), heap, th); fs != nil || err != nil {
		t.Fatalf("Detect sem perfil cpu = %+v, %v; quer nil, nil", fs, err)
	}

	wrongValue := bundleWith(t, window, analysistest.Profile("cpu", report.KindCPU, "inuse_space", "bytes", smp(10, fr("main.hot", 10))))
	if _, err := (categoryRule{logging}).Detect(context.Background(), wrongValue, th); err == nil {
		t.Fatal("Detect sem o valor cpu não devolveu erro")
	}

	zero := hourBundle(t, smp(0, fr("app/api.Render", 4)))
	if fs := detectCategory(zero, serialization, &claims{taken: map[int]bool{}}, th); len(fs) != 0 {
		t.Fatalf("categoria com total zero = %+v; quer nenhum", fs)
	}

	noWindow := bundleWith(t, 0, analysistest.CPU("test", spinOn(9.5e9)))
	cl = &claims{taken: map[int]bool{}}
	if fs := busyCharge(noWindow, th, cl); len(fs) != 0 || len(cl.taken) != 0 {
		t.Fatalf("laço com janela zero = %+v, marcadas %v; quer nada", fs, cl.taken)
	}
}

// TestCatalogEntries checks each entry of the serialization, regex and logging catalogs on its own: a 20 % sample whose only library
// frame is the entry, under app/api.Render, fires the rule of that catalog (RFC-0004 §5 R2, R3, R5). Taking one entry out of
// detector/symbols.go makes its case fail; the other tests reach most entries through a frame that another entry also matches.
func TestCatalogEntries(t *testing.T) {
	cases := []struct {
		c   category
		fn  string
		mat bool
	}{
		{serialization, "encoding/json.Marshal", true}, {serialization, "encoding/xml.Marshal", true},
		{serialization, "encoding/gob.(*Encoder).Encode", true}, {serialization, "reflect.Value.Field", true},
		{serialization, "github.com/json-iterator/go.(*frozenConfig).Marshal", true},
		{serialization, "github.com/goccy/go-json.Marshal", true}, {serialization, "github.com/bytedance/sonic.Marshal", true},
		{serialization, "google.golang.org/protobuf/proto.Marshal", true}, {serialization, "encoding/csv.(*Writer).Write", false},
		{regexCompile, "regexp.Compile", true}, {regexCompile, "regexp.MustCompile", true}, {regexCompile, "regexp.compile", true},
		{regexCompile, "regexp/syntax.Parse", true}, {regexCompile, "regexp.(*Regexp).MatchString", false},
		{logging, "log.Printf", true}, {logging, "log/slog.(*Logger).log", true}, {logging, "go.uber.org/zap.(*Logger).Info", true},
		{logging, "github.com/rs/zerolog.(*Event).Msg", true}, {logging, "github.com/sirupsen/logrus.(*Entry).Info", true},
		{logging, "logrusx.Do", false},
	}
	for _, tc := range cases {
		t.Run(tc.c.code+"/"+tc.fn, func(t *testing.T) {
			fs := runCat(t, tc.c, hourBundle(t, smp(2e9, fr(tc.fn, 1), fr("app/api.Render", 4)), other(8e9)))
			if got := len(fs) == 1; got != tc.mat {
				t.Fatalf("%s: findings = %+v; quer disparo = %v", tc.fn, fs, tc.mat)
			}
		})
	}
}

// TestCategoryIdleBoundary: a total of exactly cpu.min_cpu_total (1 s) is evaluated, not idle.
func TestCategoryIdleBoundary(t *testing.T) {
	run(t, categoryRule{serialization}, hourBundle(t, serialStack(1e9, true)))
}

// TestCategoryZeroTotal: with cpu.min_cpu_total at 0, a profile whose total is 0 gives no finding and no error.
func TestCategoryZeroTotal(t *testing.T) {
	th := detector.DefaultThresholds()
	th["cpu.min_cpu_total"] = 0
	fs, err := categoryRule{serialization}.Detect(context.Background(), hourBundle(t, serialStack(0, true)), th)
	if err != nil || len(fs) != 0 {
		t.Fatalf("total 0: findings = %+v, err = %v; quer nenhum e sem erro", fs, err)
	}
}
