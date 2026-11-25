# Debug loop

- Use goroutine stack dumps or `go tool trace` for blocked execution.
- A race detector report identifies two accesses; inspect their enclosing invariant too.
- A mutex fixes only accesses that all participating paths use.

Primary source: https://go.dev/doc/articles/race_detector
