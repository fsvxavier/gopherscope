# problem-mem-heap-escape

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A constructor returns a pointer to a 16-byte struct, so every call allocates it on the heap.

## What it shows

The symptom is an allocation on each call of a small function, which the compiler could keep in the caller's frame. The planted code is `newItem` in [main.go](main.go). The rule is low severity: it names the allocating line and tells the person to check the escape with `go build -gcflags='-m'` (RFC-0005 §5 R4).

## Read the report

The defect of this example is planted in `main.newItem`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="mem\.heap_escape" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title counts the small objects that the line sends to the heap: 96,601,538.

<!-- verify expect="Line sends [0-9,]+ small objects to the heap" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.newItem`, the file `main.go` and the line 35, which is the line that returns a pointer to a small struct, so the struct is allocated on the heap:

<!-- verify expect="main\.newItem" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="return &item\{ID: id\}" -->
```sh
sed -n '35p' main.go
```

**Evidence.** `alloc_objects` is 96601538 against the threshold of 100000, and `avg_object_bytes` is 16 against 128: many small objects, about 16 bytes each.

<!-- verify expect="metric.{1,5}alloc_objects" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix checks the escape with `go build -gcflags='-m'` before it changes anything; if it is confirmed, the function returns a value instead of a pointer. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.heap_escape' || true
```

## Run

<!-- verify expect="mem\.heap_escape main\.newItem main\.go:[0-9]+" -->
```sh
./problem-mem-heap-escape
```

<!-- verify expect="^$" -->
```sh
./problem-mem-heap-escape -fixed
```

With `-fixed` the command prints nothing.

## Expected output

The defect prints one finding: `mem.heap_escape`, the function `main.newItem` and the line of the `&item` return in `main.go`.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `return &item{ID: id}` to `return item{ID: id}`: the value is returned by copy and stays in the caller's frame.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-heap-escape
```
