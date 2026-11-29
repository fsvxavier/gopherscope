# problem-cpu-gc-pressure

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop allocates on every step while a large set stays reachable, so the collector has to mark it again and again.

## What it shows

The symptom is CPU spent in `runtime.mallocgc` and in the collector, with a large live set. The planted code is `defect` in [main.go](main.go): a loop allocates a 256-byte slice on each step, beside 1<<18 live objects. The library reports `cpu.gc_pressure` with the share of the collector and of `mallocgc`, and names the largest allocator in its evidence (RFC-0004 §5 R4).

## Read the report

The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="cpu\.gc_pressure" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the share of the CPU that the garbage collector takes: 54%.

<!-- verify expect="Garbage collector \(GC\) uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** this code has no function in its `location`: the collector is the runtime, so the rule names the allocators in the evidence (`alloc_space_top`) and not one frame of your code.

<!-- verify expect="function.{1,4}\x22\x22" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

**Evidence.** `gc_share` is 0.54 against the threshold of 0.25. Its `alloc_space_top` entries show the allocators that create the garbage, the biggest one above 99% of the allocated memory.

<!-- verify expect="metric.{1,5}gc_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix starts with the biggest allocator in the evidence, reuses buffers with `sync.Pool` and preallocates slices and maps with a known capacity. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu\.gc_pressure' || true
```

## Run

<!-- verify expect="cpu\.gc_pressure \(process\)" -->
```sh
./problem-cpu-gc-pressure
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-gc-pressure -fixed
```

With `-fixed` the command prints nothing.

## Expected output

The defect prints `cpu.gc_pressure (process)`. This finding is process-wide: it has no function, file or line by design, because the cost is the collector's and not one line's (RFC-0004 §5 R4 and §10.1). Its evidence names the largest allocator, in the report.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `make([]byte, 256)` inside the loop to one buffer allocated before the loop, which is sorted on each round. The loop allocates nothing.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-gc-pressure
```
