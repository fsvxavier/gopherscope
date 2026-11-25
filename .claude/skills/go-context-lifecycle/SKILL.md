---
name: go-context-lifecycle
description: Change or review Go request cancellation, deadlines, context propagation, worker shutdown, or goroutine lifetime. Use for context.Context, WithCancel, WithTimeout, signal handling, background workers, and leaked requests.
---

# Go context lifecycle

Read [rules.md](references/rules.md). Trace the creator, every handoff, and the final waiter before editing. State the owner and stop condition.

1. Accept `context.Context` as the first parameter on request paths.
2. Derive child contexts only at the boundary that owns their cancellation.
3. Pass the same context to blocking I/O and `select` on `ctx.Done()`.
4. Call `cancel` exactly once via `defer` where it is created.
5. Make shutdown wait for started workers.

Verify with a test that cancels the context and observes worker completion. Run `go test ./...`; add `go test -race ./...` for shared state.
