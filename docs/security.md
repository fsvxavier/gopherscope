# Security and authorization

[English](security.md) · [Português (Brasil)](security.pt-BR.md) · [Español](security.es-ES.md)

The GopherScope endpoint exposes the process profile, and the profile is sensitive information: it shows functions, paths, and the volume of work. For that reason GopherScope starts closed and requires the service to say who may enter (PRJ-07 §2, ADR-0011).

## Closed by default

Without an authorizer, and without `WithInsecureNoAuth`, every route responds `403` with the error `unauthorized` and the fixed message `not authorized`. The reason for the refusal goes to the log, in the `gopherscope.denied` record, and never to the response. The check runs before routing and before the body is read, so a refused request does not reach any route.

```bash
curl -i http://127.0.0.1:8080/debug/gopherscope/    # 403 without a configured authorizer
```

## Writing the authorizer

`Authorizer` is `func(*http.Request) error`. Returning `nil` lets the request through; returning an error refuses it, and the error goes only to the log. The service uses what it already has to decide: session, token, mTLS, or internal network. The library does not implement login (PRJ-07 §2.2).

To record who started the session in the audit log, call `gopherscope.WithActor(r.Context(), name)` inside the authorizer. The name reaches the log even if the authorizer discards the returned context (RFC-0012 §8).

The authorizer of the `examples/nethttp` example compares the token in constant time and, when no token is configured, lets through only requests from the origin `127.0.0.1`. That behavior belongs to the example, not to the library: the library has no exception for loopback.

```go
func authorizer(token string) gopherscope.Authorizer {
	return func(r *http.Request) error {
		if token != "" {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 { // constant time: the token is a secret
				return errors.New("missing or wrong bearer token")
			}
			return nil
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host != "127.0.0.1" {
			return errors.New("not from 127.0.0.1 and no token set")
		}
		return nil
	}
}
```

Recommendation: serve GopherScope on a separate port or administrative path, behind an internal network or a proxy with authentication, and not next to the application's public traffic.

## Mode without authorization

`WithInsecureNoAuth()` lets every request through, without an actor. It exists for local execution and for tests. When the `Scope` is created, the library records a `gopherscope.insecure` warning, and the option cannot be combined with `WithAuthorizer` (`options.go`). Do not use it in production.

## Usage limits

The defaults are in `DefaultLimits()` (PRJ-09 §3):

| Limit | Default | `Limits` field |
|---|---|---|
| minimum interval between the end of one session and the start of the next | 60 s | `MinInterval` |
| maximum window of a CPU recipe | 120 s | `MaxCPUWindow` |
| maximum window of a recipe with trace | 30 s | `MaxTraceWindow` |
| sessions kept in memory | 5 | `MaxSessions` |
| total memory of the stored sessions | 64 MiB | `MaxStoreBytes` |

Only one session runs at a time: a second one returns `409 busy`, and a session started before the minimum interval returns `429 rate_limited` with `Retry-After`. Configure it with `WithLimits(Limits{...})`: a zero field keeps the default, and a negative field is an error. The maximum size of a profile read by the analysis is 64 MiB and changes with `WithMaxProfileBytes`; a larger profile is skipped with a warning.

## Label masking

pprof labels (for example, `user` or `tenant`) can carry personal or customer data. The report shows the key and the value, with the value replaced by `***` when the key contains one of the sensitive words, regardless of case. The default words are `analysis.DefaultMaskedKeys`: `user`, `email`, `token`, `tenant`, and `authorization`. Change the list with `WithMaskedLabels(...)`; an empty word is an error.

## What the report never includes

As set out in PRJ-07 §3 and §2.4:

- arguments and environment variables of the process;
- function arguments from the goroutine dump (the raw dump is only available through the profile download, which requires the same authorization);
- the absolute path of the build machine: the module prefix stays, and the local directory is cut (RFC-0003 §5 R5).

The Go version and the dependencies appear in the report and can be turned off.

## Headers and page

The page and the API respond with `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and a restrictive `Content-Security-Policy` with `default-src 'none'` (ADR-0009). The page does not load any script, style, font, or image from outside the process.

## Reverse proxy

`WithTrustProxy()` makes the API read `X-Forwarded-Prefix` to build the links. Turn the option on only behind a proxy that sets the header (see [`integration.md`](integration.md#mount-prefix-and-reverse-proxy)).

## Language

The human-readable text comes out in `pt-BR` by default; `WithLang` accepts `en-US` and `es-ES` (RFC-0015 §4.1).
