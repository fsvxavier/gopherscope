# Measurement commands

| Question | First command |
| --- | --- |
| Time and allocations | `go test -bench=Name -benchmem -count=10 ./pkg` |
| CPU hot path | `go test -bench=Name -cpuprofile=cpu.out ./pkg` |
| Allocation retention | `go test -bench=Name -memprofile=mem.out ./pkg` |
| Scheduling and blocking | `go test -trace=trace.out ./pkg` |

Inspect profiles with `go tool pprof` or `go tool trace`.
