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
	c := &Client{user: http.Header{}}
	// Canonical names, so that the removal on a redirect finds the key that net/http copied.
	for name, vals := range userHeaders {
		for _, v := range vals {
			c.user.Add(name, v)
		}
	}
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
	// A step down from https to http keeps the host but sends in clear what went encrypted, so it drops the headers too.
	if req.URL.Host != via[0].URL.Host || (via[0].URL.Scheme == "https" && req.URL.Scheme != "https") {
		for name := range c.user {
			req.Header.Del(name)
		}
	}
	return nil
}

// Get fetches u and returns the body, the status code and an error. A body with more than maxBytes bytes is an error, so the caller
// never holds more than maxBytes of it. Only http and https are accepted (RFC-0013 §7). The errors name the URL without its userinfo, and
// never carry the user headers.
func (c *Client) Get(ctx context.Context, u *url.URL, maxBytes int64) ([]byte, int, error) {
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, 0, fmt.Errorf("esquema %q não aceito; use http ou https", u.Scheme)
	}
	shown := noUserinfo(u)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		// The parse error of the URL echoes the userinfo, so it is not wrapped.
		return nil, 0, fmt.Errorf("requisição a %s não pôde ser montada", shown)
	}
	for name, vals := range c.user {
		req.Header[name] = slices.Clone(vals)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		// url.Error repeats the URL with its user name; the cause alone is enough.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, 0, fmt.Errorf("requisição a %s: %w", shown, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > maxBytes {
		return nil, resp.StatusCode, fmt.Errorf("corpo de %s maior que %d bytes", shown, maxBytes)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("corpo de %s: %w", shown, err)
	}
	if int64(len(body)) > maxBytes {
		return nil, resp.StatusCode, fmt.Errorf("corpo de %s maior que %d bytes", shown, maxBytes)
	}
	return body, resp.StatusCode, nil
}

// noUserinfo returns u as text without its userinfo: the user name may be a token (https://TOKEN@host), so Redacted, which keeps it,
// is not enough for messages.
func noUserinfo(u *url.URL) string {
	c := *u
	c.User = nil
	return c.String()
}
