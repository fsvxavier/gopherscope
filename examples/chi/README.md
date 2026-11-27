# chi

A small chi service with the GopherScope mounted under `/debug/gopherscope` with `chi.Mount` and `HandlerAt`, behind a real authorizer.

## What it shows

The API served under a public prefix on chi (RFC-0009 §5 R3, ADR-0002). `chi.Mount` hands the handler the full request path, so
`HandlerAt` strips the prefix itself; the links of the page and the `Location` headers carry it, and the bare prefix redirects to the
prefix with a slash. chi is a dependency of this example module only, not of the library (ADR-0002). Without `-token` the server answers
only `127.0.0.1`; with `-token` it requires the bearer token (RFC-0016 §5 R3, ADR-0011). No problem is planted here: the example shows
the mount, so its report has no finding.

## Run

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
./chi -record "$(mktemp -d)"
```

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./chi -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

## Expected output

`-record` prints `listening on 127.0.0.1:<port>`, runs one session over HTTP and writes `report.json` and `report.html` into the
directory given; the commands of this README write into a temporary directory, so `output/` changes only by `make examples-record`. The
output of each command is in `output/commands.txt`. Without `-record` the server prints the same first line and serves
until it is stopped; `timeout` stops it after 2 seconds, and the second command accepts that as exit status 124.

## Regenerate

```sh
make examples-record EXAMPLE=chi
```
