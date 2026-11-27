# problem-cpu-serialization

A loop encodes the same payload to JSON again on each round, so the window is spent in `encoding/json`.

## What it shows

The symptom is a service whose CPU goes to serialization. The planted code is `defect` in [main.go](main.go): it calls `json.Marshal` on a payload of 512 records on every round. The library sums the `cum` of the serialization packages and charges it to the user caller (RFC-0004 §5 R2, threshold in ADR-0013), so the report points to `defect`.

## Run

<!-- verify expect="cpu\.serialization main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-serialization
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-serialization -fixed
```

With `-fixed` the corrected version runs, and the report has no `cpu.serialization` in this file.

## Expected output

The defect prints one finding: `cpu.serialization`, the function `main.defect` and the line in `main.go` that the defect marks. The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `json.Marshal` inside the loop to one `json.Marshal` before it: the bytes are kept, and the loop does not encode again. The window then keeps busy with a sort that is not serialization, so the profile is not idle.

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-serialization
```
