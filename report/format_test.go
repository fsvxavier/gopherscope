// File format_test.go checks the number formatting of RFC-0015 §5 R3 in both languages: the T2 table, the
// unit choice of value and the sign rules.

package report

import (
	"math"
	"testing"
)

// TestFormat checks each formatting function against the RFC-0015 §9 T2 table, in pt-BR and en-US.
func TestFormat(t *testing.T) {
	pt, en := newNumberFormat("pt-BR"), newNumberFormat("en-US")
	cases := []struct {
		name       string
		got        func(numberFormat) string
		ptBR, enUS string
	}{
		{"bytes GiB", func(f numberFormat) string { return f.bytes(1288490188) }, "1,2 GiB", "1.2 GiB"},
		{"bytes under 1024", func(f numberFormat) string { return f.bytes(1023) }, "1023 B", "1023 B"},
		{"bytes 1 KiB", func(f numberFormat) string { return f.bytes(1024) }, "1 KiB", "1 KiB"},
		{"bytes zero", func(f numberFormat) string { return f.bytes(0) }, "0 B", "0 B"},
		{"bytes negative", func(f numberFormat) string { return f.bytes(-1024) }, "-1 KiB", "-1 KiB"},
		{"dur ms", func(f numberFormat) string { return f.dur(350000000) }, "350 ms", "350 ms"},
		{"dur min", func(f numberFormat) string { return f.dur(90000000000) }, "1,5 min", "1.5 min"},
		{"dur zero", func(f numberFormat) string { return f.dur(0) }, "0 ns", "0 ns"},
		{"dur negative", func(f numberFormat) string { return f.dur(-350000000) }, "-350 ms", "-350 ms"},
		{"bytes below the MiB boundary", func(f numberFormat) string { return f.bytes(1048000) }, "1023 KiB", "1023 KiB"},
		{"bytes MiB boundary", func(f numberFormat) string { return f.bytes(1048575) }, "1 MiB", "1 MiB"},
		{"dur below the second boundary", func(f numberFormat) string { return f.dur(999000000) }, "999 ms", "999 ms"},
		{"dur second boundary", func(f numberFormat) string { return f.dur(999999999) }, "1 s", "1 s"},
		{"dur minute boundary", func(f numberFormat) string { return f.dur(59999999999) }, "1 min", "1 min"},
		{"pct", func(f numberFormat) string { return f.pct(0.4213) }, "42%", "42%"},
		{"pct one decimal", func(f numberFormat) string { return f.pct(0.035) }, "3,5%", "3.5%"},
		{"pct under 0.1", func(f numberFormat) string { return f.pct(0.0004) }, "< 0,1%", "< 0.1%"},
		{"pct zero", func(f numberFormat) string { return f.pct(0) }, "0%", "0%"},
		{"pct negative", func(f numberFormat) string { return f.pct(-0.05) }, "-5%", "-5%"},
		{"pct negative tiny", func(f numberFormat) string { return f.pct(-0.0004) }, "> -0,1%", "> -0.1%"},
		{"count", func(f numberFormat) string { return f.count(12345) }, "12.345", "12,345"},
		{"count negative", func(f numberFormat) string { return f.count(-12345) }, "-12.345", "-12,345"},
		{"cores fraction", func(f numberFormat) string { return f.cores(1.73) }, "1,7 núcleo", "1.7 cores"},
		{"cores two", func(f numberFormat) string { return f.cores(2) }, "2 núcleos", "2 cores"},
		{"cores one", func(f numberFormat) string { return f.cores(1) }, "1 núcleo", "1 core"},
		{"cores zero", func(f numberFormat) string { return f.cores(0) }, "0 núcleo", "0 cores"},
		{"cores negative", func(f numberFormat) string { return f.cores(-1.73) }, "-1,7 núcleo", "-1.7 cores"},
		{"rate", func(f numberFormat) string { return f.rate(840) }, "840 por segundo", "840 per second"},
		{"rate negative", func(f numberFormat) string { return f.rate(-840) }, "-840 por segundo", "-840 per second"},
	}
	for _, tc := range cases {
		if got := tc.got(pt); got != tc.ptBR {
			t.Errorf("%s pt-BR = %q, want %q", tc.name, got, tc.ptBR)
		}
		if got := tc.got(en); got != tc.enUS {
			t.Errorf("%s en-US = %q, want %q", tc.name, got, tc.enUS)
		}
	}
}

// TestValueByUnit checks that value picks the function named by the Evidence unit (RFC-0015 §5 R3).
func TestValueByUnit(t *testing.T) {
	f := newNumberFormat("en-US")
	cases := []struct {
		e    Evidence
		want string
	}{
		{Evidence{Unit: "ratio", Value: 0.4213}, "42%"},
		{Evidence{Unit: "nanoseconds", Value: 350000000}, "350 ms"},
		{Evidence{Unit: "bytes", Value: 1288490188}, "1.2 GiB"},
		{Evidence{Unit: "count", Value: 12345}, "12,345"},
	}
	for _, tc := range cases {
		got, err := f.value(tc.e)
		if err != nil || got != tc.want {
			t.Errorf("value(%s) = %q, %v; want %q", tc.e.Unit, got, err, tc.want)
		}
	}
}

// TestValueUnknownUnit checks that a unit without a text format is an error, so it never reaches a text.
func TestValueUnknownUnit(t *testing.T) {
	if _, err := newNumberFormat("pt-BR").value(Evidence{Unit: "furlongs", Value: 1}); err == nil {
		t.Error("value with an unknown unit returned no error")
	}
}

// TestValueNonFinite checks that NaN and infinite values are errors: converting them to int64 is undefined and
// would print a made-up number.
func TestValueNonFinite(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := newNumberFormat("pt-BR").value(Evidence{Metric: "m", Unit: "bytes", Value: v}); err == nil {
			t.Errorf("value(%v) returned no error", v)
		}
	}
}

// TestWindowPct checks the share of the window that a wait time takes: delay / W, in RFC-0006 §5 R4 (review M2).
// The function is reached through a template, so a missing function shows as a failed parse.
func TestWindowPct(t *testing.T) {
	cases := []struct {
		name    string
		e       Evidence
		want    map[string]string
		wantErr bool
	}{
		{"2.5 s in a 30 s window", Evidence{Unit: "nanoseconds", Value: 2.5e9, WindowNS: 30e9},
			map[string]string{"pt-BR": "8,3%", "en-US": "8.3%", "es-ES": "8,3%"}, false},
		{"more waiting than window", Evidence{Unit: "nanoseconds", Value: 4.5e10, WindowNS: 3e10},
			map[string]string{"pt-BR": "150%", "en-US": "150%", "es-ES": "150%"}, false},
		{"no window", Evidence{Unit: "nanoseconds", Value: 2.5e9}, nil, true},
		{"not a time", Evidence{Unit: "bytes", Value: 2.5e9, WindowNS: 30e9}, nil, true},
	}
	for _, tc := range cases {
		for _, lang := range langs {
			tmpl, err := compileText(lang, "probe", "{{windowPct .Primary}}")
			if err != nil {
				t.Fatalf("windowPct is not a template function in %s: %v", lang, err)
			}
			got, err := renderWith(tmpl, Finding{Code: "conc.mutex_contention", Evidence: []Evidence{tc.e}})
			if tc.wantErr {
				if err == nil {
					t.Errorf("%s %s: got %q, want an error", tc.name, lang, got)
				}
				continue
			}
			if err != nil || got != tc.want[lang] {
				t.Errorf("%s %s: got %q, %v; want %q", tc.name, lang, got, err, tc.want[lang])
			}
		}
	}
}

// TestExportedFormats checks the exported formatters against the rules of RFC-0015 §5 R3 and the unit dispatch of FormatValue.
func TestExportedFormats(t *testing.T) {
	cases := []struct{ got, want string }{
		{FormatBytes("en-US", 1288490188), "1.2 GiB"},
		{FormatBytes("pt-BR", 1024), "1 KiB"},
		{FormatDuration("pt-BR", 350000000), "350 ms"},
		{FormatDuration("en-US", 1500000000), "1.5 s"},
		{FormatPercent("pt-BR", 0.035), "3,5%"},
		{FormatPercent("en-US", 0.4213), "42%"},
		{FormatCount("pt-BR", 12345), "12.345"},
		{FormatCount("en-US", 12345), "12,345"},
	}
	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("case %d: got %q, want %q", i, c.got, c.want)
		}
	}
	for _, e := range []Evidence{
		{Unit: "ratio", Value: 0.4213}, {Unit: "bytes", Value: 1024}, {Unit: "nanoseconds", Value: 2e9}, {Unit: "count", Value: 7},
	} {
		if _, err := FormatValue("pt-BR", e); err != nil {
			t.Errorf("FormatValue(%s): %v", e.Unit, err)
		}
	}
	if _, err := FormatValue("pt-BR", Evidence{Unit: "outra", Value: 1}); err == nil {
		t.Error("an unknown unit must fail")
	}
	if _, err := FormatValue("pt-BR", Evidence{Unit: "ratio", Value: math.NaN()}); err == nil {
		t.Error("a NaN value must fail")
	}
}

// TestFormatSpanish checks the es-ES table of RFC-0015 R3 and ADR-0025: the decimal mark is the comma and the thousands
// separator the dot, as in pt-BR, and cores take the plural from 1.7 up, as Spanish does.
func TestFormatSpanish(t *testing.T) {
	es := newNumberFormat("es-ES")
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"bytes GiB", es.bytes(1288490188), "1,2 GiB"},
		{"dur min", es.dur(90000000000), "1,5 min"},
		{"pct one decimal", es.pct(0.035), "3,5%"},
		{"pct under 0.1", es.pct(0.0004), "< 0,1%"},
		{"count", es.count(12345), "12.345"},
		{"count negative", es.count(-12345), "-12.345"},
		{"cores fraction plural", es.cores(1.73), "1,7 núcleos"},
		{"cores one", es.cores(1), "1 núcleo"},
		{"cores zero", es.cores(0), "0 núcleos"},
		{"rate", es.rate(840), "840 por segundo"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s es-ES = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	if got, _ := FormatValue("es-ES", Evidence{Unit: "ratio", Value: 0.035}); got != "3,5%" {
		t.Errorf("FormatValue es-ES ratio = %q, want 3,5%%", got)
	}
}
