// File filename_test.go tests FileName, the export file name of RFC-0011 §5 R7.

package report

import (
	"strings"
	"testing"
	"time"
)

// TestFileName is R7: the service is reduced to lowercase letters, digits and hyphens, the instant is the end of the session in UTC,
// and an empty service becomes "unknown".
func TestFileName(t *testing.T) {
	end := time.Date(2026, 11, 23, 10, 20, 30, 0, time.UTC)
	cases := []struct {
		name, service, want string
	}{
		{"caminho e espaço", "Pay/../Svc 01", "gopherscope-pay-svc-01-20261123-102030-INTERNO.csv"},
		{"vazio", "", "gopherscope-unknown-20261123-102030-INTERNO.csv"},
		{"só símbolos", "\"; rm -rf", "gopherscope-rm-rf-20261123-102030-INTERNO.csv"},
		{"CR e LF", "a\r\nSet-Cookie: x=1", "gopherscope-a-set-cookie-x-1-20261123-102030-INTERNO.csv"},
		{"unicode", "pagamentos-ação", "gopherscope-pagamentos-a-o-20261123-102030-INTERNO.csv"},
		{"só unicode", "日本語", "gopherscope-unknown-20261123-102030-INTERNO.csv"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &Report{Session: Session{Service: c.service, FinishedAt: end}}
			if got := FileName(r, "csv"); got != c.want {
				t.Errorf("FileName(%q) = %q, want %q", c.service, got, c.want)
			}
		})
	}
}

// TestFileNameInstantInUTC checks that a session that ends at another offset is named by its UTC instant (DER-02 §2).
func TestFileNameInstantInUTC(t *testing.T) {
	local := time.FixedZone("UTC-3", -3*60*60)
	end := time.Date(2026, 11, 23, 7, 20, 30, 0, local) // 10:20:30 UTC
	r := &Report{Session: Session{Service: "svc", FinishedAt: end}}
	want := "gopherscope-svc-20261123-102030-INTERNO.json"
	if got := FileName(r, "json"); got != want {
		t.Errorf("FileName = %q, want %q", got, want)
	}
}

// TestFileNameLongService checks that the service part is cut to maxServiceSlug, with no hyphen left at the cut (review B1 of PR #64).
func TestFileNameLongService(t *testing.T) {
	for _, svc := range []string{strings.Repeat("a", 5000), strings.Repeat("a", maxServiceSlug-1) + "-bbb"} {
		got := slug(svc)
		if len(got) > maxServiceSlug || strings.HasSuffix(got, "-") {
			t.Errorf("slug(%d bytes) = %q (%d bytes), want at most %d and no trailing hyphen", len(svc), got, len(got), maxServiceSlug)
		}
	}
}
