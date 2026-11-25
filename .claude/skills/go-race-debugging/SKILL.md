---
name: go-race-debugging
description: Diagnose a Go data race, deadlock, goroutine leak, blocked test, or nondeterministic concurrent failure. Use after race detector output, timeout stacks, or an intermittent concurrency failure.
---

# Go race debugging

Read [loop.md](references/loop.md). Reproduce before editing; a passing rerun is not evidence of a fix.

1. Run the narrow test with `-race -count=50` when feasible.
2. Read both conflicting stacks and find the unprotected shared object.
3. Choose one owner and one synchronization mechanism.
4. Add a deterministic regression test for the protocol, not a `time.Sleep`.
5. Run the narrow test, then `go test -race ./...`.

Do not silence a race by extending a timeout or adding arbitrary locking.
