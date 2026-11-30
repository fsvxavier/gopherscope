# `gopherscope` CLI

[English](cli.md) · [Português (Brasil)](cli.pt-BR.md) · [Español](cli.es-ES.md)

The CLI analyzes pprof profiles that have already been collected and prints the same report that the library returns (RFC-0013). The `collect` subcommand collects those profiles from a running process, through its `/debug/pprof`, and analyzes them right away (section `collect`). To collect from inside the process, use the library (`gopherscope.Run`) or the page of an example, and download the profile through the `profiles/{kind}` route (see [`integration.md`](integration.md)).

## Installation

The CLI has its own `go.mod` (`cmd/gopherscope/go.mod`), so it is not part of `go build ./...` at the root. From the root of the repository:

```bash
make build                     # generates bin/gopherscope
bin/gopherscope version
```

After the tag `cmd/gopherscope/v0.3.0` (not created yet), direct installation will be:

```bash
go install github.com/fsvxavier/gopherscope/cmd/gopherscope@v0.3.0
```

## Subcommands

| Subcommand | Function |
|---|---|
| `analyze` | analyzes one or more profile files and prints the report (JSON, HTML, CSV, DOCX, and PDF formats) |
| `collect` | collects the profiles of a recipe from a running process through `/debug/pprof` and analyzes them |
| `version` | prints the version of the binary |

## `analyze`

```
gopherscope analyze [opções] arquivo.pprof [arquivo.pprof ...]
```

Options (output of `analyze -h`, unchanged):

| Option | Default | What it does |
|---|---|---|
| `-format` | `json` | report format: `json`, `html`, `csv`, `docx`, or `pdf` |
| `-out` | (empty) | output file; without it, `json` and `csv` go to the standard output and the others to `gopherscope-report.<format>` |
| `-lang` | `pt-BR` | text language: `pt-BR`, `en-US`, or `es-ES` |
| `-fail-on` | (empty) | exits with 3 when there is a problem at this severity or above: `critical`, `high`, `medium`, `low`, or `info` |
| `-thresholds` | (empty) | JSON file with the thresholds by name, such as `{"cpu.hot_flat_share": 0.4}` |
| `-user-pkg` | (empty) | import prefix of the user's code; can be repeated. Without it, the CLI tries to infer the prefix from the profiles |
| `-verbose` | `false` | lists each step and its duration in the error output |

Option names follow the standard library `flag` package: `-format` and `--format` are both accepted.

Without `-user-pkg`, the CLI tries to infer the prefix and warns in the error output when it cannot; without a prefix, attribution uses the nearest frame. Pass `-user-pkg` whenever your service's code has a known prefix.

## `collect`

```
gopherscope collect [opções] http://host:6060/debug/pprof
```

Collects the profiles of the chosen recipe from the process and analyzes them, with the same report as `analyze`. The URL is the base of the process's pprof, already including the prefix (the CLI does not try to guess the path per framework). The process must expose the standard `/debug/pprof`: the `gopherscope` library is not required on the target.

Prerequisites on the target:

- the framework's pprof mounted and reachable by the CLI (table below);
- `block` and `mutex` only have samples if the target enabled the rates (`runtime.SetBlockProfileRate` and `runtime.SetMutexProfileFraction`). The CLI enables nothing on the target: if the profiles come back empty, the report says the target did not enable them;
- `goroutineleak` may not exist on the target (404): collection continues without it, with a warning.

pprof paths per framework (PRJ-06 §5):

| Framework | Package | Call |
|---|---|---|
| `net/http` | `net/http/pprof` | anonymous import registers `/debug/pprof/` on the `DefaultServeMux` |
| chi | `chi/v5/middleware` | `r.Mount("/debug", middleware.Profiler())` |
| gin | `github.com/gin-contrib/pprof` v1.5.8 | `pprof.Register(r)` |
| echo v4 | `github.com/labstack/echo-contrib/pprof` v0.50.1 | `pprof.Register(e)` |
| echo v5 | `github.com/labstack/echo-contrib/v5/pprof` v5.0.1 | `pprof.Register(e)` |
| fiber v3 | `fiber/v3/middleware/pprof` | `app.Use(pprof.New())` |
| fiber v2 | `fiber/v2/middleware/pprof` | `app.Use(pprof.New())` |
| fasthttp | `fasthttp/pprofhandler` | `pprofhandler.PprofHandler` |

Options:

| Option | Default | What it does |
|---|---|---|
| `-recipe` | `full` | recipe from PRJ-04 §4: `cpu-high`, `memory-growth`, `latency-low-cpu`, `gc-latency`, `goroutine-growth`, `stuck`, or `full` |
| `-window` | (from the recipe) | window of CPU, `block`, `mutex`, and `trace`, in whole seconds from 1s upward; the recipe's is 30 s, and 5 s for the trace |
| `-header` | (empty) | `Name: value` header sent with each request; can be repeated. The value does not appear in output or in logs |
| `-out-dir` | (temporary) | directory of the profiles; without it, a temporary directory whose path is printed to stderr and which is left for you |
| `-timeout` | `10s` | extra deadline of each request, on top of the window |
| `-format`, `-out`, `-lang`, `-user-pkg`, `-fail-on`, `-verbose` | | same as `analyze`; passed on to the analysis |

Collection follows the recipe's order: first the pair's snapshots, then the window (CPU, `block`, and `mutex` together), then the pair's second snapshot, which waits for the recipe's `PairGap` (60 s), and last the remaining profiles, one at a time. The target URL does not appear in the report.

Example, with a token in the header, the `heap` and `goroutine` recipe, and JSON output:

```bash
bin/gopherscope collect -recipe memory-growth -header "Authorization: Bearer $TOKEN" \
  -out-dir ./perfis -format json http://127.0.0.1:6060/debug/pprof
```

Do not expose `/debug/pprof` on the service's public port: pprof shows the running code and, with the right header, anyone who can reach it can read it too. Keep it on an internal port, or behind authentication, and point `collect` at that.

Only `http` and `https` are accepted. A certificate that does not verify is a read error (exit code 2); the CLI has no option to ignore it.

## Exit codes

| Code | When |
|---|---|
| 0 | the analysis ran and no problem reaches `-fail-on` |
| 1 | usage error: unknown option or subcommand, invalid value, no file, or `-out` pointing to an input file |
| 2 | no file could be read, or no profile could be analyzed |
| 3 | a problem reaches the severity given in `-fail-on` |

## Examples

Analyze a CPU profile and print the JSON:

```bash
bin/gopherscope analyze -format json -user-pkg example.com/minhaapp cpu.pprof
```

Generate the PDF in English, with the output into a file:

```bash
bin/gopherscope analyze -format pdf -lang en-US -out relatorio.pdf cpu.pprof
```

Use in a pipeline, failing the step when there is a critical problem, and keeping the report as an artifact:

```bash
bin/gopherscope analyze -format json -fail-on critical -out relatorio.json cpu.pprof
status=$?
if [ "$status" -eq 3 ]; then echo "critical problem found"; fi
exit "$status"
```

With `-fail-on critical`, exit code 3 makes the job fail; `-out` writes the report even when the code is 3.

Download a session's profile and analyze it, with the token from the example:

```bash
curl -H "Authorization: Bearer $TOKEN" -o cpu.pprof \
  http://127.0.0.1:8080/debug/gopherscope/sessions/$ID/profiles/cpu
bin/gopherscope analyze -format json cpu.pprof
```

## Difference from the page

The CLI analyzes the profile by what it contains; the page and the API analyze the session, which also has the instant, the recipe, and the session identifier. That is why the session's `trigger` field in the CLI report is `cli`, and `instance` is empty: the host of the process running the CLI is not the profiled process (ADR-0011). The problems, with function, file, and line, are the same for the same profile.

## Machine fields of the report

An offline `analyze` writes the session of the CLI run, not of the profiled process. These fields describe the process that runs the CLI (measured with `gopherscope analyze -format json` on `analysis/testdata/hotpath.cpu.go1.27.pprof`, go1.27.4):

| Field | What the CLI writes |
|---|---|
| `go_version` | the Go version of the CLI binary (`runtime.Version()`), for example `go1.27.4` |
| `gomaxprocs` | `GOMAXPROCS` of the CLI process |
| `num_cpu` | `runtime.NumCPU()` of the machine that runs the CLI |
| `uptime_ns` | time since the `gopherscope` package started in the CLI process (7 to 15 ms measured over several offline runs) |
| `main_module` | empty: the CLI does not take a main module from the binary for an offline session (it would be the CLI's own module) |
| `trigger` | `cli` |
| `instance` | empty (ADR-0011) |
| `steps` | `null`: an offline analysis has no recipe, so there is no collection step |
| `rates` | an object with the three fields at zero (`block_rate_ns`, `mutex_fraction`, `mem_profile_rate_bytes`): no sampling rate was set by a collection |

None of these fields describes the program that produced the profile. Use the same fields of a session of `Run` or of the API when you need the values of the profiled process (`main_module` is set there, from the build information of the profiled binary).
