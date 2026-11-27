# problem-mem-read-all

A 16 MiB file is read whole into memory on each round, where streaming it would keep only a small buffer.

## What it shows

The symptom is an allocation as large as the file, once per request. The planted code is `defect` in [main.go](main.go): `os.ReadFile` on a temporary file of 16 MiB. The rule reads the allocation of the file size and names the call (RFC-0005 §5 R3). The example creates and removes its temporary file in the system temporary directory.

## Run

<!-- verify expect="mem\.(read_all|alloc_churn) main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-read-all
```

<!-- verify expect="(?s).*" -->
```sh
./problem-mem-read-all -fixed
```

With `-fixed` the corrected version runs, and the report has no `mem.read_all` in this file.

## Expected output

The defect prints one finding: `mem.read_all`, the function `main.defect` and the line in `main.go` that the defect marks. The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `os.ReadFile` to `io.Copy` into `io.Discard` on an open file: the bytes are streamed, and no copy of the file is kept.

**Gap:** `mem.read_all` and `mem.alloc_churn` claim the same `os.ReadFile` line, and the rule that wins depends on the moment of the snapshots, so the defect prints one of the two codes (about one run in three prints only `mem.alloc_churn` on this line). The test accepts either code on the line until the owner decides the claim order. The growth threshold of `mem.leak` is raised in [main.go](main.go) to 64 MiB, so that the transient buffer is not reported as a leak (the default would report it in about half the runs). This threshold is the example's, not the library's (ADR-0013).

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-read-all
```
