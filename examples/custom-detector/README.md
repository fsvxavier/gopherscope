# custom-detector

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

The custom-detector example shows a detector of the user: a rule that is not in the catalog, registered with `WithDetectors`, that reads
the cpu profile through the public API of the library and reports its own finding (RFC-0003 §4.1, BE-F4-002).

## What it shows

`detector.go` declares the rule `acme.big_response`. It reports a function whose flat cpu time is above the threshold `acme.max_body`,
1 ms by default. The threshold is declared with `detector.DeclareThreshold` in `init`, so a `WithThresholds` call can change it
(ADR-0013). The program plants a busy function `render` in its own `main` package; the rule finds it, and the finding carries the
title, the why and the fix that the rule itself brings, because the catalog has no text for a code of the user. The report has no guide
for that code, so its `runbook` is empty.

## Integrate in 3 steps

1. Write a type with the four methods of `detector.Detector`: `Code`, `Needs`, `Detect`, and the rule in `Detect`. Declare its threshold in
   `init` with `detector.DeclareThreshold`, when the rule has a limit that the person should be able to change.
2. Register it beside the native ones with `gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...)` when the `Scope` is
   built; both run together, sorted by code. `WithDetectors` alone replaces the catalog. A code of the user cannot be a code of the
   catalog: `New` refuses it, and a repeated code too.
3. Read the report: the findings of the user carry the code of the rule, and the silenced ones (`WithSuppression`, or `--suppress` in the
   CLI) go to `Report.Suppressed` with their justification.

```go
s, err := gopherscope.New(gopherscope.WithLang("en-US"), gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...))
r, err := s.Run(context.Background(), collector.Recipe{Name: "custom-detector", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
```

## Read the report

The defect of this example is the busy function `render` in `main.go`. The report written by `-record` has the finding of the rule in
`output/report.json`; the commands below read it.

<!-- verify expect="acme\.big_response" -->
```sh
grep -n '"code": "acme.big_response"' output/report.json
```

The title is the one the rule brings, not a catalog text.

<!-- verify expect="Resposta grande montada em um laço" -->
```sh
grep -n '"title"' output/report.json
```

The evidence is the flat cpu time of the function, in nanoseconds, against the threshold.

<!-- verify expect="cpu\.flat" -->
```sh
grep -n '"metric": "cpu.flat"' output/report.json
```

The runbook is empty: the code has no guide in the catalog.

<!-- verify expect="(?m)^1$" -->
```sh
grep -c '"runbook": ""' output/report.json
```

## Run

<!-- verify expect="acme\.big_response main\.render main\.go" -->
```sh
./custom-detector
```

Each finding prints its code, its function and its file and line.

## Expected output

The command above prints one line per finding: the code `acme.big_response`, the function `main.render` and the file `main.go`. The full
report is in [output/report.json](output/report.json), and the page is in [output/report.html](output/report.html).

## Regenerate

```sh
make examples-record EXAMPLE=custom-detector
```
