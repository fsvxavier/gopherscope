// File recorded_matrix_test.go checks the manifest of the recorded profiles of each supported Go version (BE-F4-007, ADR-0012 §4,
// PRJ-08 §3). The tests read the manifest and the files only; they do not run the recorder, so a hand-edited profile or a missing
// version fails here.

package testprog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// supportedGoVersions are the versions of ADR-0012 and of the CI matrix, in the go1.X form that the file names carry.
var supportedGoVersions = []string{"go1.26", "go1.27"}

// manifestRel is the manifest of the recorded files, relative to the module root (written by tools/record).
const manifestRel = "internal/testprog/MANIFEST.json"

// manifestFile is one entry of the manifest: a recorded file, the program and kind it came from, the exact Go version that recorded
// it, and its sha256. An entry with Unavailable has no file: the Go build did not offer that profile (ADR-0008 §5).
type manifestFile struct {
	File        string `json:"file"`
	Prog        string `json:"prog"`
	Kind        string `json:"kind"`
	Go          string `json:"go"`
	SHA256      string `json:"sha256"`
	Date        string `json:"date"`
	Unavailable string `json:"unavailable,omitempty"`
}

// manifest is the content of MANIFEST.json.
type manifest struct {
	Files []manifestFile `json:"files"`
}

// readManifest returns the manifest of the module, and fails the test when it is missing: run make record first.
func readManifest(t *testing.T) manifest {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, manifestRel))
	if err != nil {
		t.Fatalf("%s: %v (rode make record)", manifestRel, err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", manifestRel, err)
	}
	if len(m.Files) == 0 {
		t.Fatalf("%s: sem entradas (rode make record)", manifestRel)
	}
	return m
}

// TestManifestHashes checks that the sha256 of each recorded file is the one of the manifest: a profile edited by hand, or one that
// was recorded and then changed, fails here (AGENTS.md §6).
func TestManifestHashes(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range readManifest(t).Files {
		if e.Unavailable != "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.File)))
		if err != nil {
			t.Errorf("%s: %v", e.File, err)
			continue
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != e.SHA256 {
			t.Errorf("%s: sha256 %s; o MANIFEST diz %s (perfil editado à mão ou regravado sem make record)", e.File, got, e.SHA256)
		}
	}
}

// exactGo is the exact version of a recorded entry: go1.<minor>.<patch>, as runtime.Version gives it.
var exactGo = regexp.MustCompile(`^go1\.\d+\.\d+$`)

// TestManifestGoVersion checks that each entry says the exact Go version (patch included), that the version is supported, and that
// the file name carries the same release line, so that a profile recorded by another toolchain cannot pass as one of a supported version.
func TestManifestGoVersion(t *testing.T) {
	for _, e := range readManifest(t).Files {
		if !exactGo.MatchString(e.Go) {
			t.Errorf("%s: versão exata %q não tem a forma go1.X.Y", e.File, e.Go)
			continue
		}
		line := e.Go[:strings.LastIndex(e.Go, ".")]
		if !contains(supportedGoVersions, line) {
			t.Errorf("%s: versão %s não é suportada (%v)", e.File, e.Go, supportedGoVersions)
		}
		// A profile carries the line in its name (hotpath.cpu.go1.26.pprof); a trace in its directory (tracex/testdata/go1.26/).
		if e.Unavailable == "" && !strings.Contains(e.File, "."+line+".") && !strings.Contains(e.File, "/"+line+"/") {
			t.Errorf("%s: o nome do arquivo não traz a linha %s", e.File, line)
		}
	}
}

// TestRecordedComplete checks that every program and kind recorded for one supported version is recorded for every other one. The
// only gap allowed is goroutineleak on a Go build without the experiment, and it must be marked unavailable, not missing.
func TestRecordedComplete(t *testing.T) {
	m := readManifest(t)
	type key struct{ prog, kind string }
	have := map[key]map[string]bool{}
	for _, e := range m.Files {
		k := key{e.Prog, e.Kind}
		if have[k] == nil {
			have[k] = map[string]bool{}
		}
		line := e.Go[:strings.LastIndex(e.Go, ".")]
		have[k][line] = true
		if e.Unavailable != "" && !strings.HasPrefix(e.Kind, "goroutineleak") {
			t.Errorf("%s %s %s: indisponível fora de goroutineleak (%s)", e.Prog, e.Kind, e.Go, e.Unavailable)
		}
	}
	for k, vers := range have {
		for _, v := range supportedGoVersions {
			if !vers[v] {
				t.Errorf("%s %s: sem entrada para %s (toda versão suportada precisa do perfil gravado)", k.prog, k.kind, v)
			}
		}
	}
	for _, e := range m.Files {
		if strings.HasPrefix(e.Kind, "goroutineleak") && e.Unavailable == "" && strings.HasPrefix(e.Go, "go1.26.") {
			t.Logf("%s: goroutineleak gravado em %s", e.File, e.Go)
		}
	}
}

// TestRecordedMatrix checks that each program whose sample file carries a // gopherscope:expect marker has a recorded profile in each
// supported version: the marker names the finding that the detectors must give, and without the profile the per-package recorded tests
// of that version have nothing to read. The per-detector check is in the recorded_test.go of each detector package.
func TestRecordedMatrix(t *testing.T) {
	m := readManifest(t)
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	progs := map[string]bool{}
	for _, e := range m.Files {
		progs[e.Prog] = true
	}
	for prog := range progs {
		dir := strings.ReplaceAll(prog, "-", "")
		src := filepath.Join("internal", "testprog", dir, "main.go")
		if _, err := os.Stat(filepath.Join(root, src)); err != nil {
			continue
		}
		exps, err := Expectations(src)
		if err != nil {
			t.Fatal(err)
		}
		if len(exps) == 0 {
			continue
		}
		for _, v := range supportedGoVersions {
			found := false
			for _, e := range m.Files {
				if e.Prog == prog && e.Unavailable == "" && strings.HasPrefix(e.Go, v+".") {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: sem perfil gravado em %s para a matriz do detector", prog, v)
			}
		}
	}
}

// contains reports whether s has v.
func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
