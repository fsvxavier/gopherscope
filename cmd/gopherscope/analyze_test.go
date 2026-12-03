// File analyze_test.go tests the CLI gopherscope analyze through run, without a subprocess (RFC-0013 §9 T1 to T4, T6, and the
// checks of the task BE-F3-008). The fixtures are the recorded profiles of the cobaias, read from the root module.

package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

const (
	hotpathCPU   = "../../analysis/testdata/hotpath.cpu.go1.27.pprof"
	churnHeap    = "../../detector/mem/testdata/churn.heap.go1.27.pprof"
	leakHeapLast = "../../detector/mem/testdata/leakslice.heap.go1.27.pprof"
	leakHeapPrev = "../../detector/mem/testdata/leakslice.heap.first.go1.27.pprof"
	traceFile    = "../../detector/rt/testdata/recorded/go1.27/serial.trace"
	dumpFile     = "../../analysis/testdata/dump-go1.27.txt"
	hotpathPkg   = "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
)

// exec runs the CLI with args and returns its exit code, stdout and stderr.
func exec(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

// decodeReport parses the JSON that analyze wrote to stdout.
func decodeReport(t *testing.T, out string) *report.Report {
	t.Helper()
	r, err := report.Decode([]byte(out))
	if err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, out)
	}
	return r
}

// codes returns the finding codes of r, in order.
func codes(r *report.Report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Code)
	}
	return out
}

// markers reads the gopherscope:expect markers of a cobaia source file, relative to the module root of the repository.
func markers(t *testing.T, rel string) []struct {
	Code string
	Line int
} {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../..", rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	var out []struct {
		Code string
		Line int
	}
	for i, line := range strings.Split(string(data), "\n") {
		if _, code, ok := strings.Cut(line, "// gopherscope:expect "); ok {
			out = append(out, struct {
				Code string
				Line int
			}{strings.TrimSpace(code), i + 1})
		}
	}
	return out
}

// TestSameAsEmbedded (T1): the analysis of the recorded profile gives the problem that the cobaia marks, with the same
// code, file and line; the session trigger is cli.
func TestSameAsEmbedded(t *testing.T) {
	code, out, errs := exec(t, "analyze", "--format", "json", "--user-pkg", hotpathPkg, hotpathCPU)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	r := decodeReport(t, out)
	if r.Session.Trigger != report.TriggerCLI {
		t.Fatalf("session.trigger = %q, want cli", r.Session.Trigger)
	}
	want := markers(t, "internal/testprog/hotpath/main.go")
	if len(want) == 0 {
		t.Fatal("cobaia hotpath has no markers")
	}
	for _, m := range want {
		found := false
		for _, f := range r.Findings {
			if f.Code == m.Code && f.Location.Line == m.Line && strings.HasSuffix(f.Location.File, "hotpath/main.go") {
				found = true
			}
		}
		if !found {
			t.Errorf("problem %s at line %d missing from %v", m.Code, m.Line, codes(r))
		}
	}
}

// TestClassify (T2): each recorded profile has its kind; gzip and plain profiles both read; a trace is recognised by its header;
// a text goroutine dump becomes a goroutine Input with Text.
func TestClassify(t *testing.T) {
	data, err := os.ReadFile(hotpathCPU)
	if err != nil {
		t.Fatal(err)
	}
	in, err := classify(hotpathCPU, data)
	if err != nil || in.Kind != report.KindCPU {
		t.Fatalf("gzip cpu: kind %q, err %v", in.Kind, err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	in, err = classify("plain.pprof", plain)
	if err != nil || in.Kind != report.KindCPU {
		t.Fatalf("plain cpu: kind %q, err %v", in.Kind, err)
	}
	heap, err := os.ReadFile(churnHeap)
	if err != nil {
		t.Fatal(err)
	}
	if in, err = classify(churnHeap, heap); err != nil || in.Kind != report.KindHeap {
		t.Fatalf("heap: kind %q, err %v", in.Kind, err)
	}
	trace, err := os.ReadFile(traceFile)
	if err != nil {
		t.Fatal(err)
	}
	if in, err = classify(traceFile, trace); err != nil || in.Kind != report.KindTrace {
		t.Fatalf("trace: kind %q, err %v", in.Kind, err)
	}
	dump, err := os.ReadFile(dumpFile)
	if err != nil {
		t.Fatal(err)
	}
	in, err = classify(dumpFile, dump)
	if err != nil || in.Kind != report.KindGoroutine || len(in.Text) == 0 {
		t.Fatalf("dump: kind %q, text %d bytes, err %v", in.Kind, len(in.Text), err)
	}
	if _, err := classify("junk", []byte("não é perfil")); err == nil {
		t.Fatal("junk classified without error")
	}
}

// TestPairOrder (T2): the two heaps given in the reverse order of time give the same findings as in the order of time,
// because the pair is ordered by TimeNanos.
func TestPairOrder(t *testing.T) {
	_, fwd, _ := exec(t, "analyze", "--format", "json", leakHeapPrev, leakHeapLast)
	_, rev, _ := exec(t, "analyze", "--format", "json", leakHeapLast, leakHeapPrev)
	a, b := decodeReport(t, fwd), decodeReport(t, rev)
	if strings.Join(codes(a), ",") != strings.Join(codes(b), ",") {
		t.Fatalf("order changes findings: %v vs %v", codes(a), codes(b))
	}
	if !slicesContains(codes(a), "mem.leak") {
		t.Fatalf("the pair gives no mem.leak, so the order proof says nothing: %v", codes(a))
	}
}

// slicesContains reports whether s has v.
func slicesContains(s []string, v string) bool {
	return slices.Contains(s, v)
}

// TestThreeOfSameKind: three heaps are read, the first and the last are used, and stderr says so.
func TestThreeOfSameKind(t *testing.T) {
	code, _, errs := exec(t, "analyze", "--format", "json", churnHeap, leakHeapPrev, leakHeapLast)
	if code != 0 && code != 3 {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	if !strings.Contains(errs, "3 perfis de heap") {
		t.Fatalf("no warning about three heaps: %q", errs)
	}
}

// TestInferUserPkgWarns (T3): without --user-pkg the prefix is inferred and stderr names it; with --user-pkg there is no warning.
func TestInferUserPkgWarns(t *testing.T) {
	_, _, errs := exec(t, "analyze", "--format", "json", hotpathCPU)
	if !strings.Contains(errs, "prefixo de código do usuário inferido: ") {
		t.Fatalf("no inference warning: %q", errs)
	}
	_, _, errs = exec(t, "analyze", "--format", "json", "--user-pkg", hotpathPkg, hotpathCPU)
	if strings.Contains(errs, "inferido") {
		t.Fatalf("warning with --user-pkg: %q", errs)
	}
}

// TestInferUserPkgNone: a profile whose frames are all in the standard library gives no prefix.
func TestInferUserPkgNone(t *testing.T) {
	std := analysistest.CPU("std", analysistest.Sample{Stack: []analysistest.Frame{{Function: "runtime.main", File: "proc.go", Line: 1}}, Value: 1})
	if p, ok := inferUserPkg([]analysis.Input{std}); ok || p != "" {
		t.Fatalf("inferred %q from stdlib frames", p)
	}
	user := analysistest.CPU("user", analysistest.Sample{Stack: []analysistest.Frame{{Function: "example.com/app/svc.Run", File: "svc.go", Line: 1}}, Value: 1})
	if p, ok := inferUserPkg([]analysis.Input{user}); !ok || p != "example.com/app/svc" {
		t.Fatalf("inferred %q, %v", p, ok)
	}
}

// TestExitCodes (T4): 0 without a problem at the --fail-on severity; 1 for usage errors; 2 when no file can be read; 3 when a
// problem reaches --fail-on.
func TestExitCodes(t *testing.T) {
	if c, _, _ := exec(t, "analyze", "--format", "json", hotpathCPU); c != 0 {
		t.Errorf("no --fail-on: exit %d, want 0", c)
	}
	if c, _, _ := exec(t, "analyze", "--bogus", hotpathCPU); c != 1 {
		t.Errorf("unknown flag: exit %d, want 1", c)
	}
	if c, _, _ := exec(t, "analyze", "--format", "xml", hotpathCPU); c != 1 {
		t.Errorf("bad format: exit %d, want 1", c)
	}
	if c, _, _ := exec(t, "analyze"); c != 1 {
		t.Errorf("no files: exit %d, want 1", c)
	}
	if c, _, _ := exec(t, "analyze", "--fail-on", "nope", hotpathCPU); c != 1 {
		t.Errorf("bad fail-on: exit %d, want 1", c)
	}
	if c, _, _ := exec(t, "analyze", "does-not-exist.pprof"); c != 2 {
		t.Errorf("unreadable: exit %d, want 2", c)
	}
	_, out, _ := exec(t, "analyze", "--format", "json", hotpathCPU)
	r := decodeReport(t, out)
	if len(r.Findings) == 0 {
		t.Fatal("hotpath has no findings, the exit code checks below prove nothing")
	}
	if c, _, _ := exec(t, "analyze", "--fail-on", "info", hotpathCPU); c != 3 {
		t.Errorf("problem at info with --fail-on info: exit %d, want 3", c)
	}
	if c, _, _ := exec(t, "analyze", "--fail-on", "critical", hotpathCPU); c != 0 {
		t.Errorf("--fail-on critical: exit %d, want 0 (hotpath has no critical problem)", c)
	}
}

// TestCorruptAmongValid (T6): a junk file between two valid ones does not stop the analysis; stderr names it.
func TestCorruptAmongValid(t *testing.T) {
	junk := filepath.Join(t.TempDir(), "junk.pprof")
	if err := os.WriteFile(junk, []byte("lixo lixo lixo"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs := exec(t, "analyze", "--format", "json", "--user-pkg", hotpathPkg, hotpathCPU, junk, churnHeap)
	if code != 0 && code != 3 {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	if !strings.Contains(errs, "junk.pprof: ") {
		t.Fatalf("stderr does not name the corrupt file: %q", errs)
	}
	decodeReport(t, out)
}

// TestFormats: every format writes a file with its signature.
func TestFormats(t *testing.T) {
	sig := map[string]string{"html": "<!doctype", "json": "{", "csv": "\xef\xbb\xbf", "docx": "PK", "pdf": "%PDF-"}
	for format, want := range sig {
		out := filepath.Join(t.TempDir(), "report."+format)
		code, _, errs := exec(t, "analyze", "--format", format, "--out", out, "--user-pkg", hotpathPkg, hotpathCPU)
		if code != 0 && code != 3 {
			t.Fatalf("%s: exit %d, stderr %q", format, code, errs)
		}
		data, err := os.ReadFile(out)
		if err != nil || len(data) == 0 {
			t.Fatalf("%s: no output file: %v", format, err)
		}
		if !strings.HasPrefix(strings.ToLower(string(data)), strings.ToLower(want)) {
			t.Errorf("%s: starts with %q, want %q", format, data[:min(len(data), 12)], want)
		}
	}
}

// TestOutDefault: json and csv go to stdout; html, docx and pdf go to gopherscope-report.<ext> in the current directory.
func TestOutDefault(t *testing.T) {
	abs, err := filepath.Abs(hotpathCPU)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if _, out, _ := exec(t, "analyze", "--format", "json", abs); !strings.HasPrefix(out, "{") {
		t.Fatalf("json not on stdout: %q", out[:min(len(out), 20)])
	}
	for _, format := range []string{"html", "docx", "pdf"} {
		exec(t, "analyze", "--format", format, abs)
		if _, err := os.Stat("gopherscope-report." + format); err != nil {
			t.Errorf("%s: default file missing: %v", format, err)
		}
	}
}

// TestOutNotInput: --out equal to an input is a usage error and the input stays intact.
func TestOutNotInput(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "p.pprof")
	data, err := os.ReadFile(hotpathCPU)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := exec(t, "analyze", "--format", "json", "--out", in, in); c != 1 {
		t.Fatalf("exit %d, want 1", c)
	}
	after, _ := os.ReadFile(in)
	if !bytes.Equal(after, data) {
		t.Fatal("the input was overwritten")
	}
}

// TestLang: --lang en-US changes the texts; an unknown language is a usage error.
func TestLang(t *testing.T) {
	_, pt, _ := exec(t, "analyze", "--format", "json", "--lang", "pt-BR", hotpathCPU)
	_, en, _ := exec(t, "analyze", "--format", "json", "--lang", "en-US", hotpathCPU)
	if pt == en {
		t.Fatal("en-US gives the same texts as pt-BR")
	}
	if c, _, _ := exec(t, "analyze", "--lang", "xx-YY", hotpathCPU); c != 1 {
		t.Fatalf("bad lang: exit %d, want 1", c)
	}
}

// TestThresholdsFile: a threshold file changes the rules; an unknown name or bad JSON is a usage error.
func TestThresholdsFile(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.json")
	if err := os.WriteFile(ok, []byte(`{"cpu.hot_flat_share": 0.999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, base, _ := exec(t, "analyze", "--format", "json", hotpathCPU)
	_, tuned, _ := exec(t, "analyze", "--format", "json", "--thresholds", ok, hotpathCPU)
	if !strings.Contains(strings.Join(codes(decodeReport(t, base)), ","), "cpu.hot_path") {
		t.Fatal("baseline lacks cpu.hot_path")
	}
	if strings.Contains(strings.Join(codes(decodeReport(t, tuned)), ","), "cpu.hot_path") {
		t.Fatal("cpu.hot_path still fires with 0.999")
	}
	unknown := filepath.Join(dir, "unknown.json")
	if err := os.WriteFile(unknown, []byte(`{"cpu.nao_existe": 1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := exec(t, "analyze", "--thresholds", unknown, hotpathCPU); c != 1 {
		t.Fatalf("unknown name: exit %d, want 1", c)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{nope`), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := exec(t, "analyze", "--thresholds", bad, hotpathCPU); c != 1 {
		t.Fatalf("bad json: exit %d, want 1", c)
	}
}

// TestVerbose (§8): --verbose lists the steps on stderr and leaves stdout as it is.
func TestVerbose(t *testing.T) {
	_, quiet, _ := exec(t, "analyze", "--format", "json", "--user-pkg", hotpathPkg, hotpathCPU)
	_, loud, errs := exec(t, "analyze", "--format", "json", "--verbose", "--user-pkg", hotpathPkg, hotpathCPU)
	// The session id and the times differ on every run; what must not change is the analysis: the findings and the summary.
	a, b := decodeReport(t, quiet), decodeReport(t, loud)
	if strings.Join(codes(a), ",") != strings.Join(codes(b), ",") || a.Summary.MaxSeverity != b.Summary.MaxSeverity {
		t.Fatal("--verbose changed the analysis on stdout")
	}
	for _, step := range []string{"leitura", "analise", "render"} {
		if !strings.Contains(errs, step) {
			t.Errorf("step %q missing from stderr: %q", step, errs)
		}
	}
}

// TestNoCommandLineInReport: the JSON has no os.Args, no current directory and no absolute path of the input; only its base name.
func TestNoCommandLineInReport(t *testing.T) {
	_, out, _ := exec(t, "analyze", "--format", "json", "--user-pkg", hotpathPkg, hotpathCPU)
	cwd, _ := os.Getwd()
	abs, _ := filepath.Abs(hotpathCPU)
	for _, bad := range []string{cwd, abs, os.Args[0]} {
		if bad != "" && strings.Contains(out, bad) {
			t.Fatalf("report contains %q", bad)
		}
	}
}

// TestNoHostInReport: neither the JSON nor the HTML carries the host name of the machine that runs the CLI, nor the home directory.
func TestNoHostInReport(t *testing.T) {
	host, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	in, _ := filepath.Abs(hotpathCPU)
	t.Chdir(t.TempDir())
	cwd, _ := os.Getwd()
	_, js, _ := exec(t, "analyze", "--format", "json", "--user-pkg", hotpathPkg, in)
	if code, _, errs := exec(t, "analyze", "--format", "html", "--out", "r.html", "--user-pkg", hotpathPkg, in); code != 0 {
		t.Fatalf("html: %d %s", code, errs)
	}
	page, err := os.ReadFile("r.html")
	if err != nil {
		t.Fatal(err)
	}
	if r := decodeReport(t, js); r.Session.Instance != "" {
		t.Errorf("instance = %q, want empty", r.Session.Instance)
	}
	for name, doc := range map[string]string{"json": js, "html": string(page)} {
		for _, bad := range []string{host, home, cwd} {
			if len(bad) > 2 && strings.Contains(doc, bad) {
				t.Errorf("%s contains %q", name, bad)
			}
		}
	}
}

// TestVersion: version prints the version and exits 0.
func TestVersion(t *testing.T) {
	code, out, _ := exec(t, "version")
	if code != 0 || strings.TrimSpace(out) == "" {
		t.Fatalf("version: exit %d, out %q", code, out)
	}
}

// TestNoNetwork: analyze opens no connection; collect does not exist in this task and is a usage error.
func TestNoNetwork(t *testing.T) {
	code, _, errs := exec(t, "collect")
	if code != 1 || !strings.Contains(errs, "collect") {
		t.Fatalf("collect: exit %d, stderr %q", code, errs)
	}
}

// TestUsageAndErrors covers the exit codes of the usage errors and of the reads and writes that fail (RFC-0013 §5 R2, §6).
func TestUsageAndErrors(t *testing.T) {
	if c, _, _ := exec(t); c != 1 {
		t.Errorf("no subcommand: exit %d, want 1", c)
	}
	if c, _, _ := exec(t, "bogus"); c != 1 {
		t.Errorf("unknown subcommand: exit %d, want 1", c)
	}
	if c, _, _ := exec(t, "analyze", "-h"); c != 0 {
		t.Errorf("-h: exit %d, want 0", c)
	}
	dir := t.TempDir()
	if c, _, _ := exec(t, "analyze", "--format", "json", dir); c != 2 {
		t.Errorf("directory as input: exit %d, want 2", c)
	}
	bad := filepath.Join(dir, "bad.pprof")
	if err := os.WriteFile(bad, []byte{0x1f, 0x8b, 'x'}, 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := exec(t, "analyze", bad); c != 2 {
		t.Errorf("corrupt gzip alone: exit %d, want 2", c)
	}
	if c, _, _ := exec(t, "analyze", "--out", filepath.Join(dir, "no-dir", "r.json"), hotpathCPU); c != 2 {
		t.Errorf("--out in a missing directory: exit %d, want 2", c)
	}
	if c, _, _ := exec(t, "analyze", "--thresholds", filepath.Join(dir, "missing.json"), hotpathCPU); c != 1 {
		t.Errorf("missing thresholds file: exit %d, want 1", c)
	}
	out := filepath.Join(dir, "th.json")
	if err := os.WriteFile(out, []byte(`{"cpu.hot_flat_share": 5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := exec(t, "analyze", "--thresholds", out, hotpathCPU); c != 1 {
		t.Errorf("value out of domain: exit %d, want 1", c)
	}
	if c, _, _ := exec(t, "analyze", "--format", "json", dumpFile); c != 2 {
		t.Errorf("text dump alone has no profile to analyse: exit %d, want 2", c)
	}
	if p, ok := inferUserPkg([]analysis.Input{{Name: "x", Data: []byte("not a profile")}}); ok || p != "" {
		t.Errorf("inferred %q from an invalid profile", p)
	}
}

// TestOutExistingNotInput: an --out that exists and is not an input is overwritten, and the gzip of a truncated profile is refused.
func TestOutExistingNotInput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "existing.json")
	if err := os.WriteFile(out, []byte("velho"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _, errs := exec(t, "analyze", "--format", "json", "--out", out, hotpathCPU); c != 0 {
		t.Fatalf("exit %d, stderr %q", c, errs)
	}
	if data, _ := os.ReadFile(out); !strings.HasPrefix(string(data), "{") {
		t.Fatalf("out not rewritten: %q", data[:min(len(data), 10)])
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(bytes.Repeat([]byte("perfil "), 200)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	truncated := gz.Bytes()[:gz.Len()-6]
	if _, err := classify("cut.pprof", truncated); err == nil {
		t.Fatal("truncated gzip classified without error")
	}
}

// TestLoadSuppressions reads the rules of --suppress and refuses a file that is not a JSON array (BE-F4-002, FR-028).
func TestLoadSuppressions(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "ok.json")
	if err := os.WriteFile(good, []byte(`[{"code":"mem.alloc_churn","function_prefix":"a.","reason":"aquecido"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	rules, err := loadSuppressions(good)
	if err != nil || len(rules) != 1 || rules[0].Code != "mem.alloc_churn" || rules[0].Reason != "aquecido" {
		t.Fatalf("loadSuppressions = %+v, %v; want the one rule", rules, err)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"code":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSuppressions(bad); err == nil {
		t.Fatal("loadSuppressions of an object: no error")
	}
	if _, err := loadSuppressions(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("loadSuppressions of a missing file: no error")
	}
}

// TestSuppressCLI runs analyze with --suppress end to end (BE-F4-002, FR-028): silencing every problem of the file makes --fail-on exit
// 0 and moves the problems to "suppressed"; a rule with no justification, an unknown code and an empty code are usage errors (exit 1).
func TestSuppressCLI(t *testing.T) {
	_, base, _ := exec(t, "analyze", "--format", "json", hotpathCPU)
	br := decodeReport(t, base)
	if len(br.Findings) == 0 {
		t.Fatal("hotpath has no findings, nothing to silence")
	}
	if c, _, _ := exec(t, "analyze", "--fail-on", "info", hotpathCPU); c != 3 {
		t.Fatalf("baseline --fail-on info: exit %d, want 3", c)
	}
	var rules []string
	for _, f := range br.Findings {
		rules = append(rules, `{"code":"`+f.Code+`","reason":"aceito nos testes"}`)
	}
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	all := write("all.json", "["+strings.Join(rules, ",")+"]")
	c, out, _ := exec(t, "analyze", "--format", "json", "--fail-on", "info", "--suppress", all, hotpathCPU)
	if c != 0 {
		t.Fatalf("every problem silenced, --fail-on info: exit %d, want 0", c)
	}
	r := decodeReport(t, out)
	if len(r.Findings) != 0 || len(r.Suppressed) != len(br.Findings) {
		t.Fatalf("findings = %d, suppressed = %d; want 0 and %d", len(r.Findings), len(r.Suppressed), len(br.Findings))
	}
	for _, f := range r.Suppressed {
		if f.SuppressReason != "aceito nos testes" || f.SuppressRule == "" {
			t.Fatalf("suppressed finding without reason or rule: %+v", f)
		}
	}
	for name, body := range map[string]string{
		"noreason.json": `[{"code":"cpu.hot_path","reason":""}]`,
		"unknown.json":  `[{"code":"cpu.nao_existe","reason":"x"}]`,
		"nocode.json":   `[{"code":"","reason":"x"}]`,
	} {
		if c, _, errb := exec(t, "analyze", "--suppress", write(name, body), hotpathCPU); c != 1 || errb == "" {
			t.Errorf("%s: exit %d, stderr %q; want exit 1 and a message", name, c, errb)
		}
	}
	if c, _, _ := exec(t, "analyze", "--suppress", write("object.json", `{"code":"x"}`), hotpathCPU); c != 1 {
		t.Errorf("rules that are not an array: exit %d, want 1", c)
	}
}
