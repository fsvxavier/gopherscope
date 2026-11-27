// File subtype_test.go checks the catalog entries by subtype (RFC-0015 §10.1, 2026-11-26): a finding whose subtype has its own
// entry renders with it, and the golden files of cpu.hot_path/data_structure hold the text in both languages.

package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// subtypeFinding is a cpu.hot_path finding of the data_structure subtype: the share of CPU in low-level runtime work charged
// to a user location, as the cpu rule of RFC-0004 §5 R1 reports it.
func subtypeFinding(conf Confidence) Finding {
	return Finding{
		Code:        "cpu.hot_path",
		Subtype:     "data_structure",
		Severity:    SeverityMedium,
		Confidence:  conf,
		Attribution: AttributionUser,
		Evidence:    []Evidence{{Metric: "cum_share", Value: 0.35, Unit: "ratio", Threshold: 0.30, WindowNS: 10e9}},
	}
}

// TestSubtypeTitles checks the title of the subtype in both languages, from the evidence of the finding.
func TestSubtypeTitles(t *testing.T) {
	cases := map[string]string{
		"pt-BR": "Estrutura de dados consome 35% da CPU",
		"en-US": "Data structure work uses 35% of the CPU",
	}
	for lang, want := range cases {
		tx, err := RenderText(subtypeFinding(ConfidenceHigh), lang)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		if tx.Title != want || tx.Runbook != "cpu-hot-path" {
			t.Fatalf("%s: título %q, guia %q; quer %q, cpu-hot-path", lang, tx.Title, tx.Runbook, want)
		}
	}
}

// TestSubtypeFallback checks that a subtype without its own entry falls back to the entry of the code.
func TestSubtypeFallback(t *testing.T) {
	f := subtypeFinding(ConfidenceHigh)
	f.Subtype = "no_such_subtype"
	tx, err := RenderText(f, "pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	if tx.Title != "Função consome 35% da CPU" {
		t.Fatalf("título = %q; quer o do código cpu.hot_path", tx.Title)
	}
}

// TestSubtypeGolden compares the full text of the data_structure subtype with testdata/text/subtypes in both languages and
// the three confidences. Run with -update to rewrite the files, and review them by hand before committing.
func TestSubtypeGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text", "subtypes")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range langs {
		for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
			tx, err := RenderText(subtypeFinding(conf), lang)
			if err != nil {
				t.Fatalf("%s %s: %v", lang, conf, err)
			}
			text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
			path := filepath.Join(dir, "cpu.hot_path.data_structure."+lang+"."+string(conf)+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Errorf("read golden %s: %v", path, err)
				continue
			}
			if string(want) != text {
				t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
			}
		}
	}
}

// retainersFinding is a mem.leak finding of the retainers subtype: one portrait, with the largest retainers as its evidence
// (RFC-0005 §6, PRJ-04 §6 rule 2).
func retainersFinding(conf Confidence) Finding {
	return Finding{
		Code:        "mem.leak",
		Subtype:     "retainers",
		Severity:    SeverityInfo,
		Confidence:  conf,
		Attribution: AttributionUser,
		Evidence: []Evidence{
			{Metric: "inuse_retained", Value: 50 << 20, Unit: "bytes"},
			{Metric: "inuse_retained", Value: 20 << 20, Unit: "bytes"},
		},
	}
}

// growthWords are the words that would say that memory grows from one portrait to the next, in any language.
var growthWords = []string{"cresc", "grow", "a mais", "more between", "crec", "de más"}

// TestRetainersTitles checks the title of the retainers subtype in both languages, and that the text of a single portrait
// never says that memory grows (PRJ-04 §6 rule 2).
func TestRetainersTitles(t *testing.T) {
	cases := map[string]string{
		"pt-BR": "Maior retentor de memória em uso: 50 MiB",
		"en-US": "Largest memory retainer in use: 50 MiB",
		"es-ES": "Mayor retenedor de memoria en uso: 50 MiB",
	}
	for lang, want := range cases {
		tx, err := RenderText(retainersFinding(ConfidenceLow), lang)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		if tx.Title != want || tx.Runbook != "mem-leak" {
			t.Fatalf("%s: título %q, guia %q; quer %q, mem-leak", lang, tx.Title, tx.Runbook, want)
		}
		all := tx.Title + " " + tx.Why + " " + tx.Fix
		for _, w := range growthWords {
			if strings.Contains(all, w) {
				t.Errorf("%s: o texto de um retrato contém %q: %q", lang, w, all)
			}
		}
	}
}

// TestRetainersGolden compares the full text of the retainers subtype with testdata/text/subtypes in both languages and the
// three confidences. Run with -update to rewrite the files, and review them by hand before committing.
func TestRetainersGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text", "subtypes")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range langs {
		for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
			tx, err := RenderText(retainersFinding(conf), lang)
			if err != nil {
				t.Fatalf("%s %s: %v", lang, conf, err)
			}
			text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
			path := filepath.Join(dir, "mem.leak.retainers."+lang+"."+string(conf)+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Errorf("read golden %s: %v", path, err)
				continue
			}
			if string(want) != text {
				t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
			}
		}
	}
}

// churnFinding is a mem.alloc_churn finding of the given subtype: a site with 0.15 of the allocation and 0.02 kept, in a window of
// 60 s when windowed is set, and since the process started otherwise (RFC-0005 §5 R2; RFC-0015 §10.1, 2026-11-26).
func churnFinding(subtype string, windowed bool) Finding {
	var window int64
	if windowed {
		window = 60e9
	}
	return Finding{
		Code:        "mem.alloc_churn",
		Subtype:     subtype,
		Severity:    SeverityMedium,
		Confidence:  ConfidenceHigh,
		Attribution: AttributionUser,
		Evidence: []Evidence{
			{Metric: "alloc_space", Value: 150 << 20, Unit: "bytes", Threshold: 1 << 30 / 10, WindowNS: window},
			{Metric: "alloc_share", Value: 0.15, Unit: "ratio", Threshold: 0.10},
			{Metric: "retained_ratio", Value: 0.02, Unit: "ratio", Threshold: 0.05},
		},
	}
}

// churnSubtypes are the subtypes of mem.alloc_churn with their own catalog entries (RFC-0005 §5 R2).
var churnSubtypes = []string{"growslice", "bytes_string_conv", "pool"}

// TestChurnSubtypeGolden compares the text of each subtype of mem.alloc_churn with testdata/text/subtypes, in both languages, with
// high confidence. Run with -update to rewrite the files, and review them by hand before committing.
func TestChurnSubtypeGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text", "subtypes")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, sub := range churnSubtypes {
		for _, lang := range langs {
			tx, err := RenderText(churnFinding(sub, true), lang)
			if err != nil {
				t.Fatalf("%s %s: %v", sub, lang, err)
			}
			text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
			path := filepath.Join(dir, "mem.alloc_churn."+sub+"."+lang+".high.golden")
			if *update {
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Errorf("read golden %s: %v", path, err)
				continue
			}
			if string(want) != text {
				t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
			}
		}
	}
}

// TestChurnWindowText checks that the text of mem.alloc_churn says which period the allocation counts: the window of the pair, or
// the start of the process when there is one portrait (RFC-0005 §5 R2).
func TestChurnWindowText(t *testing.T) {
	cases := []struct {
		lang     string
		windowed bool
		want     string
	}{
		{"pt-BR", true, "na janela da medição"},
		{"pt-BR", false, "desde o início do processo"},
		{"en-US", true, "over the measurement window"},
		{"en-US", false, "since the process started"},
	}
	for _, c := range cases {
		tx, err := RenderText(churnFinding("pool", c.windowed), c.lang)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(tx.Why, c.want) {
			t.Errorf("%s windowed=%v: texto %q sem %q", c.lang, c.windowed, tx.Why, c.want)
		}
	}
}

// regexWarmupFinding is a cpu.regex_compile finding of the warmup subtype: a compilation in a profile taken during warm-up, with low
// confidence (RFC-0004 §5 R3, R11). It has its own entry because compiling at start-up is the expected use (PRJ-04 §6 rule 4).
func regexWarmupFinding() Finding {
	return Finding{
		Code:        "cpu.regex_compile",
		Subtype:     "warmup",
		Severity:    SeverityMedium,
		Confidence:  ConfidenceLow,
		Location:    Location{Function: "app/h.Handle", Package: "app/h", File: "h.go", Line: 4},
		Attribution: AttributionUser,
		Profile:     string(KindCPU),
		Evidence:    []Evidence{{Metric: "share", Value: 0.03, Unit: "ratio", Threshold: 0.02, WindowNS: 10e9}},
	}
}

// TestWarmupGolden compares the text of the warmup subtype of cpu.regex_compile with testdata/text/subtypes in both languages. Run
// with -update to rewrite the files, and review them by hand before committing.
func TestWarmupGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text", "subtypes")
	for _, lang := range langs {
		tx, err := RenderText(regexWarmupFinding(), lang)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
		path := filepath.Join(dir, "cpu.regex_compile.warmup."+lang+".low.golden")
		if *update {
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read golden %s: %v", path, err)
			continue
		}
		if string(want) != text {
			t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
		}
	}
}
