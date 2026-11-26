// File input.go holds Input, the kind inference and the parse step that turns the bytes of one pprof profile into a ProfileView (RFC-0003 §5 R1, ADR-0003).

package analysis

import (
	"errors"
	"fmt"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/google/pprof/profile"
)

// Errors returned by parse. Each is a sentinel so callers can test it with errors.Is.
var (
	// ErrUnknownKind means the sample types match no profile kind, or match several that cannot be told apart without a declared kind.
	ErrUnknownKind = errors.New("analysis: tipo de perfil desconhecido")
	// ErrNoSymbols means the profile has samples but no function names, so no line can be attributed.
	ErrNoSymbols = errors.New("analysis: perfil sem nomes de função")
	// ErrInvalidProfile means the bytes are not a pprof profile that passes validation.
	ErrInvalidProfile = errors.New("analysis: perfil inválido")
)

// Input is one profile given to the analysis: its bytes, its kind when the caller knows it, and the capture facts.
// An empty Kind is inferred from the sample types; a declared Kind always prevails, because heap and allocs share their sample types.
type Input struct {
	Kind     report.Kind
	Name     string
	Data     []byte
	Text     []byte
	TakenAt  time.Time
	Duration time.Duration
	Skipped  string
}

// inferKind returns the kind that the sample types of p identify. block and mutex share their sample types, and heap and allocs
// share theirs, so block and mutex yield ErrUnknownKind (the caller must declare the kind) and heap stands for both heap and allocs.
// Rule source: RFC-0003 §3 (table of value types, conferred with Go 1.27.4 in PRJ-12 §2 V15).
func inferKind(p *profile.Profile) (report.Kind, error) {
	types := make(map[string]bool, len(p.SampleType))
	for _, st := range p.SampleType {
		types[st.Type] = true
	}
	switch {
	case types["cpu"]:
		return report.KindCPU, nil
	case types["alloc_space"] || types["inuse_space"]:
		return report.KindHeap, nil
	case types["goroutineleak"]:
		return report.KindGoroutineLeak, nil
	case types["goroutine"]:
		return report.KindGoroutine, nil
	case types["threadcreate"]:
		return report.KindThreadCreate, nil
	case types["contentions"] || types["delay"]:
		return "", fmt.Errorf("%w: block e mutex têm os mesmos tipos de valor; declare Input.Kind", ErrUnknownKind)
	}
	return "", fmt.Errorf("%w: tipos de valor %v", ErrUnknownKind, p.SampleType)
}

// parse reads in.Data with profile.ParseData, which also runs CheckValid, and returns the ProfileView of the declared kind,
// or of the inferred kind when none was declared. A profile that does not parse or validate is ErrInvalidProfile (RFC-0003 §5 R1).
func parse(in Input) (*ProfileView, error) {
	p, err := profile.ParseData(in.Data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProfile, err)
	}
	named := false
	for _, f := range p.Function {
		if f.Name != "" {
			named = true
			break
		}
	}
	if len(p.Sample) > 0 && !named {
		return nil, ErrNoSymbols
	}
	kind := in.Kind
	if kind == "" {
		if kind, err = inferKind(p); err != nil {
			return nil, err
		}
	}
	return newView(kind, p), nil
}
