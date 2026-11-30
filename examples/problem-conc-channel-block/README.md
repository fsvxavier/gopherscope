# problem-conc-channel-block

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Four producers send on an unbuffered channel to one slow consumer, so each send waits for the consumer for most of the window.

## What it shows

The symptom is latency at a hand-off between two stages: the producers are idle in a send, and the consumer is the slow one. The planted code is `produce` in [main.go](main.go): a send on an unbuffered channel, whose line the report points to, while `consume` takes 5 ms an item. The library reads the delta of the block profile over the window and reports `conc.channel_block` for each place where the accumulated wait per second of window passes `chan_wait_ratio` (RFC-0006 §5 R5, ADR-0013). The send is the subtype "slow consumer or unbuffered channel".

## Read the report

The defect of this example is planted in `main.produce`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="conc\.channel_block" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title names the wait: the sends on the channel add up to 7.9 s in the window of 2 s.

<!-- verify expect="Channel send waits [0-9.]+ s in total" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.produce`, the file `main.go` and the line 35, which is the line that sends one value on the channel with no `select` on a context:

<!-- verify expect="main\.produce" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="ch <- i" -->
```sh
sed -n '35p' main.go
```

**Evidence.** `wait_ratio` is 3.96 against the threshold of 1, and `delay` is the total time the sends waited. The numbers are measured; the page only rounds them.

<!-- verify expect="metric.{1,5}wait_ratio" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix sends inside a `select` with `ctx.Done()`, sizes the consumer by the real bottleneck and bounds the queue. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc.channel_block' || true
```

## Run

<!-- verify expect="conc\.channel_block main\.produce main\.go:[0-9]+" -->
```sh
./problem-conc-channel-block
```

<!-- verify expect="^$" reject="conc\.channel_block" -->
```sh
./problem-conc-channel-block -fixed
```

With `-fixed` the command prints nothing: the channel holds 64 items, the consumer takes one in 1 ms, and each producer waits 10 ms between sends, so no send waits for long.

## Expected output

The defect prints one finding: `conc.channel_block`, the function `main.produce` and the line of its send in `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from `make(chan int)` and a send with no pause, to `make(chan int, 64)` with a 10 ms pause after each send, and a consumer that takes an item in 1 ms.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-conc-channel-block
```
