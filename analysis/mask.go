// File mask.go replaces the values of the sensitive pprof labels with *** before any profile is read or kept (RFC-0012 §5 R5, ADR-0011,
// PRJ-07). It works on the profile itself, so the report, the view and the bytes of a download come from the same masked profile.

package analysis

import (
	"bytes"
	"strings"

	"github.com/google/pprof/profile"
)

// maskValue is what replaces the value of a sensitive label (RFC-0012 §5 R5).
const maskValue = "***"

// DefaultMaskedKeys are the label keys whose value is masked unless the caller sets others: a key that contains one of these words,
// compared without case, is sensitive (RFC-0012 §5 R5).
var DefaultMaskedKeys = []string{"user", "email", "token", "tenant", "authorization"}

// MaskLabels masks the sensitive labels of every sample of p in place (RFC-0012 §5 R5). A string label whose key contains one of keys,
// compared without case, has every value replaced by ***. A numeric label with such a key cannot be masked, so it is removed with its
// unit. A nil or empty keys masks nothing.
func MaskLabels(p *profile.Profile, keys []string) {
	if len(keys) == 0 {
		return
	}
	lower := make([]string, len(keys))
	for i, k := range keys {
		lower[i] = strings.ToLower(k)
	}
	for _, s := range p.Sample {
		for k := range s.Label {
			if sensitive(k, lower) {
				s.Label[k] = []string{maskValue}
			}
		}
		for k := range s.NumLabel {
			if sensitive(k, lower) {
				delete(s.NumLabel, k)
				delete(s.NumUnit, k)
			}
		}
	}
}

// sensitive reports whether the label key contains one of the lower-case keys, compared without case.
func sensitive(key string, lowerKeys []string) bool {
	k := strings.ToLower(key)
	for _, w := range lowerKeys {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

// MaskProfileBytes returns the pprof profile in data with its sensitive labels masked, encoded again as gzip-compressed protobuf. It
// fails when data is not a pprof profile that passes validation; the caller then decides what to keep. It is the bytes that a raw
// download serves, so a download carries no more than the report does (RFC-0012 §5 R5).
func MaskProfileBytes(data []byte, keys []string) ([]byte, error) {
	p, err := profile.ParseData(data)
	if err != nil {
		return nil, err
	}
	MaskLabels(p, keys)
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
