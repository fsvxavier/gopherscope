# problem-io-n-plus-one

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A list makes one query for each of its fifty items, in a loop, where one query for the whole list would do.

## What it shows

The symptom is a request whose database time grows with the number of rows it lists: each row costs a round trip. The planted code is `listOrders` in [main.go](main.go): a loop that calls `getItem`, the data-access entry point, once for each item. The database is an in-process driver of `pkg/sqltest` that spends 1 ms of CPU in each query, so the cost shows in the CPU profile, and no network leaves the process (ADR-0021 item 5). The library reads the CPU profile and reports `io.n_plus_one` on the line of the loop's call to `getItem`, when that line takes more than `nplus_share` of the samples that run through `database/sql` and those samples pass `nplus_min_share` of the profile (RFC-0007 §5 R3, ADR-0013). The confidence of this rule is always `low`: the profile shows the concentration, and the README of the finding tells the reader to check that the call is inside a loop.

## Read the report

The defect of this example is planted in `main.listOrders`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="io\.n_plus_one" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title says one line takes all the samples of the database calls: 100%.

<!-- verify expect="One line accounts for [0-9]+% of the CPU samples in database calls" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.listOrders`, the file `main.go` and the line 66, which is the line that calls the database once for each order, inside the loop:

<!-- verify expect="main\.listOrders" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="getItem\(ctx, db, id\)" -->
```sh
sed -n '66p' main.go
```

**Evidence.** `sql_share` is 0.995 against the threshold of 0.6, and `sql_total_share` is 0.8739 against 0.1: the database calls of this line are most of the work.

<!-- verify expect="metric.{1,5}sql_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix fetches everything at once with `WHERE id = ANY($1)` or a `JOIN`, and loads in batches. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.n_plus_one' || true
```

## Run

<!-- verify expect="io\.n_plus_one main\.listOrders main\.go:[0-9]+" -->
```sh
./problem-io-n-plus-one
```

<!-- verify expect="(?s).*" reject="io\.n_plus_one" -->
```sh
./problem-io-n-plus-one -fixed
```

With `-fixed` the command prints `cpu.busy_loop main.process main.go:<line>` and nothing about the database: the list is read with one query, and the rows are summed in the program's own code.

## Expected output

The defect prints one finding: `io.n_plus_one`, the function `main.listOrders` and the line of the `getItem` call in `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from one `getItem` per item in a loop to one `SELECT value FROM items` for the whole list, followed by the program's own work on the rows (`process`).

The corrected version has one other finding, and it is expected. `process` is a sum of squares over a table, repeated 10 000 times, which is CPU work in the program's own code, so the library reports `cpu.busy_loop` on it with severity `medium` (RFC-0004 §5 R6). It is not part of the N+1 problem and it is not a `high` or `critical` finding, so the test of the example allows it (RFC-0016 §10.1, 2026-11-27, item 3). It is in [output-fixed/report.json](output-fixed/report.json).

The library also needs the samples of the driver to reach the analysis. Until 2026-11-27 the self-exclusion dropped every sample with a frame of `pkg/sqltest`, which left this example with about 15 samples out of about 200 (RFC-0003 §10.1, 2026-11-27, BE-F1-018). The exemption now keeps `pkg/sqltest`, as it keeps `internal/testprog`.

## Regenerate

```sh
make examples-record EXAMPLE=problem-io-n-plus-one
```
