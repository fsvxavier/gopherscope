// File httpclient.go is the outbound HTTP client of the CLI. collect fetches the profiles of the target through it, and no other file of
// the repository opens an HTTP connection (AGENTS.md §3, PRJ-05 §3 regra 6). Each request has a deadline, each body a byte limit, and
// the user's headers never reach a second host (RFC-0013 §5 R3, §7).

package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// maxRedirects is the number of hops the client follows, the same limit as net/http's default.
const maxRedirects = 10

// Client fetches URLs with a deadline per request and sends the user's headers to the first host only (RFC-0013 §7).
type Client struct {
	hc   *http.Client
	user http.Header
}

// New returns a Client whose requests end after timeout, the whole exchange included, body too. userHeaders go to every request
// to the first host; a redirect to another host drops them.
func New(timeout time.Duration, userHeaders http.Header) *Client {
	c := &Client{user: userHeaders.Clone()}
	c.hc = &http.Client{Timeout: timeout, CheckRedirect: c.checkRedirect}
	return c
}

// checkRedirect follows a redirect up to maxRedirects hops and removes the user headers when the host changes. net/http copies the
// headers into req before it calls this, so the removal sticks. The comparison is with the first request, port included, since
// the headers come back from the first request on every hop.
func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("muitos redirecionamentos")
	}
	if req.URL.Host != via[0].URL.Host {
		for name := range c.user {
			req.Header.Del(name)
		}
	}
	return nil
}

// Get fetches u and returns the body, the status code and an error. A body with more than maxBytes bytes is an error, so the caller
// never holds more than maxBytes of it. Only http and https are accepted (RFC-0013 §7). The errors name the URL without the password
// of its userinfo, and never carry the user headers.
func (c *Client) Get(ctx context.Context, u *url.URL, maxBytes int64) ([]byte, int, error) {
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, 0, fmt.Errorf("esquema %q não aceito; use http ou https", u.Scheme)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		// The parse error of the URL echoes the userinfo, so it is not wrapped.
		return nil, 0, fmt.Errorf("requisição a %s não pôde ser montada", u.Redacted())
	}
	for name, vals := range c.user {
		req.Header[name] = slices.Clone(vals)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("requisição a %s: %w", u.Redacted(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("corpo de %s: %w", u.Redacted(), err)
	}
	if int64(len(body)) > maxBytes {
		return nil, resp.StatusCode, fmt.Errorf("corpo de %s maior que %d bytes", u.Redacted(), maxBytes)
	}
	return body, resp.StatusCode, nil
}
