# problem-mem-read-all

A 16 MiB file is read whole into memory on each round, where streaming it would keep only a small buffer.

## What it shows

The symptom is an allocation as large as the file, once per request. The planted code is `defect` in [main.go](main.go): `os.ReadFile` on a temporary file of 16 MiB. The rule reads the allocation of the file size and names the call (RFC-0005 §5 R3); only the samples of the read itself count. The example creates and removes its temporary file in the system temporary directory. The growth threshold `mem.leak_min_growth_bytes` is raised to 64 MiB in [main.go](main.go), so that the transient buffer is not reported as a leak; the threshold belongs to the example (ADR-0013).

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
