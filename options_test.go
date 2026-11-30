// File options_test.go checks the security options of the Scope (RFC-0012 §3, §5 R1, R2, R5, R6): the insecure warning, the authorizer and the
// actor it names, the limits and their defaults, the masked labels, and the store and the size options. The adapter of the authorizer is
// tested here as well, where the Scope turns Authorizer into the function of the API.

package gopherscope

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/httpapi"
)

// logBuf returns a logger at Warn that writes to the buffer, and the buffer.
func logBuf() (*slog.Logger, *bytes.Buffer) {
	var b bytes.Buffer
	return slog.New(slog.NewJSONHandler(&b, &slog.HandlerOptions{Level: slog.LevelWarn})), &b
}

// TestInsecureWarns (R1): WithInsecureNoAuth warns once, at New, with gopherscope.insecure; without it there is no warning. The
// option comes before WithLogger on purpose: the warning uses the logger of the whole configuration.
func TestInsecureWarns(t *testing.T) {
	l, buf := logBuf()
	if _, err := New(WithInsecureNoAuth(), WithLogger(l)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"msg":"gopherscope.insecure"`) || !strings.Contains(buf.String(), `"level":"WARN"`) {
		t.Errorf("no Warn record gopherscope.insecure after WithInsecureNoAuth: %q", buf.String())
	}

	quiet, qbuf := logBuf()
	if _, err := New(WithLogger(quiet)); err != nil {
		t.Fatal(err)
	}
	if qbuf.Len() != 0 {
		t.Errorf("a Scope without WithInsecureNoAuth wrote %q", qbuf.String())
	}
}

// TestInsecureAndAuthorizerConflict: the two ways to open the API cannot be given together; New refuses the combination.
func TestInsecureAndAuthorizerConflict(t *testing.T) {
	_, err := New(WithAuthorizer(func(*http.Request) error { return nil }), WithInsecureNoAuth())
	if err == nil {
		t.Fatal("New accepted an authorizer together with WithInsecureNoAuth")
	}
}

// TestAuthorizerOption (R1, ADR-0011): the adapter gives the API the actor that the authorizer named with WithActor on the request it was
// given, even though the authorizer does not return the context; a refusal reaches the API as a refusal.
func TestAuthorizerOption(t *testing.T) {
	s, err := New(WithAuthorizer(func(r *http.Request) error {
		WithActor(r.Context(), "ana") // the returned context is dropped on purpose: the name must still arrive
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	actor, err := s.authorize(newRequest(t))
	if err != nil || actor != "ana" {
		t.Errorf("adapter gave actor %q, err %v; want ana, nil", actor, err)
	}

	refused, err := New(WithAuthorizer(func(*http.Request) error { return context.Canceled }))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := refused.authorize(newRequest(t)); err == nil {
		t.Errorf("a refusing authorizer was allowed")
	}
}

// TestActorFrom: the actor is read from a context that WithActor set, and is empty for a context that has none.
func TestActorFrom(t *testing.T) {
	if got := ActorFrom(context.Background()); got != "" {
		t.Errorf("ActorFrom of a plain context = %q, want empty", got)
	}
	ctx := WithActor(context.Background(), "bia")
	if got := ActorFrom(ctx); got != "bia" {
		t.Errorf("ActorFrom = %q, want bia", got)
	}
}

// TestLimitsDefaults (R2, R3, R6): New without WithLimits keeps DefaultLimits; a zero field of WithLimits keeps the default of that
// field; a negative field is an error from New.
func TestLimitsDefaults(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if s.cfg.limits != DefaultLimits() {
		t.Errorf("limits without WithLimits = %+v, want %+v", s.cfg.limits, DefaultLimits())
	}
	want := DefaultLimits()
	if want.MinInterval != 60*time.Second || want.MaxCPUWindow != 120*time.Second || want.MaxTraceWindow != 30*time.Second ||
		want.MaxSessions != 5 || want.MaxStoreBytes != 64<<20 {
		t.Errorf("DefaultLimits = %+v, want the values of PRJ-09 §3", want)
	}

	s, err = New(WithLimits(Limits{MinInterval: 5 * time.Second}))
	if err != nil {
		t.Fatal(err)
	}
	if s.cfg.limits.MinInterval != 5*time.Second || s.cfg.limits.MaxCPUWindow != 120*time.Second {
		t.Errorf("zero fields did not keep their defaults: %+v", s.cfg.limits)
	}

	if _, err := New(WithLimits(Limits{MaxSessions: -1})); err == nil {
		t.Errorf("a negative limit was accepted")
	}
}

// TestMaskedLabelsAndSizeOptions (R5, R9): WithMaskedLabels replaces the default keys and refuses an empty key; WithMaxProfileBytes
// refuses a value that is not positive; WithStore refuses nil.
func TestMaskedLabelsAndSizeOptions(t *testing.T) {
	s, err := New(WithMaskedLabels("session"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.cfg.maskedKeys) != 1 || s.cfg.maskedKeys[0] != "session" {
		t.Errorf("maskedKeys = %v, want [session]", s.cfg.maskedKeys)
	}
	if _, err := New(WithMaskedLabels("")); err == nil {
		t.Errorf("an empty masked key was accepted")
	}
	if s, _ := New(); len(s.cfg.maskedKeys) != len(analysis.DefaultMaskedKeys) {
		t.Errorf("default maskedKeys = %v, want the analysis defaults", s.cfg.maskedKeys)
	}
	if _, err := New(WithMaxProfileBytes(0)); err == nil {
		t.Errorf("a zero max_profile_bytes was accepted")
	}
	if _, err := New(WithStore(nil)); err == nil {
		t.Errorf("a nil store was accepted")
	}
	st := httpapi.NewMemStore(2, 1<<20)
	if s, err := New(WithStore(st)); err != nil || s.cfg.store != st {
		t.Errorf("WithStore did not keep the store: %v", err)
	}
}

// newRequest returns a request for the authorizer tests.
func newRequest(t *testing.T) *http.Request {
	t.Helper()
	r, err := http.NewRequest(http.MethodPost, "/sessions", nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestAuthorizerNilAndZeroLimits: a nil authorizer is an error, and WithLimits(Limits{}) gives every field its default.
func TestAuthorizerNilAndZeroLimits(t *testing.T) {
	if _, err := New(WithAuthorizer(nil)); err == nil {
		t.Errorf("a nil authorizer was accepted")
	}
	s, err := New(WithLimits(Limits{}))
	if err != nil {
		t.Fatal(err)
	}
	if s.cfg.limits != DefaultLimits() {
		t.Errorf("WithLimits(Limits{}) = %+v, want the defaults", s.cfg.limits)
	}
}

// TestWithLangLanguages checks that WithLang takes each of the three languages of ADR-0025 and refuses another one.
func TestWithLangLanguages(t *testing.T) {
	for _, lang := range []string{"pt-BR", "en-US", "es-ES"} {
		if _, err := New(WithLang(lang)); err != nil {
			t.Errorf("WithLang(%q): %v", lang, err)
		}
	}
	if _, err := New(WithLang("fr-FR")); err == nil {
		t.Error("WithLang(fr-FR) is accepted, want an error")
	}
}
