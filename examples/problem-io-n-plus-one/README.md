# problem-io-n-plus-one

A list makes one query for each of its fifty items, in a loop, where one query for the whole list would do.

## What it shows

The symptom is a request whose database time grows with the number of rows it lists: each row costs a round trip. The planted code is `listOrders` in [main.go](main.go): a loop that calls `getItem`, the data-access entry point, once for each item. The database is an in-process driver of `pkg/sqltest` that spends 1 ms of CPU in each query, so the cost shows in the CPU profile, and no network leaves the process (ADR-0021 item 5). The library reads the CPU profile and reports `io.n_plus_one` on the line of the loop's call to `getItem`, when that line takes more than `nplus_share` of the samples that run through `database/sql` and those samples pass `nplus_min_share` of the profile (RFC-0007 §5 R3, ADR-0013). The confidence of this rule is always `low`: the profile shows the concentration, and the README of the finding tells the reader to check that the call is inside a loop.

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
