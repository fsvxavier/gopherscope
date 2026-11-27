// File options.go holds the functional options of New and the checks that make New fail early (RFC-0001 §5 R1). An option that
// is invalid returns an error, and the error names the option.

package gopherscope

import (
	"fmt"
	"log/slog"

	"github.com/fsvxavier/gopherscope/detector"
)

// config is the configuration of a Scope, set by New from the defaults and the options.
type config struct {
	lang         string
	service      string
	userPackages []string
	thresholds   detector.Thresholds
	detectors    []detector.Detector
	logger       *slog.Logger
}

// Option configures a Scope. It returns an error when the value it was given is not valid, and New returns that error.
type Option func(*config) error

// WithLang sets the language of the humanized text: "pt-BR" (the default) or "en-US" (RFC-0015 §4.1).
func WithLang(lang string) Option {
	return func(c *config) error {
		if lang != "pt-BR" && lang != "en-US" {
			return fmt.Errorf("gopherscope: option WithLang: unknown language %q", lang)
		}
		c.lang = lang
		return nil
	}
}

// WithService sets the name of the service that the report shows (DER-02 §2). It has no default and no check.
func WithService(name string) Option {
	return func(c *config) error {
		c.service = name
		return nil
	}
}

// WithUserPackages adds import path prefixes whose frames count as user code, besides the main module (RFC-0003 §5 R2). An empty
// prefix is an error.
func WithUserPackages(prefixes ...string) Option {
	return func(c *config) error {
		for _, p := range prefixes {
			if p == "" {
				return fmt.Errorf("gopherscope: option WithUserPackages: empty prefix")
			}
		}
		c.userPackages = append(c.userPackages, prefixes...)
		return nil
	}
}

// WithThresholds sets the thresholds in use; a name that the map does not set keeps its default (ADR-0013). A value that fails
// detector.Thresholds.Validate is an error.
func WithThresholds(t detector.Thresholds) Option {
	return func(c *config) error {
		if err := t.Validate(); err != nil {
			return fmt.Errorf("gopherscope: option WithThresholds: %w", err)
		}
		c.thresholds = t
		return nil
	}
}

// WithDetectors replaces the detectors of the default catalog (RFC-0003 §4.1).
func WithDetectors(ds ...detector.Detector) Option {
	return func(c *config) error {
		for _, d := range ds {
			if d == nil {
				return fmt.Errorf("gopherscope: option WithDetectors: nil detector")
			}
		}
		c.detectors = ds
		return nil
	}
}

// WithLogger sets the logger of the library (RFC-0001 §5 R5). A nil logger is an error; the default discards every record, so the
// library never writes to the standard output.
func WithLogger(l *slog.Logger) Option {
	return func(c *config) error {
		if l == nil {
			return fmt.Errorf("gopherscope: option WithLogger: nil logger")
		}
		c.logger = l
		return nil
	}
}
