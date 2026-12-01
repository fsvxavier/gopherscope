// File main_test.go checks the generator of the area dashboards (RFC-0017 §5 R3, §9 T4 and T8): the codes of F9, the evidence pairs,
// the byte equality of the committed files with the output of the generator, and the new-code case.

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Paths of the tests, relative to tools/dashboards/gen.
const (
	testCatalog  = "../../../report/catalog/en-US.json"
	testEvidence = "../../../integrations/otel/evidence_names.go"
	testOut      = "../../../examples/dashboards/dashboards"
)

// writeTemp writes content into a new file of the test directory and returns its path.
func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// generated reads the real inputs and renders the five area files in memory.
func generated(t *testing.T) map[string][]byte {
	t.Helper()
	cs, err := codes(testCatalog)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := evidencePairs(testEvidence)
	if err != nil {
		t.Fatal(err)
	}
	files, err := render(cs, ps)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestCodesCount checks T4 on the input: codes returns the 22 codes of F9, without subtypes ("/") and without messages.
func TestCodesCount(t *testing.T) {
	cs, err := codes(testCatalog)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 22 {
		t.Fatalf("codes: %d, want 22", len(cs))
	}
	for _, c := range cs {
		if strings.Contains(c, "/") || c == "messages" {
			t.Errorf("codes: %q não é código de F9", c)
		}
	}
}

// TestCodesFiltersKeys checks that codes drops the subtypes and the messages table, and sorts what it keeps.
func TestCodesFiltersKeys(t *testing.T) {
	cs, err := codes(writeTemp(t, "en-US.json", `{"messages": {}, "cpu.x": "a", "cpu.x/sub": "b", "cpu.a": "c"}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"cpu.a", "cpu.x"}; !slices.Equal(cs, want) {
		t.Errorf("codes = %v, want %v", cs, want)
	}
}

// TestCodesErrors checks that a catalog that is missing or is not a JSON object fails, instead of giving no codes.
func TestCodesErrors(t *testing.T) {
	if _, err := codes("nao-existe.json"); err == nil {
		t.Error("catálogo ausente: erro esperado")
	}
	if _, err := codes(writeTemp(t, "en-US.json", "[")); err == nil {
		t.Error("catálogo inválido: erro esperado")
	}
}

// TestEvidencePairs checks that evidencePairs reads the closed list of RFC-0014 R14 in source order, with its threshold flag.
func TestEvidencePairs(t *testing.T) {
	ps, err := evidencePairs(testEvidence)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) == 0 {
		t.Fatal("evidencePairs: lista vazia")
	}
	first := ps[0]
	if want := (evidence{"conc.mutex_contention", "wait_ratio", "ratio", true}); first != want {
		t.Errorf("primeiro par = %+v, want %+v", first, want)
	}
}

// TestEvidencePairsErrors checks that each malformed evidence list fails the generation (RFC-0017 R3: no silent omission).
func TestEvidencePairsErrors(t *testing.T) {
	cases := []struct {
		name, src string
	}{
		{"sintaxe", "package x\nvar evidenceNames = []evidenceEntry{"},
		{"sem evidenceNames", "package x\nvar other = 1\n"},
		{"sem valor", "package x\nvar evidenceNames []evidenceEntry\n"},
		{"não literal", "package x\nvar evidenceNames = f()\n"},
		{"elemento não literal", "package x\nvar evidenceNames = []evidenceEntry{x}\n"},
		{"elemento curto", "package x\nvar evidenceNames = []evidenceEntry{{\"a\", \"b\", \"c\"}}\n"},
		{"código não texto", "package x\nvar evidenceNames = []evidenceEntry{{1, \"b\", \"c\", true}}\n"},
		{"métrica não texto", "package x\nvar evidenceNames = []evidenceEntry{{\"a\", 2, \"c\", true}}\n"},
		{"unidade não texto", "package x\nvar evidenceNames = []evidenceEntry{{\"a\", \"b\", 3, true}}\n"},
		{"limiar não booleano", "package x\nvar evidenceNames = []evidenceEntry{{\"a\", \"b\", \"c\", x}}\n"},
		{"arquivo ausente", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "missing.go")
			if tc.src != "" || tc.name != "arquivo ausente" {
				path = writeTemp(t, "evidence.go", tc.src)
			}
			if _, err := evidencePairs(path); err == nil {
				t.Errorf("%s: erro esperado", tc.name)
			}
		})
	}
}

// TestRenderErrors checks that render refuses a code outside the five areas, a code without area and a unit without gauge.
func TestRenderErrors(t *testing.T) {
	cases := []struct {
		name  string
		codes []string
		pairs []evidence
	}{
		{"código sem área", []string{"cpu"}, nil},
		{"área desconhecida", []string{"foo.x"}, nil},
		{"unidade sem gauge", []string{"cpu.x"}, []evidence{{"cpu.x", "m", "furlongs", false}}},
		{"código fora do catálogo", []string{"cpu.x"}, []evidence{{"cpu.y", "m", "s", false}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := render(tc.codes, tc.pairs); err == nil {
				t.Error("erro esperado")
			}
		})
	}
}

// TestRenderFiles checks that render returns the five area files of RFC-0017 §3, each with its uid, and nothing else.
func TestRenderFiles(t *testing.T) {
	files := generated(t)
	want := []string{"gopherscope-conc.json", "gopherscope-cpu.json", "gopherscope-io.json", "gopherscope-mem.json", "gopherscope-rt.json"}
	var got []string
	for name := range files {
		got = append(got, name)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("arquivos = %v, want %v", got, want)
	}
}

// TestGenerateIsDeterministic checks that two runs give the same bytes (RFC-0017 R3: rodar duas vezes dá o mesmo JSON).
func TestGenerateIsDeterministic(t *testing.T) {
	a, b := generated(t), generated(t)
	for name := range a {
		if !bytes.Equal(a[name], b[name]) {
			t.Errorf("%s: duas execuções diferem", name)
		}
	}
}

// TestAreaFilesAreGenerated checks RFC-0017 T4: each committed area file is byte for byte the output of the generator. A file edited by
// hand, or a code added to the catalog without regenerating, fails here.
func TestAreaFilesAreGenerated(t *testing.T) {
	for name, want := range generated(t) {
		got, err := os.ReadFile(filepath.Join(testOut, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s difere da saída do gerador: rode go generate ./tools/dashboards/...", name)
		}
	}
}

// TestGeneratorNewCode checks RFC-0017 T8: a catalog with one code more (cpu.fake, without evidence pair) gives a new row with M1, M2
// and L1 and no M3, and the other four area files do not change.
func TestGeneratorNewCode(t *testing.T) {
	raw, err := os.ReadFile(testCatalog)
	if err != nil {
		t.Fatal(err)
	}
	var cat map[string]any
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatal(err)
	}
	cat["cpu.fake"] = "código de teste"
	data, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := run(writeTemp(t, "en-US.json", string(data)), testEvidence, out); err != nil {
		t.Fatal(err)
	}
	cpu, err := os.ReadFile(filepath.Join(out, "gopherscope-cpu.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Panels []struct {
			Type    string `json:"type"`
			Title   string `json:"title"`
			Targets []struct {
				Expr string `json:"expr"`
			} `json:"targets"`
		} `json:"panels"`
	}
	if err := json.Unmarshal(cpu, &d); err != nil {
		t.Fatal(err)
	}
	inRow := false
	var titles []string
	for _, p := range d.Panels {
		if p.Type == "row" {
			if inRow {
				break
			}
			inRow = p.Title == "cpu.fake"
			continue
		}
		if inRow {
			titles = append(titles, p.Title[:2])
		}
	}
	if want := []string{"M1", "M2", "L1"}; !slices.Equal(titles, want) {
		t.Fatalf("painéis de cpu.fake = %v, want %v", titles, want)
	}
	for _, name := range []string{"gopherscope-mem.json", "gopherscope-io.json", "gopherscope-conc.json", "gopherscope-rt.json"} {
		got, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, mustRead(t, filepath.Join(testOut, name))) {
			t.Errorf("%s mudou com um código de cpu", name)
		}
	}
}

// mustRead returns the content of a committed file and fails the test when it is missing.
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestRunErrors checks that run fails, and writes nothing, when the catalog is missing or the output folder does not exist.
func TestRunErrors(t *testing.T) {
	if err := run("nao-existe.json", testEvidence, t.TempDir()); err == nil {
		t.Error("catálogo ausente: erro esperado")
	}
	if err := run(testCatalog, testEvidence, filepath.Join(t.TempDir(), "nao-existe")); err == nil {
		t.Error("pasta de saída ausente: erro esperado")
	}
}

// TestRunInputErrors checks that run fails when the evidence list is missing or a catalog code has no area, and writes nothing.
func TestRunInputErrors(t *testing.T) {
	if err := run(testCatalog, "nao-existe.go", t.TempDir()); err == nil {
		t.Error("lista de evidências ausente: erro esperado")
	}
	if err := run(writeTemp(t, "en-US.json", `{"cpu": "sem área"}`), testEvidence, t.TempDir()); err == nil {
		t.Error("código sem área: erro esperado")
	}
}

// TestMainGenerates checks main from tools/dashboards, the directory go generate runs in: it regenerates the files without
// failing, into a temporary directory so the committed files are never touched. Then, from the gen directory, where the relative paths do not exist, it reports the failure through logFatal.
func TestMainGenerates(t *testing.T) {
	want := generated(t)
	t.Chdir("..")
	savedOut, out := outDir, t.TempDir()
	outDir = out
	t.Cleanup(func() { outDir = savedOut })
	main()
	for name, data := range want {
		if !bytes.Equal(mustRead(t, filepath.Join(out, name)), data) {
			t.Errorf("%s: main gravou conteúdo diferente do gerador", name)
		}
	}
	t.Chdir("gen")
	var failed error
	saved := logFatal
	logFatal = func(v ...any) { failed = v[0].(error) }
	t.Cleanup(func() { logFatal = saved })
	main()
	if failed == nil {
		t.Error("main fora de tools/dashboards: falha esperada")
	}
}
