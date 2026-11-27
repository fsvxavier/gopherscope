# problem-mem-leak

A package map gains one 256 KiB entry on each step and never loses one, so its in-use space grows for the whole window.

## What it shows

The symptom is memory that grows with time and never comes back. The planted code is `defect` in [main.go](main.go). The session takes two heap snapshots 1 s apart, each after a garbage collection (`ForceGC`, so the profile does not lag behind the earlier session of the same process), and the rule compares the growth of each allocation site (RFC-0005 §5 R1, `mem.leak`, medium confidence). The growth threshold `mem.leak_min_growth_bytes` is lowered from the default to 1 MiB in [main.go](main.go): the window is two seconds, and the default growth would not show in it. The threshold belongs to the example; the default stays in the library (ADR-0013).

## Run

<!-- verify expect="mem\.leak main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-leak
```

<!-- verify expect="^$" -->
```sh
./problem-mem-leak -fixed
```

With `-fixed` the command prints nothing.

## Expected output

The defect prints one finding: `mem.leak`, the function `main.defect` and the line of the map assignment in `main.go`.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `cache[i] = block` on every step to `bounded[i%4] = block`: four keys are filled when the program starts and overwritten in turn, so the map does not grow during the session.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-leak
```
