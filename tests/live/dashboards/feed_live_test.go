//go:build live

// File feed_live_test.go checks in the backends what the synthetic feed sent (RFC-0017 §9 T9), the names of §4.2 (T10) and the exemplar
// that links the cpu.hot_path finding to the trace of GET /x (T12). The feed itself is sent by cmd/up, before the tests.

package dashboards

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/tests/live/dashboards/feed"
	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"
)

// keys returns the keys of m, for the messages of the tests.
func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestFeedSynthetic checks T9 in the backends: the sessions done and failed, the three refusals, the 22 codes, and the skipped step.
func TestFeedSynthetic(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := pollCtx(t)
	defer cancel()
	job := `{job="` + feed.Service + `"}`
	states := map[string]bool{}
	reasons := map[string]bool{}
	codes := map[string]bool{}
	err := stack.Poll(ctx, func() (bool, error) {
		s, err := client.PromQuery(ctx, `sum by (gopherscope_session_state) (gopherscope_sessions_total`+job+`)`)
		if err != nil {
			return false, err
		}
		for _, x := range s {
			if x.Value > 0 {
				states[x.Labels["gopherscope_session_state"]] = true
			}
		}
		d, err := client.PromQuery(ctx, `sum by (gopherscope_denied_reason) (gopherscope_denied_total`+job+`)`)
		if err != nil {
			return false, err
		}
		for _, x := range d {
			if x.Value > 0 {
				reasons[x.Labels["gopherscope_denied_reason"]] = true
			}
		}
		c, err := client.PromQuery(ctx, `count by (gopherscope_finding_code) (gopherscope_findings_total`+job+`)`)
		if err != nil {
			return false, err
		}
		for _, x := range c {
			codes[x.Labels["gopherscope_finding_code"]] = true
		}
		return states["done"] && states["failed"] && len(reasons) == 3 && len(codes) == 22, nil
	})
	if err != nil {
		t.Fatalf("T9: sessões %v, recusas %v, códigos %d: %v", keys(states), keys(reasons), len(codes), err)
	}
	status, body, err := client.TempoSearch(ctx, `{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }`)
	if err != nil || status != 200 || !strings.Contains(string(body), `"traceID"`) {
		t.Fatalf("T9: etapa pulada no Tempo: status %d, erro %v", status, err)
	}
}

// TestBackendNames checks T10: each name of RFC-0017 §4.2 exists in the backend that stores it.
func TestBackendNames(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := pollCtx(t)
	defer cancel()
	names, err := client.PromLabelValues(ctx, "__name__")
	if err != nil {
		t.Fatalf("T10 Prometheus: %v", err)
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, n := range []string{
		"gopherscope_sessions_total", "gopherscope_session_duration_seconds_bucket", "gopherscope_session_duration_seconds_sum",
		"gopherscope_session_duration_seconds_count", "gopherscope_findings_total", "gopherscope_denied_total",
		"gopherscope_finding_evidence_duration_seconds", "gopherscope_finding_evidence_size_bytes",
		"gopherscope_finding_evidence_count", "gopherscope_finding_evidence_ratio",
		"traces_span_metrics_duration_seconds_bucket", "traces_span_metrics_calls_total",
	} {
		if !have[n] {
			t.Errorf("T10 Prometheus: falta o nome %s", n)
		}
	}
	// The names of the attributes that come from a finding with a location (code.function.name and the two others) and the evidence labels:
	// only the demo has a location, so they are checked on its lines (RFC-0017 §4.2, review B4 of PR 101).
	err = stack.Poll(ctx, func() (bool, error) {
		lines, err := client.LokiQuery(ctx, `{service_name="otel-demo"} | code_function_name != ""`)
		if err != nil || len(lines) == 0 {
			return false, err
		}
		for _, k := range []string{"code_function_name", "code_file_path", "code_line_number"} {
			if _, ok := lines[0].Metadata[k]; !ok {
				return false, fmt.Errorf("T10 Loki: falta o metadado %s em %v", k, lines[0].Metadata)
			}
		}
		return true, nil
	})
	if err != nil {
		t.Errorf("T10 Loki (code_*): %v", err)
	}
	if vals, err := client.PromLabelValues(ctx, "gopherscope_evidence_metric"); err != nil || len(vals) == 0 {
		t.Errorf("T10 Prometheus: sem valores do rótulo gopherscope_evidence_metric: %v", err)
	}
	err = stack.Poll(ctx, func() (bool, error) {
		lines, err := client.LokiQuery(ctx, `{service_name="`+feed.Service+`"} | gopherscope_finding_code="cpu.hot_path"`)
		if err != nil || len(lines) == 0 {
			return false, err
		}
		m := lines[0].Metadata
		for _, k := range []string{"gopherscope_finding_code", "gopherscope_session_id", "trace_id", "span_id", "gopherscope_finding_exemplar_trace_id"} {
			if _, ok := m[k]; !ok {
				return false, fmt.Errorf("T10 Loki: falta o metadado %s em %v", k, m)
			}
		}
		return true, nil
	})
	if err != nil {
		t.Errorf("T10 Loki: %v", err)
	}
}

// getTraceIDs returns the trace ids that Tempo finds for the TraceQL query q, as 32 hex digits. Tempo's search drops the leading zeros of
// an id (measured 2026-12-01: "7edb2d86..." with 31 digits for the trace 07edb2d86...), while the exemplar of Prometheus and the metadata of
// Loki keep them; without the padding T12 failed in one run of sixteen, when the id of GET /x starts with 0.
func getTraceIDs(ctx context.Context, q string) ([]string, error) {
	status, body, err := client.TempoSearch(ctx, q)
	if err != nil {
		return nil, err
	}
	var out struct {
		Traces []struct {
			TraceID string `json:"traceID"`
		} `json:"traces"`
	}
	if err := json.Unmarshal(body, &out); err != nil || status != 200 {
		return nil, fmt.Errorf("tempo search %q: status %d: %s", q, status, body)
	}
	ids := make([]string, 0, len(out.Traces))
	for _, tr := range out.Traces {
		ids = append(ids, stack.PadTraceID(tr.TraceID))
	}
	return ids, nil
}

// TestExemplarLinksTrace checks T12: the exemplar of cpu.hot_path in Prometheus and the structured metadata of its log record point to the
// trace of GET /x, and Tempo answers 200 for that trace. The trace is found in Tempo by its root span name, not by a value kept in memory.
func TestExemplarLinksTrace(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := pollCtx(t)
	defer cancel()
	var traceID string
	err := stack.Poll(ctx, func() (bool, error) {
		ids, err := getTraceIDs(ctx, `{ resource.service.name = "`+feed.Service+`" && name = "GET /x" }`)
		if err != nil || len(ids) == 0 {
			return false, err
		}
		traceID = ids[0]
		return true, nil
	})
	if err != nil {
		t.Fatalf("T12 Tempo: sem trace de GET /x do feed: %v", err)
	}
	err = stack.Poll(ctx, func() (bool, error) {
		ex, err := client.PromExemplars(ctx, `gopherscope_findings_total{gopherscope_finding_code="cpu.hot_path"}`)
		if err != nil {
			return false, err
		}
		for _, e := range ex {
			if e.ExemplarLabels["trace_id"] == traceID {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		ex, _ := client.PromExemplars(ctx, `gopherscope_findings_total{gopherscope_finding_code="cpu.hot_path"}`)
		t.Fatalf("T12 Prometheus: sem exemplar com trace_id %s: %v; exemplares lidos: %+v", traceID, err, ex)
	}
	err = stack.Poll(ctx, func() (bool, error) {
		lines, err := client.LokiQuery(ctx, `{service_name="`+feed.Service+`"} | gopherscope_finding_code="cpu.hot_path"`)
		if err != nil {
			return false, err
		}
		for _, l := range lines {
			if l.Metadata["gopherscope_finding_exemplar_trace_id"] == traceID {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		t.Fatalf("T12 Loki: sem registro com gopherscope_finding_exemplar_trace_id %s: %v", traceID, err)
	}
	err = stack.Poll(ctx, func() (bool, error) {
		status, err := client.TempoTraceStatus(ctx, traceID)
		return err == nil && status == 200, err
	})
	if err != nil {
		t.Fatalf("T12 Tempo: /api/traces/%s não respondeu 200: %v", traceID, err)
	}
}
