// File location_test.go checks the location sentence that Localize adds to the fix (RFC-0015 §10.1, 2026-11-27): the
// three languages, the missing parts, the sanitizing of the profile values and the single addition.

package report

import (
	"strings"
	"testing"
)

// TestLocationText checks the sentence of each language with the function and the file, without the line, and with
// only one of them.
func TestLocationText(t *testing.T) {
	full := Location{Function: "pedidos.(*Servico).Total", File: "/home/dev/app/pedidos/servico.go", Line: 88}
	cases := []struct {
		lang string
		loc  Location
		want string
	}{
		{"pt-BR", full, "Local: pedidos.(*Servico).Total (servico.go:88)."},
		{"en-US", full, "Location: pedidos.(*Servico).Total (servico.go:88)."},
		{"es-ES", full, "Ubicación: pedidos.(*Servico).Total (servico.go:88)."},
		{"pt-BR", Location{Function: "main.defect", File: "main.go"}, "Local: main.defect (main.go)."},
		{"en-US", Location{Function: "main.defect"}, "Location: main.defect."},
		{"es-ES", Location{File: `C:\app\main.go`, Line: 3}, "Ubicación: main.go."},
		{"pt-BR", Location{}, ""},
		{"en-US", Location{Line: 9}, ""},
	}
	for _, c := range cases {
		if got := locationText(c.lang, c.loc); got != c.want {
			t.Errorf("locationText(%s, %+v) = %q, want %q", c.lang, c.loc, got, c.want)
		}
	}
}

// TestLocationTextUnknownLang checks that an unknown language falls back to the default one, as the other texts do.
func TestLocationTextUnknownLang(t *testing.T) {
	if got := locationText("xx-XX", Location{Function: "f"}); got != "Local: f." {
		t.Errorf("unknown language gave %q, want the pt-BR sentence", got)
	}
}

// TestSanitizeLocation checks that control and bidirectional characters are removed and that a long value is cut to
// maxLocationRunes runes, ending in "…".
func TestSanitizeLocation(t *testing.T) {
	cases := map[string]string{
		"main.f":                "main.f",
		"a\nb\tc\x00d":          "abcd",
		"x\u202eevil\u2066":     "xevil",
		"p\u2028q\u2029r":       "pqr",
		"  spaced  ":            "spaced",
		"\u200bzero\u200cwidth": "zerowidth",
	}
	for in, want := range cases {
		if got := sanitizeLocation(in); got != want {
			t.Errorf("sanitizeLocation(%q) = %q, want %q", in, got, want)
		}
	}
	exact := strings.Repeat("é", maxLocationRunes)
	if got := sanitizeLocation(exact); got != exact {
		t.Error("a value of exactly maxLocationRunes runes was changed")
	}
	long := strings.Repeat("é", maxLocationRunes+1)
	got := sanitizeLocation(long)
	if want := strings.Repeat("é", maxLocationRunes-1) + "…"; got != want {
		t.Errorf("long value = %q (%d runes), want %d runes ending in …", got, len([]rune(got)), maxLocationRunes)
	}
}

// TestBaseName checks that only the last element of a path with either separator reaches the text.
func TestBaseName(t *testing.T) {
	cases := map[string]string{
		"/home/dev/app/main.go": "main.go",
		`C:\work\app\main.go`:   "main.go",
		"main.go":               "main.go",
		"/":                     "",
		"":                      "",
	}
	for in, want := range cases {
		if got := baseName(in); got != want {
			t.Errorf("baseName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestLocalizeAddsLocation checks that Localize adds the sentence once, after the template text, and that a finding
// without a location gets nothing added. The profile values are data: a name with markup stays text.
func TestLocalizeAddsLocation(t *testing.T) {
	const hostile = "<script>alert(1)</script> \"x\" \u202e"
	withLoc := syntheticFinding("cpu.gc_pressure")
	withLoc.Location = Location{Function: hostile, File: "/srv/" + hostile + ".go", Line: 31}
	noLoc := syntheticFinding("cpu.gc_pressure")
	noLoc.Location = Location{}
	for _, lang := range []string{"pt-BR", "en-US", "es-ES"} {
		r := &Report{Findings: []Finding{withLoc, noLoc}}
		r.Localize(lang)
		sentence := locationText(lang, withLoc.Location)
		fix := r.Findings[0].Fix
		if !strings.HasSuffix(fix, " "+sentence) {
			t.Fatalf("%s: fix %q does not end with the location %q", lang, fix, sentence)
		}
		if strings.Contains(fix, "\u202e") || strings.Contains(fix, "/srv/") {
			t.Errorf("%s: fix %q keeps a bidi mark or the absolute path", lang, fix)
		}
		if !strings.Contains(fix, "<script>alert(1)</script>") {
			t.Errorf("%s: the markup of the profile value was changed here; the output format escapes it", lang)
		}
		r.Localize(lang)
		if got := r.Findings[0].Fix; got != fix {
			t.Errorf("%s: a second Localize changed the fix:\n%q\n%q", lang, fix, got)
		}
		if strings.Contains(r.Findings[1].Fix, "Local") || strings.Contains(r.Findings[1].Fix, "Location") || strings.Contains(r.Findings[1].Fix, "Ubicación") {
			t.Errorf("%s: a finding without location got a location sentence: %q", lang, r.Findings[1].Fix)
		}
	}
}
