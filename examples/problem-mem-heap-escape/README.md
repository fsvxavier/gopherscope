# problem-mem-heap-escape

A constructor returns a pointer to a 16-byte struct, so every call allocates it on the heap.

## What it shows

The symptom is an allocation on each call of a small function, which the compiler could keep in the caller's frame. The planted code is `newItem` in [main.go](main.go). The rule is low severity: it lists the allocating line and tells the person to check the escape with `go build -gcflags='-m'` (RFC-0005 §5 R4).

## Run

<!-- verify expect="mem\.heap_escape main\.newItem main\.go:[0-9]+" -->
```sh
./problem-mem-heap-escape
```

<!-- verify expect="(?s).*" -->
```sh
./problem-mem-heap-escape -fixed
```

With `-fixed` the corrected version runs, and the report has no `mem.heap_escape` in this file.

## Expected output

The defect prints one finding: `mem.heap_escape`, the function `main.newItem` and the line in `main.go` that the defect marks. The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `return &item{ID: id}` to `return item{ID: id}`: the value is returned by copy and stays in the caller's frame.

The corrected run may print `cpu.hot_path` on its loop, which is the same loop that calls `newValue`. The test checks that `mem.heap_escape` is absent.

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-heap-escape
```
