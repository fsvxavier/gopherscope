# problem-cpu-serialization

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop encodes the same payload to JSON again on each round, so the window is spent in `encoding/json`.

## What it shows

The symptom is a service whose CPU goes to serialization. The planted code is `defect` in [main.go](main.go): it calls `json.Marshal` on a payload of 512 records on every round. The library sums the `cum` of the serialization packages and charges it to the user caller (RFC-0004 §5 R2, threshold in ADR-0013), so the report points to `defect`.

## Read the report

The defect of this example is planted in `main.defect`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="cpu\.serialization" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the share of the CPU that the serialization takes: 94%.

<!-- verify expect="Serialization uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.defect`, the file `main.go` and the line 50, which is the line that marshals the same payload to JSON on each pass of the loop:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="json\.Marshal\(payload\)" -->
```sh
sed -n '50p' main.go
```

**Evidence.** `share` is 0.9386 against the threshold of 0.15. `reflect_share` (0.0877) shows that part of the time goes to reflection, which a typed struct avoids.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix serializes once and reuses the bytes, and uses a typed struct instead of `map[string]any` on the hot path. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.serialization' || true
```

## Run

<!-- verify expect="cpu\.serialization main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-serialization
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-serialization -fixed
```

With `-fixed` the command prints nothing: the corrected version has no finding.

## Expected output

The defect prints one finding: `cpu.serialization`, the function `main.defect` and the line of the `json.Marshal` call in `main.go`.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `json.Marshal` inside the loop to one `json.Marshal` before it: the bytes are kept, and the loop does not encode again. The window then keeps busy with a sort that is not serialization.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-serialization
```
