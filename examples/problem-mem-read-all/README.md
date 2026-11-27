# problem-mem-read-all

A 16 MiB file is read whole into memory on each round, where streaming it would keep only a small buffer.

## What it shows

The symptom is an allocation as large as the file, once per request. The planted code is `defect` in [main.go](main.go): `os.ReadFile` on a temporary file of 16 MiB. The rule reads the allocation of the file size and names the call (RFC-0005 §5 R3). The example creates and removes its temporary file in the system temporary directory. The growth threshold `mem.leak_min_growth_bytes` is raised to 64 MiB in [main.go](main.go), so that the transient buffer is not reported as a leak; the threshold belongs to the example (ADR-0013).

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

The defect prints `mem.read_all` on the `os.ReadFile` line of `main.go`. When the rule does not fire on a run, the line shows `mem.alloc_churn` instead, because the two rules read the same allocation. The rule that fires depends on the moment of the snapshots, and `mem.read_all` fires in most runs.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `os.ReadFile` to `io.Copy` into `io.Discard` on an open file: the bytes are streamed, and no copy of the file is kept.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-read-all
```
