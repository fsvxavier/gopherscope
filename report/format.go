// File format.go formats the numbers of a humanized text by language (RFC-0015 §5 R3): bytes, durations,
// fractions, counts, cores, rates and shares of a window. Its functions reach the catalog templates through funcs,
// so a number in a text always comes from this table and never from the model itself.

package report

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"text/template"
)

// localeFormat holds the separators and the words of one language.
type localeFormat struct {
	decimal, thousands string
	coresOne           string
	coresMany          string
	perSecond          string
	// singularBelowTwo is true when a fractional count of cores takes the singular noun (pt-BR: "1,7 núcleo").
	singularBelowTwo bool
}

// ptLocale is the pt-BR table: comma as decimal mark and dot as thousands separator.
var ptLocale = localeFormat{
	decimal: ",", thousands: ".", coresOne: "núcleo", coresMany: "núcleos",
	perSecond: "por segundo", singularBelowTwo: true,
}

// enLocale is the en-US table: dot as decimal mark and comma as thousands separator.
var enLocale = localeFormat{
	decimal: ".", thousands: ",", coresOne: "core", coresMany: "cores", perSecond: "per second",
}

// esLocale is the es-ES table (ADR-0025): comma as decimal mark and dot as thousands separator, as pt-BR. Spanish takes
// the plural after 1, fractions included ("1,7 núcleos"), so the singular is only for exactly 1.
var esLocale = localeFormat{
	decimal: ",", thousands: ".", coresOne: "núcleo", coresMany: "núcleos", perSecond: "por segundo",
}

// durUnits are the duration units, from the largest to the smallest.
var durUnits = []struct {
	size float64
	name string
}{{60e9, "min"}, {1e9, "s"}, {1e6, "ms"}, {1e3, "µs"}, {1, "ns"}}

// byteUnits are the IEC byte units above B.
var byteUnits = []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}

// numberFormat formats numbers for one language.
type numberFormat struct {
	loc localeFormat
}

// newNumberFormat returns the formatter of lang. pt-BR is the default table, used for any language the catalog does not
// have, as RFC-0015 §6 asks for unsupported languages.
func newNumberFormat(lang string) numberFormat {
	switch resolveLang(lang) {
	case enUS:
		return numberFormat{loc: enLocale}
	case esES:
		return numberFormat{loc: esLocale}
	}
	return numberFormat{loc: ptLocale}
}

// funcs returns the FuncMap of the catalog templates for this language (RFC-0015 §4.2, R3).
func (f numberFormat) funcs() template.FuncMap {
	return template.FuncMap{
		"value": f.value, "bytes": f.bytes, "dur": f.dur, "pct": f.pct,
		"count": f.count, "cores": f.cores, "rate": f.rate, "windowPct": f.windowPct,
	}
}

// value formats an Evidence with the function its Unit names (RFC-0015 §5 R3): bytes, nanoseconds (dur),
// ratio (pct) or count. Any other unit is an error, so an unknown unit cannot reach a text.
func (f numberFormat) value(e Evidence) (string, error) {
	if math.IsNaN(e.Value) || math.IsInf(e.Value, 0) {
		return "", fmt.Errorf("report: evidence %q has a non-finite value", e.Metric)
	}
	switch e.Unit {
	case "bytes":
		return f.bytes(int64(math.Round(e.Value))), nil
	case "nanoseconds":
		return f.dur(int64(math.Round(e.Value))), nil
	case "ratio":
		return f.pct(e.Value), nil
	case "count":
		return f.count(int64(math.Round(e.Value))), nil
	}
	return "", fmt.Errorf("report: unit %q has no text format", e.Unit)
}

// bytes formats a byte count with IEC units. Below 1024 it is the exact count of B; from 1024 up it takes the
// largest unit where the rounded value is below 1024, so 1048575 is "1 MiB", not "1024 KiB" (RFC-0015 R3).
// Example: bytes(1288490188) is "1,2 GiB" in pt-BR and "1.2 GiB" in en-US.
func (f numberFormat) bytes(n int64) string {
	sign := ""
	a := uint64(n)
	if n < 0 {
		sign = "-"
		a = uint64(-n) // the wrap-around of -math.MinInt64 is the correct magnitude
	}
	if a < 1024 {
		return sign + strconv.FormatUint(a, 10) + " B"
	}
	v := float64(a)
	i := -1
	for math.Round(v) >= 1024 && i < len(byteUnits)-1 {
		v /= 1024
		i++
	}
	return sign + f.num(v, false) + " " + byteUnits[i]
}

// dur formats a duration in the largest unit where it is at least 1: min, s, ms, µs or ns. A value that rounds up to
// the size of the next unit is shown in that unit, so 999999999 ns is "1 s" and not "1000 ms" (RFC-0015 R3).
// Example: dur(350000000) is "350 ms" in both languages.
func (f numberFormat) dur(ns int64) string {
	sign := ""
	v := float64(ns)
	if v < 0 {
		sign = "-"
		v = -v
	}
	for i, u := range durUnits {
		if v >= u.size {
			if i > 0 && math.Round(v/u.size) >= durUnits[i-1].size/u.size {
				u = durUnits[i-1]
			}
			return sign + f.num(v/u.size, false) + " " + u.name
		}
	}
	return "0 ns"
}

// pct formats a fraction as a percentage: an integer from 10% up, one decimal below that, "< 0,1%" for
// positive values under 0.1%, and "> -0,1%" for negative ones. Example: pct(0.035) is "3,5%" in pt-BR.
func (f numberFormat) pct(r float64) string {
	if r == 0 {
		return "0%"
	}
	sign := ""
	if r < 0 {
		sign = "-"
		r = -r
	}
	p := r * 100
	if p < 0.1 {
		if sign == "" {
			return "< " + f.num(0.1, false) + "%"
		}
		return "> -" + f.num(0.1, false) + "%"
	}
	return sign + f.num(p, true) + "%"
}

// windowPct formats a wait time as the share of its window it takes, delay / W (RFC-0006 §5 R4, RFC-0015 R5). A wait
// is summed over goroutines, so the share can pass 100%. It fails for a unit other than nanoseconds, for a missing
// window and for a non-finite value, since a share without a window means nothing. Example: a 2.5 s wait in a 30 s
// window is "8,3%" in pt-BR and "8.3%" in en-US.
func (f numberFormat) windowPct(e Evidence) (string, error) {
	if math.IsNaN(e.Value) || math.IsInf(e.Value, 0) || e.Unit != "nanoseconds" || e.WindowNS <= 0 {
		return "", fmt.Errorf("report: evidence %q has no share of a window", e.Metric)
	}
	return f.pct(e.Value / float64(e.WindowNS)), nil
}

// count formats an integer with the thousands separator of the language. Example: count(12345) is "12.345" in pt-BR.
func (f numberFormat) count(n int64) string {
	s := strconv.FormatInt(n, 10)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign = "-"
		s = s[1:]
	}
	return sign + f.group(s)
}

// cores formats a number of CPU cores per second of window. In pt-BR the singular noun is used below 2; in en-US
// the plural is used except for exactly 1. Example: cores(1.73) is "1,7 núcleo" in pt-BR and "1.7 cores" in en-US.
func (f numberFormat) cores(c float64) string {
	sign := ""
	if c < 0 {
		sign = "-"
		c = -c
	}
	rounded := math.Round(c*10) / 10
	singular := rounded == 1
	if f.loc.singularBelowTwo {
		singular = rounded < 2
	}
	word := f.loc.coresMany
	if singular {
		word = f.loc.coresOne
	}
	return sign + f.num(c, false) + " " + word
}

// rate formats an event rate per second of window. Example: rate(840) is "840 por segundo" in pt-BR.
func (f numberFormat) rate(r float64) string {
	sign := ""
	if r < 0 {
		sign = "-"
		r = -r
	}
	return sign + f.num(r, true) + " " + f.loc.perSecond
}

// num formats a value of 0 or more: an integer from 10 up, grouped when group is true, and one decimal below
// 10 with no trailing ".0". Rounding happens here only, as presentation (RFC-0015 §5 R3).
func (f numberFormat) num(v float64, group bool) string {
	if v >= 10 {
		s := strconv.FormatFloat(math.Round(v), 'f', 0, 64)
		if group {
			return f.group(s)
		}
		return s
	}
	s := strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0")
	return strings.Replace(s, ".", f.loc.decimal, 1)
}

// group inserts the thousands separator into a string of digits.
func (f numberFormat) group(digits string) string {
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(f.loc.thousands)
		}
		b.WriteRune(c)
	}
	return b.String()
}

// FormatValue formats the measurement e by the function its Unit names, in lang ("pt-BR" or "en-US"; any other language
// takes the pt-BR table, RFC-0015 §6). It is the same text the catalog gives a value, so a page or an exporter shows
// the same number. It fails for a unit with no format and for a non-finite value. Example: FormatValue("pt-BR",
// Evidence{Unit: "ratio", Value: 0.4213}) is "42%".
func FormatValue(lang string, e Evidence) (string, error) {
	return newNumberFormat(lang).value(e)
}

// FormatBytes formats a byte count with IEC units, in lang (RFC-0015 §5 R3). Example: FormatBytes("en-US", 1288490188)
// is "1.2 GiB".
func FormatBytes(lang string, n int64) string {
	return newNumberFormat(lang).bytes(n)
}

// FormatDuration formats a duration given in nanoseconds, in lang (RFC-0015 §5 R3). Example: FormatDuration("pt-BR",
// 350000000) is "350 ms".
func FormatDuration(lang string, ns int64) string {
	return newNumberFormat(lang).dur(ns)
}

// FormatPercent formats a fraction, such as 0.25 for a quarter, as a percentage in lang (RFC-0015 §5 R3). Example:
// FormatPercent("pt-BR", 0.035) is "3,5%".
func FormatPercent(lang string, r float64) string {
	return newNumberFormat(lang).pct(r)
}

// FormatCount formats an integer with the thousands separator of lang (RFC-0015 §5 R3). Example: FormatCount("pt-BR",
// 12345) is "12.345".
func FormatCount(lang string, n int64) string {
	return newNumberFormat(lang).count(n)
}
