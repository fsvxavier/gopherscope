// File basepath.go holds the public prefix of the API: how a prefix is cleaned, and how basePath finds the prefix of a request (RFC-0009
// §5 R3). The links of the page are relative, so the prefix is needed only for the Location headers and for the form of the home page.

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"
)

// errBadPrefix is the refusal of a prefix that is not a clean absolute path.
var errBadPrefix = errors.New("httpapi: base path is not a clean absolute path")

// cleanPrefix returns p as "/a/b", with no trailing slash, and "" for the root. It refuses what could take a link out of the prefix: a
// scheme or a host (the colon and the "//" start), an empty, "." or ".." segment, a query, a fragment, a backslash, and any space or
// control character: a browser drops a tab or a newline from a URL, so "/\t/evil.example" would turn into "//evil.example". Refusing
// the colon also refuses a prefix that contains one, which no mount path in use has.
func cleanPrefix(p string) (string, error) {
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "?#\\:") || strings.IndexFunc(p, func(r rune) bool { return r <= ' ' || unicode.IsControl(r) }) >= 0 {
		return "", errBadPrefix
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errBadPrefix
		}
	}
	return p, nil
}

// basePath returns the public prefix of r, which the links and the Location headers carry (RFC-0009 §5 R3). The order is
// Config.BasePath; then X-Forwarded-Prefix, only when cfg.TrustProxy is set, because a client can forge the header otherwise; then
// mount, the prefix that Prefixed or Config.BasePath cut from the path. The mount cuts the path the routes match, and it is not the
// public prefix: a proxy in front of HandlerAt sets the header to the public path. Last, the part of r.URL.Path that comes before
// internal. It returns "" when none of them gives a prefix. A header that is not a clean prefix is ignored and logged as
// httpapi.prefix.ignored.
func basePath(r *http.Request, cfg Config, mount, internal string) string {
	if cfg.BasePath != "" {
		return cfg.BasePath
	}
	if cfg.TrustProxy {
		if h := r.Header.Get("X-Forwarded-Prefix"); h != "" {
			if p, err := cleanPrefix(h); err == nil && p != "" {
				return p
			}
			cfg.Logger.Warn("httpapi.prefix.ignored", "reason", "X-Forwarded-Prefix is not a clean prefix")
		}
	}
	if mount != "" {
		return mount
	}
	rest, ok := strings.CutSuffix(r.URL.Path, internal)
	if !ok || rest == "" {
		return ""
	}
	p, err := cleanPrefix(rest)
	if err != nil {
		return ""
	}
	return p
}

// mountKey is the context key of the prefix that Prefixed gave the request.
type mountKey struct{}

// prefixKey is the context key of the public prefix of the request, which enter computes.
type prefixKey struct{}

// Prefixed returns h served under basePath: the request paths carry the prefix, and the handler strips it before it routes. It is how
// Scope.HandlerAt mounts the API (RFC-0009 §5 R3). A basePath that is not a clean prefix is a programming error, so Prefixed panics. ""
// and "/" return h unchanged.
func Prefixed(h http.Handler, basePath string) http.Handler {
	p, err := cleanPrefix(basePath)
	if err != nil {
		panic("httpapi: Prefixed: base path is not a clean prefix")
	}
	if p == "" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mountKey{}, p)))
	})
}

// enter strips the mount of the request, if it has one, and records the public prefix of it for the links and the Location headers.
// The bare mount gets 308 to the public prefix with a slash, which the relative links of the page need: behind a proxy that sends
// X-Forwarded-Prefix, the redirect goes to that public path and not to the mount (RFC-0009 §5 R3). The target comes only from basePath,
// so it is a clean prefix, never an open redirect. It reports false when it has answered.
// The mount is the one Prefixed gave, or Config.BasePath. It is passed to basePath apart from Config.BasePath: copying it there would
// make the mount the public prefix, and X-Forwarded-Prefix would never be read under HandlerAt (finding M1 of PR #54).
func (a *api) enter(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	mount, _ := r.Context().Value(mountKey{}).(string)
	if mount == "" {
		mount = a.cfg.BasePath
	}
	if mount != "" {
		if r.URL.Path == mount {
			// mount is non-empty, so basePath returns a non-empty prefix (Config.BasePath, a clean header, or the mount itself).
			target := basePath(r, a.cfg, mount, r.URL.Path) + "/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusPermanentRedirect)
			return nil, false
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, mount+"/"); ok {
			r = r.Clone(r.Context())
			r.URL.Path = "/" + rest
			if raw, ok := strings.CutPrefix(r.URL.RawPath, mount+"/"); ok {
				r.URL.RawPath = "/" + raw
			} else {
				r.URL.RawPath = ""
			}
		}
	}
	prefix := basePath(r, a.cfg, mount, r.URL.Path)
	return r.WithContext(context.WithValue(r.Context(), prefixKey{}, prefix)), true
}

// prefix returns the public prefix that enter computed for r, or Config.BasePath when r did not go through enter.
func (a *api) prefix(r *http.Request) string {
	if p, ok := r.Context().Value(prefixKey{}).(string); ok {
		return p
	}
	return a.cfg.BasePath
}

// location returns the Location of a response to r that points at rel, a path relative to the API root. With a known prefix it is the
// absolute path under the prefix, which resolves from any page; without one it stays relative, which resolves from the page that sent
// the request.
func (a *api) location(r *http.Request, rel string) string {
	if p := a.prefix(r); p != "" {
		return p + "/" + rel
	}
	return rel
}
