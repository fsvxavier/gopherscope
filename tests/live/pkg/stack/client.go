// File client.go is the only HTTP client of the live tests of the dashboards (AGENTS.md §3): it calls the APIs of Prometheus, Loki,
// Tempo and Grafana on the fixed 127.0.0.1 ports of examples/dashboards/compose.yaml, and returns what the tests need from them.

package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Fixed endpoints of the compose file (RFC-0017 §4.4; every port binds to 127.0.0.1).
const (
	PromURL    = "http://127.0.0.1:9090"
	LokiURL    = "http://127.0.0.1:3100"
	TempoURL   = "http://127.0.0.1:3200"
	GrafanaURL = "http://127.0.0.1:3000"
)

// Client calls the four backends. Its zero value is not usable; use NewClient.
type Client struct {
	hc *http.Client
}

// NewClient returns a client whose requests end after 10 seconds, so one slow backend cannot take the whole -timeout 30s of a test.
func NewClient() *Client {
	return &Client{hc: &http.Client{Timeout: 10 * time.Second}}
}

// get calls GET u and returns the status and the body. A transport error is returned as it is.
func (c *Client) get(ctx context.Context, u string) (int, []byte, error) {
	return c.send(ctx, http.MethodGet, u, "", nil)
}

// send calls method u with body (JSON when it is not empty) and returns the status and the body.
func (c *Client) send(ctx context.Context, method, u, contentType string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	return resp.StatusCode, data, err
}

// LokiReady returns the status of GET /ready of Loki. Loki answers 503 for up to about 100 s after it starts (RFC-0017 §10.1, 2026-11-30),
// so the caller polls it until 200.
func (c *Client) LokiReady(ctx context.Context) (int, error) {
	status, _, err := c.get(ctx, LokiURL+"/ready")
	return status, err
}

// PromLabelValues returns the values of the label __name__ of Prometheus: the metric names, as GET /api/v1/label/__name__/values lists
// them (RFC-0017 T10).
func (c *Client) PromLabelValues(ctx context.Context, label string) ([]string, error) {
	status, body, err := c.get(ctx, PromURL+"/api/v1/label/"+url.PathEscape(label)+"/values")
	if err != nil {
		return nil, err
	}
	var out struct {
		Status string   `json:"status"`
		Data   []string `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil || status != http.StatusOK {
		return nil, fmt.Errorf("prometheus label %s: status %d: %s", label, status, body)
	}
	return out.Data, nil
}

// Exemplar is one exemplar of a series returned by Prometheus: the labels of the sample and the labels of the exemplar.
type Exemplar struct {
	SeriesLabels   map[string]string
	ExemplarLabels map[string]string
	Value          string
}

// PromExemplars returns the exemplars of GET /api/v1/query_exemplars for query over the last hour (RFC-0017 T12).
func (c *Client) PromExemplars(ctx context.Context, query string) ([]Exemplar, error) {
	now := time.Now()
	q := url.Values{}
	q.Set("query", query)
	q.Set("start", fmt.Sprint(now.Add(-time.Hour).Unix()))
	q.Set("end", fmt.Sprint(now.Unix()))
	status, body, err := c.get(ctx, PromURL+"/api/v1/query_exemplars?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var out struct {
		Status string `json:"status"`
		Data   []struct {
			SeriesLabels map[string]string `json:"seriesLabels"`
			Exemplars    []struct {
				Labels map[string]string `json:"labels"`
				Value  string            `json:"value"`
			} `json:"exemplars"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil || status != http.StatusOK {
		return nil, fmt.Errorf("prometheus exemplars: status %d: %s", status, body)
	}
	var res []Exemplar
	for _, s := range out.Data {
		for _, e := range s.Exemplars {
			res = append(res, Exemplar{SeriesLabels: s.SeriesLabels, ExemplarLabels: e.Labels, Value: e.Value})
		}
	}
	return res, nil
}

// LokiLine is one log line of a Loki query. Metadata has the stream labels and the structured metadata of the line (the third element of
// the value), which is where RFC-0017 §4.2 puts the attributes of the log record.
type LokiLine struct {
	Line     string
	Metadata map[string]string
}

// LokiQuery returns the lines of GET /loki/api/v1/query_range for query over the last hour.
func (c *Client) LokiQuery(ctx context.Context, query string) ([]LokiLine, error) {
	now := time.Now()
	q := url.Values{}
	q.Set("query", query)
	q.Set("limit", "1000")
	q.Set("start", fmt.Sprint(now.Add(-time.Hour).UnixNano()))
	q.Set("end", fmt.Sprint(now.UnixNano()))
	status, body, err := c.get(ctx, LokiURL+"/loki/api/v1/query_range?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var out struct {
		Data struct {
			Result []struct {
				Stream map[string]string   `json:"stream"`
				Values [][]json.RawMessage `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil || status != http.StatusOK {
		return nil, fmt.Errorf("loki query: status %d: %s", status, body)
	}
	var res []LokiLine
	for _, r := range out.Data.Result {
		for _, v := range r.Values {
			l := LokiLine{Metadata: map[string]string{}}
			for k, val := range r.Stream {
				l.Metadata[k] = val
			}
			if len(v) > 1 {
				_ = json.Unmarshal(v[1], &l.Line)
			}
			if len(v) > 2 {
				var md map[string]string
				if json.Unmarshal(v[2], &md) == nil {
					for k, val := range md {
						l.Metadata[k] = val
					}
				}
			}
			res = append(res, l)
		}
	}
	return res, nil
}

// TempoTraceStatus returns the status of GET /api/traces/<id> of Tempo (RFC-0017 T12): 200 when the trace is stored.
func (c *Client) TempoTraceStatus(ctx context.Context, traceID string) (int, error) {
	status, _, err := c.get(ctx, TempoURL+"/api/traces/"+url.PathEscape(traceID))
	return status, err
}

// PadTraceID returns id with leading zeros up to 32 hex digits. The search of Tempo drops the leading zeros of a trace id (measured
// 2026-12-01: 31 digits for a trace that starts with 0), while the exemplar of Prometheus and the metadata of Loki keep all 32; ids are
// compared only after this padding (RFC-0017 T12). An id of 32 digits or more is returned as it is.
func PadTraceID(id string) string {
	if n := 32 - len(id); n > 0 {
		return strings.Repeat("0", n) + id
	}
	return id
}

// TempoSearch returns the status and the body of GET /api/search with the TraceQL query q (RFC-0017 T10).
func (c *Client) TempoSearch(ctx context.Context, q string) (int, []byte, error) {
	v := url.Values{}
	v.Set("q", q)
	v.Set("limit", "20")
	return c.get(ctx, TempoURL+"/api/search?"+v.Encode())
}

// GrafanaQuery posts body to POST /api/ds/query of Grafana with the anonymous Viewer of the compose file and returns the status and the body.
func (c *Client) GrafanaQuery(ctx context.Context, body []byte) (int, []byte, error) {
	return c.send(ctx, http.MethodPost, GrafanaURL+"/api/ds/query", "application/json", body)
}

// Sample is one series of an instant query: its labels and its value.
type Sample struct {
	Labels map[string]string
	Value  float64
}

// PromQuery returns the series of GET /api/v1/query for expr at the current time (RFC-0017 T9 to T14). A value that is not a number
// makes the call fail.
func (c *Client) PromQuery(ctx context.Context, expr string) ([]Sample, error) {
	status, body, err := c.get(ctx, PromURL+"/api/v1/query?query="+url.QueryEscape(expr))
	if err != nil {
		return nil, err
	}
	var out struct {
		Data struct {
			Result []struct {
				Metric map[string]string  `json:"metric"`
				Value  [2]json.RawMessage `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil || status != http.StatusOK {
		return nil, fmt.Errorf("prometheus query %q: status %d: %s", expr, status, body)
	}
	res := make([]Sample, 0, len(out.Data.Result))
	for _, r := range out.Data.Result {
		var s string
		if err := json.Unmarshal(r.Value[1], &s); err != nil {
			return nil, fmt.Errorf("prometheus query %q: valor: %w", expr, err)
		}
		var v float64
		if _, err := fmt.Sscan(s, &v); err != nil {
			return nil, fmt.Errorf("prometheus query %q: valor %q: %w", expr, s, err)
		}
		res = append(res, Sample{Labels: r.Metric, Value: v})
	}
	return res, nil
}

// Poll calls check every second until it returns true, the deadline of ctx ends, or check returns an error. It is how the live tests wait
// for an ingestion: a repeated query with a deadline, never a fixed sleep (RFC-0017 §9 T9 to T14, AGENTS.md §2).
func Poll(ctx context.Context, check func() (bool, error)) error {
	for {
		ok, err := check()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("prazo esgotado: %w", ctx.Err())
		case <-time.After(time.Second):
		}
	}
}

// Reachable returns nil when the Loki of the stack answers /ready within 2 seconds; the tests use it to skip without a stack (ADR-0022
// item 8) instead of failing on a refused connection.
func (c *Client) Reachable(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	status, err := c.LokiReady(ctx)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("loki /ready: status %d", status)
	}
	return nil
}

// PromRangePoints returns the number of points that GET /api/v1/query_range of expr has in the last ten minutes with the given step. A
// rate panel has points only after its second sample, so the feed waits on it before the tests start (RFC-0017 §9 T11).
func (c *Client) PromRangePoints(ctx context.Context, expr string, step time.Duration) (int, error) {
	now := time.Now()
	q := url.Values{}
	q.Set("query", expr)
	q.Set("start", fmt.Sprint(now.Add(-10*time.Minute).Unix()))
	q.Set("end", fmt.Sprint(now.Unix()))
	q.Set("step", fmt.Sprint(int(step.Seconds())))
	status, body, err := c.get(ctx, PromURL+"/api/v1/query_range?"+q.Encode())
	if err != nil {
		return 0, err
	}
	var out struct {
		Data struct {
			Result []struct {
				Values [][2]json.RawMessage `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil || status != http.StatusOK {
		return 0, fmt.Errorf("prometheus range %q: status %d: %s", expr, status, body)
	}
	n := 0
	for _, r := range out.Data.Result {
		n += len(r.Values)
	}
	return n, nil
}
