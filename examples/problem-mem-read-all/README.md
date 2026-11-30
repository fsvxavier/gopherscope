# problem-mem-read-all

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A 16 MiB file is read whole into memory on each round, where streaming it would keep only a small buffer.

## What it shows

The symptom is an allocation as large as the file, once per request. The planted code is `defect` in [main.go](main.go): `os.ReadFile` on a temporary file of 16 MiB. The rule reads the allocation of the file size and names the call (RFC-0005 §5 R3); only the samples of the read itself count. The example creates and removes its temporary file in the system temporary directory. The growth threshold `mem.leak_min_growth_bytes` is raised to 64 MiB in [main.go](main.go), so that the transient buffer is not reported as a leak; the threshold belongs to the example (ADR-0013).

## Read the report

The defect of this example is planted in `main.defect`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="mem\.read_all" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the memory the reads allocate: up to 7.2 GiB.

<!-- verify expect="Reading whole inputs into memory adds up to [0-9.]+ GiB" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.defect`, the file `main.go` and the line 50, which is the line that reads a whole file into one buffer:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="os\.ReadFile\(name\)" -->
```sh
sed -n '50p' main.go
```

**Evidence.** `alloc_space` is 7721287680 bytes against the threshold of 8388608, with `avg_object_bytes` of 16785408: each read takes a buffer as big as the file.

<!-- verify expect="metric.{1,5}alloc_space" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix processes the input as a stream with `io.Copy`, `json.Decoder` or `bufio.Scanner`; if the whole content is needed, it limits the size before the read. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.read_all' || true
```

## Run

<!-- verify expect="mem\.read_all main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-read-all
```

<!-- verify expect="(?s).*" reject="mem\.read_all" -->
```sh
./problem-mem-read-all -fixed
```

With `-fixed` the command may print other codes, and the test checks that `mem.read_all` is absent.

## Expected output

The defect prints one finding: `mem.read_all`, the function `main.defect` and the line of the `os.ReadFile` call in `main.go`. The rule
counts the read itself: the small allocation that `os.ReadFile` makes for the path lies below the read and does not count (RFC-0005 §10.1).

The correction is the diff from `os.ReadFile` to `io.Copy` into `io.Discard` on an open file: the bytes are streamed, and no copy of the file is kept.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-read-all
```
