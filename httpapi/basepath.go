// File basepath.go holds the public prefix of the API: how a prefix is cleaned, and how basePath finds the prefix of a request (RFC-0009
// §5 R3). The links of the page are relative, so the prefix is needed only for the Location headers and for the form of the home page.

package httpapi

import (
	"errors"
	"net/http"
	"strings"
)

// errBadPrefix is the refusal of a prefix that is not a clean absolute path.
var errBadPrefix = errors.New("httpapi: base path is not a clean absolute path")

// cleanPrefix returns p as "/a/b", with no trailing slash, and "" for the root. It refuses what could take a link out of the prefix: a
// scheme or a host (the colon and the "//" start), an empty, "." or ".." segment, a query, a fragment and a backslash. Refusing the
// colon also refuses a prefix that contains one, which no mount path in use has.
func cleanPrefix(p string) (string, error) {
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "?#\\:") {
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

// basePath returns the public prefix of r, which Location carries (RFC-0009 §5 R3). The order is Config.BasePath; then
// X-Forwarded-Prefix, only when cfg.TrustProxy is set, because a client can forge the header otherwise; then the part of r.URL.Path
// that comes before internal, the path the routes match. It returns "" when none of them gives a prefix. A header that is not a clean
// prefix is ignored and logged as httpapi.prefix.ignored.
func basePath(r *http.Request, cfg Config, internal string) string {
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
