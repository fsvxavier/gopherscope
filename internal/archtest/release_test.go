// File release_test.go freezes what the v1.0.0 promises (BE-F4-008, PRJ-01 §6, PRJ-03 §4): the CSV columns of DER-02 §5, the codes
// of the catalog (api/codes.txt), the modules of the release (no replace in a published go.mod, one root version for every
// satellite), and the public docs without open markers.

package archtest

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/render/csv"
)

// frozenColumns are the 18 columns of DER-02 §5, in order. The order and the names are a contract (PRJ-03/FR-050, ADR-0010).
var frozenColumns = [18]string{
	"session_id", "service", "finished_at", "code", "subtype", "severity", "confidence", "function", "file", "line",
	"attribution", "profile", "metric", "value", "unit", "threshold", "title", "fix",
}

// TestCSVColumnsFrozen checks that the header of the findings CSV is the frozen list of DER-02 §5, in order.
func TestCSVColumnsFrozen(t *testing.T) {
	if csv.Columns != frozenColumns {
		t.Fatalf("csv.Columns = %v\nwant DER-02 §5 = %v", csv.Columns, frozenColumns)
	}
}

// TestCodesFrozen checks that the codes of the three language catalogs are the list in api/codes.txt. A new code is a change of
// the public surface: it enters the list in the same PR, with its justification.
func TestCodesFrozen(t *testing.T) {
	want := readLines(t, filepath.Join("..", "..", "api", "codes.txt"))
	for _, lang := range []string{"en-US", "pt-BR", "es-ES"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "report", "catalog", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(m))
		for k := range m {
			got = append(got, k)
		}
		sort.Strings(got)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s.json: códigos %d diferem de api/codes.txt (%d); rode make apicheck-update e justifique no PR", lang, len(got), len(want))
		}
	}
}

// satelliteGoMods are the go.mod files of the modules published with the release (ADR-0002, ADR-0017).
var satelliteGoMods = []string{
	"adapters/echo/go.mod", "adapters/echov4/go.mod", "adapters/fasthttp/go.mod", "adapters/fiber/go.mod",
	"adapters/fiberv2/go.mod", "adapters/gin/go.mod", "exporters/pdf/go.mod", "integrations/otel/go.mod", "cmd/gopherscope/go.mod",
}

// TestNoReplaceInPublishedModules checks that no published go.mod has a replace directive: a replace to ../.. makes go get fail
// for every consumer of the tag. Today every satellite has one for development; it is removed when the root v1.0.0 exists and
// the satellites require it (the release order is in BE-F4-008, Passo 7).
func TestNoReplaceInPublishedModules(t *testing.T) {
	if os.Getenv("GOPHERSCOPE_RELEASE") != "1" {
		t.Skip("passo do release: tag da raiz, depois satélites com require v1.0.0 sem replace (GOPHERSCOPE_RELEASE=1)")
	}
	re := regexp.MustCompile(`(?m)^\s*replace\s`)
	for _, gm := range satelliteGoMods {
		data, err := os.ReadFile(filepath.Join("..", "..", gm))
		if err != nil {
			t.Fatal(err)
		}
		if re.Match(data) {
			t.Errorf("%s tem diretiva replace: go get falha para quem consome a tag", gm)
		}
	}
}

// TestModulesRequireSameRoot checks that every satellite requires the same version of the root module, so one release is
// coherent across the modules.
func TestModulesRequireSameRoot(t *testing.T) {
	re := regexp.MustCompile(`github\.com/fsvxavier/gopherscope v\S+`)
	var first string
	for _, gm := range satelliteGoMods {
		data, err := os.ReadFile(filepath.Join("..", "..", gm))
		if err != nil {
			t.Fatal(err)
		}
		m := re.FindString(string(data))
		if m == "" {
			continue // a module that does not require the root is not a satellite of it
		}
		if first == "" {
			first = m
		}
		if m != first {
			t.Errorf("%s exige %q, outros exigem %q", gm, m, first)
		}
	}
	if first == "" {
		t.Fatal("nenhum satélite exige o módulo raiz")
	}
}

// openMarkers are the words that must not be in the public documentation of a release, in every language of the documents:
// English, Portuguese and Spanish (BE-F4-008, Passo 6; PR #80 uses the three variants).
var openMarkers = regexp.MustCompile(`TODO|a medir|Falta medir|por medir|\[não verificado\]|\[no verificado\]|not verified|not measured yet`)

// TestNoTODOInPublicDocs checks that the README files and docs/*.md, in all the language variants, carry no open marker.
func TestNoTODOInPublicDocs(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "README*.md"))
	if err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join("..", "..", "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, matches...)
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		line := 0
		for sc.Scan() {
			line++
			if openMarkers.MatchString(sc.Text()) {
				t.Errorf("%s:%d: marcador aberto: %s", f, line, strings.TrimSpace(sc.Text()))
			}
		}
		_ = fh.Close()
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
	}
}

// v1Header is the header of the 1.0.0 section of a CHANGELOG: the release has no date yet, so the status is the one of each
// language ("unreleased", "não publicada", "no publicada") or an ISO date.
var v1Header = regexp.MustCompile(`(?m)^## \[1\.0\.0\] - (unreleased|não publicada|no publicada|\d{4}-\d{2}-\d{2})$`)

// openF5 is the wording that says F5 is still open, in the three languages; the 1.0.0 section must not carry it once BE-F5-011 is in.
var openF5 = regexp.MustCompile(`(?i)F5 still open|F5 ainda aberta|F5 aún abierta|in progress|em andamento|en curso`)

// checkV1Section returns the problem with the 1.0.0 section of a CHANGELOG, or "" when the section is complete (BE-F5-011, Passo 1).
func checkV1Section(doc string) string {
	loc := v1Header.FindStringIndex(doc)
	if loc == nil {
		return "sem cabeçalho '## [1.0.0] - unreleased' (ou data ISO)"
	}
	sec := doc[loc[0]:]
	if p := strings.Index(sec[1:], "\n## ["); p >= 0 {
		sec = sec[:p+1] // stops at the next version, so 0.3.0 cannot satisfy the check
	}
	for _, f := range []string{"F4", "F5"} {
		if !strings.Contains(sec, f) {
			return "a seção 1.0.0 não cita " + f
		}
	}
	if m := openF5.FindString(sec); m != "" {
		return "a seção 1.0.0 ainda diz que a F5 está aberta: " + m
	}
	return ""
}

// TestChangelogHasV1WithF5 checks that the 1.0.0 section of each CHANGELOG (EN, PT, ES) cites F4 and F5 and no longer says F5 is open.
func TestChangelogHasV1WithF5(t *testing.T) {
	for _, f := range []string{"CHANGELOG.md", "CHANGELOG.pt-BR.md", "CHANGELOG.es-ES.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", f))
		if err != nil {
			t.Fatal(err)
		}
		if msg := checkV1Section(string(data)); msg != "" {
			t.Errorf("%s: %s", f, msg)
		}
	}
}

// proposedADR is the status of an ADR that is not accepted yet; the v1.0.0 is cut with every ADR accepted (ADR-0026 item 10).
const proposedADR = "🟡 Proposto"

// proposedRows returns the table rows of section "## 1." of an ADR index (up to the next "## " heading) that still carry the proposed status.
// Prose elsewhere in the file, such as §2, may cite the label without being an index row, so it is not reported.
func proposedRows(index string) []string {
	var out []string
	inIndex := false
	for _, l := range strings.Split(index, "\n") {
		if strings.HasPrefix(l, "## ") {
			inIndex = strings.HasPrefix(l, "## 1.")
			continue
		}
		if inIndex && strings.HasPrefix(l, "|") && strings.Contains(l, proposedADR) {
			out = append(out, l)
		}
	}
	return out
}

// TestNoProposedADR checks that the ADR index (Arch/ADR/README.md, §1) has no ADR with status "🟡 Proposto".
func TestNoProposedADR(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "Arch", "ADR", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Without the §1 heading proposedRows finds nothing, so the gate would pass in silence.
	if !strings.Contains(string(data), "\n## 1.") {
		t.Fatal(`Arch/ADR/README.md sem a seção "## 1."; o índice dos ADRs não foi conferido`)
	}
	for _, l := range proposedRows(string(data)) {
		t.Errorf("ADR proposto no índice: %s", strings.TrimSpace(l))
	}
}

// TestNoProposedADRDetects is the negative proof of TestNoProposedADR: a synthetic row with the proposed status is reported.
func TestNoProposedADRDetects(t *testing.T) {
	if got := proposedRows("## 1. Índice\n\n| [ADR-0099](x.md) | título | 🟡 Proposto |\n| [ADR-0001](y.md) | título | ✅ Aceito |"); len(got) != 1 {
		t.Fatalf("proposedRows encontrou %d linhas; quer 1", len(got))
	}
}

// TestNoProposedADRIgnoresProseOutsideIndex checks that the proposed label outside the §1 table (prose in §2) is not reported.
func TestNoProposedADRIgnoresProseOutsideIndex(t *testing.T) {
	doc := "## 1. Índice\n\n| [ADR-0001](x.md) | título | ✅ Aceito |\n\n## 2. Decisões\n\nTexto citando 🟡 Proposto fora da tabela.\n"
	if got := proposedRows(doc); len(got) != 0 {
		t.Fatalf("proposedRows reportou %d linhas fora da §1; quer 0", len(got))
	}
}

// readLines returns the non-empty lines of a file.
func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}
