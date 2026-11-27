// File mask_test.go checks the masking of sensitive pprof labels (RFC-0012 §5 R5, §9 T5): the keys that contain a sensitive word lose their
// value, the other labels stay, a numeric label with such a key is removed with its unit, and a profile that is masked and written again
// carries the masked values.

package analysis

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/google/pprof/profile"
)

// labelled returns a profile with one sample that carries the labels of the test.
func labelled() *profile.Profile {
	return &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "cpu", Unit: "nanoseconds"}},
		Sample: []*profile.Sample{{
			Value:    []int64{10},
			Label:    map[string][]string{"user_id": {"42"}, "Email": {"a@b"}, "trace_id": {"abc"}, "endpoint": {"/x"}},
			NumLabel: map[string][]int64{"tenant_num": {7}, "bytes": {3}},
			NumUnit:  map[string][]string{"tenant_num": {"id"}, "bytes": {"B"}},
		}},
	}
}

// TestMaskLabels: with the default keys, user_id and Email (in any case) are masked, trace_id and endpoint are kept (R5, comparison
// by containment without case).
func TestMaskLabels(t *testing.T) {
	p := labelled()
	MaskLabels(p, DefaultMaskedKeys)
	s := p.Sample[0]
	if got := s.Label["user_id"]; len(got) != 1 || got[0] != "***" {
		t.Errorf("user_id = %v, want [***]", got)
	}
	if got := s.Label["Email"]; len(got) != 1 || got[0] != "***" {
		t.Errorf("Email = %v, want [***]", got)
	}
	if got := s.Label["trace_id"]; len(got) != 1 || got[0] != "abc" {
		t.Errorf("trace_id = %v, want [abc]", got)
	}
	if got := s.Label["endpoint"]; len(got) != 1 || got[0] != "/x" {
		t.Errorf("endpoint = %v, want [/x]", got)
	}
}

// TestMaskNumLabels: a numeric label whose key is sensitive cannot be masked, so it is removed together with its unit; the other one stays.
func TestMaskNumLabels(t *testing.T) {
	p := labelled()
	MaskLabels(p, DefaultMaskedKeys)
	s := p.Sample[0]
	if _, ok := s.NumLabel["tenant_num"]; ok {
		t.Errorf("tenant_num is still there; a sensitive numeric label must be removed")
	}
	if _, ok := s.NumUnit["tenant_num"]; ok {
		t.Errorf("the unit of tenant_num is still there; it goes with its label")
	}
	if got := s.NumLabel["bytes"]; len(got) != 1 || got[0] != 3 {
		t.Errorf("bytes = %v, want [3]", got)
	}
}

// TestMaskNoKeys: no keys mask nothing, so a caller that asks for none keeps the labels as they are.
func TestMaskNoKeys(t *testing.T) {
	p := labelled()
	MaskLabels(p, nil)
	if got := p.Sample[0].Label["user_id"]; got[0] != "42" {
		t.Errorf("user_id = %v with no keys, want 42", got)
	}
}

// TestMaskProfileBytes (R5): the bytes of a profile are masked and written again as a pprof profile, so the download carries the mask;
// bytes that are not a profile are refused, and the caller decides what to keep.
func TestMaskProfileBytes(t *testing.T) {
	raw, err := os.ReadFile("testdata/cpu.go1.27.pprof")
	if err != nil {
		t.Fatal(err)
	}
	p, err := profile.ParseData(raw)
	if err != nil {
		t.Fatal(err)
	}
	p.Sample[0].Label = map[string][]string{"user_id": {"42"}}
	var in bytes.Buffer
	if err := p.Write(&in); err != nil {
		t.Fatal(err)
	}
	out, err := MaskProfileBytes(in.Bytes(), DefaultMaskedKeys)
	if err != nil {
		t.Fatalf("MaskProfileBytes: %v", err)
	}
	back, err := profile.ParseData(out)
	if err != nil {
		t.Fatalf("the masked bytes are not a profile: %v", err)
	}
	if got := back.Sample[0].Label["user_id"]; len(got) != 1 || got[0] != "***" {
		t.Errorf("user_id in the download = %v, want [***]", got)
	}
	if _, err := MaskProfileBytes([]byte("not a profile"), DefaultMaskedKeys); err == nil {
		t.Errorf("MaskProfileBytes accepted bytes that are not a profile")
	}
}

// TestLoadMaxProfileBytes (R9): a profile larger than MaxProfileBytes is not read: it is listed as skipped with the reason, and a
// warning names it; the analysis does not fail.
func TestLoadMaxProfileBytes(t *testing.T) {
	raw, err := os.ReadFile("testdata/cpu.go1.27.pprof")
	if err != nil {
		t.Fatal(err)
	}
	in := []Input{{Kind: "cpu", Name: "cpu", Data: raw}}
	b, err := Load(in, Meta{}, Options{MaxProfileBytes: 512})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if why := b.Skipped()["cpu"]; why != "profile larger than max_profile_bytes" {
		t.Errorf("skipped reason %q, want the max_profile_bytes reason", why)
	}
	if _, ok := b.View("cpu"); ok {
		t.Errorf("a skipped profile was read")
	}
	if !containsWarning(b.Warnings(), "max_profile_bytes") {
		t.Errorf("warnings %v do not name the size limit", b.Warnings())
	}
}

// containsWarning reports whether one of the warnings contains s.
func containsWarning(ws []string, s string) bool {
	for _, w := range ws {
		if strings.Contains(w, s) {
			return true
		}
	}
	return false
}
