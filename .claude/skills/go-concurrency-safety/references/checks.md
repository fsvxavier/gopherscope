# Concurrency checks

- Sending to or receiving from a nil channel blocks forever; closing nil panics.
- The channel owner closes it; multiple independent senders require coordination.
- Do not copy values containing `sync.Mutex`, `sync.Once`, or `atomic` state.
- `select { default: }` in a loop can busy-spin.
- Pass the loop value into a goroutine when target Go version or code structure
  makes capture ambiguous.
- `context.Context` is the first parameter; do not store request context in structs.
