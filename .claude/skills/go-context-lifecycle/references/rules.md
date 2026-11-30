# Context rules

- Do not store a Context in a struct or replace request context with Background.
- Do not use Context values for optional function parameters.
- Check `ctx.Err()` only after a cancellation-relevant operation.
- Give long-lived workers an explicit parent context and join mechanism.
- Do not retry after `context.Canceled` or `DeadlineExceeded` unless the API contract says so.

Primary source: https://pkg.go.dev/context
