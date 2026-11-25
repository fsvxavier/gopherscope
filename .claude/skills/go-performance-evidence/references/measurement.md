# Measurement selection

- `go test -bench` and `-benchmem`: repeatable microbenchmark and allocations.
- CPU/heap profiles: hot functions, retained memory, allocation sources.
- `go tool trace`: scheduling, goroutines, blocking, network and contention.
- `-race`: correctness check; it is not a performance measurement.
- Do not infer throughput from a single benchmark run or replace locks with atomics
  without measuring contention and scalability.
