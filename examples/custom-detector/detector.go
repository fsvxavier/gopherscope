// File detector.go holds the detector of the user of this example, acme.big_response (BE-F4-002, RFC-0003 §4.1): it reports a function
// whose flat cpu time passes the threshold acme.max_body. It uses only the public API of the library.

package main

import (
	"context"
	"fmt"
	"math"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// maxBody is the name of the threshold of the rule. It is declared once, in init, so that WithThresholds can change it (ADR-0013).
const maxBody = "acme.max_body"

// file is the file of the findings. Shortcut: the cpu view gives the function, not the line, so the file is this example's; a rule
// that needs the exact line reads the stack of the samples.
const file = "main.go"

func init() {
	// The default is 1 ms of flat cpu time (1e6 nanoseconds). The domain is nonnegative: a limit below zero makes no sense.
	detector.DeclareThreshold(maxBody, 1e6, "nanoseconds", detector.Domain{Min: 0, Max: math.Inf(1)})
}

// bigResponse is the rule acme.big_response. It implements detector.Detector.
type bigResponse struct{}

// Code returns "acme.big_response", the code of the rule. It is not in the catalog, so the report has no guide for it.
func (bigResponse) Code() string { return "acme.big_response" }

// Needs asks for the cpu profile, the only one the rule reads.
func (bigResponse) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect reports each function of the five with the most flat cpu time whose value passes acme.max_body, and only the functions of the
// user (the runtime is not the user's problem). Example: with the default of
// 1 ms, a function with 2 ms of flat time is a finding, and one with exactly 1 ms is not (the comparison is strict).
// Each finding brings its title, why and fix, because the catalog has no text for this code (BE-F4-002).
func (bigResponse) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	v, ok := b.View(report.KindCPU)
	if !ok {
		return nil, nil
	}
	stats, err := v.TopFlat("cpu", 5)
	if err != nil {
		return nil, fmt.Errorf("acme.big_response: %w", err)
	}
	limit := t.Get(maxBody)
	var out []report.Finding
	for _, s := range stats {
		if s.Origin != report.OriginUser || float64(s.Value) <= limit {
			continue
		}
		out = append(out, report.Finding{
			Code:        "acme.big_response",
			Severity:    report.SeverityHigh,
			Confidence:  report.ConfidenceHigh,
			Attribution: report.AttributionUser,
			Profile:     string(report.KindCPU),
			Location:    report.Location{Function: s.Function, File: file},
			Evidence:    []report.Evidence{{Metric: "cpu.flat", Value: float64(s.Value), Unit: "nanoseconds", Threshold: limit}},
			Title:       "Resposta grande montada em um laço",
			Why:         "A função gasta mais tempo de CPU que o limite em cada chamada, e o custo se repete a cada resposta.",
			Fix:         "Monte a resposta em partes, com um buffer reutilizado, e meça de novo com o mesmo perfil.",
		})
	}
	return out, nil
}
