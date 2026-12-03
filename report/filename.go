// File filename.go builds the name of an exported file, the R7 rule of RFC-0011 §5, which keeps the service name to safe characters
// so that it can go into the Content-Disposition header.

package report

import (
	"strings"
)

// FileName returns the name of the file that carries r in the format ext (RFC-0011 §5 R7): gopherscope-<service>-<AAAAMMDD-HHMMSS>-INTERNO.<ext>.
// The service keeps only lowercase letters, digits and single hyphens, so a path or a quote in its name cannot reach the header;
// an empty service is "unknown", and a longer one is cut to maxServiceSlug bytes. The instant is the end of the session in UTC (DER-02 §2).
// Example: a service "Pay/../Svc 01" that ends at 2026-11-23T10:20:30Z with ext "csv" gives
// "gopherscope-pay-svc-01-20261123-102030-INTERNO.csv".
func FileName(r *Report, ext string) string {
	svc := slug(r.Session.Service)
	if svc == "" {
		svc = "unknown"
	}
	return "gopherscope-" + svc + "-" + r.Session.FinishedAt.UTC().Format("20060102-150405") + "-INTERNO." + ext
}

// maxServiceSlug bounds the service part of the name, so a long service name cannot grow the Content-Disposition header (review B1
// of PR #64, RFC-0011 §10.1).
const maxServiceSlug = 64

// slug lowercases s and keeps its ASCII letters and digits; every other run of characters becomes one hyphen, and there is no
// hyphen at the start or the end.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(s) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := b.String()
	if len(out) > maxServiceSlug {
		out = out[:maxServiceSlug]
	}
	return strings.TrimSuffix(out, "-")
}
