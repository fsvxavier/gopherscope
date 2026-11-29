module example.com/gopherscope-examples/fiberv2

go 1.26.0

require github.com/fsvxavier/gopherscope v0.0.0

require (
	github.com/fsvxavier/gopherscope/adapters/fiberv2 v0.0.0
	github.com/gofiber/fiber/v2 v2.52.16
)

require (
	github.com/phpdave11/gofpdi v1.0.14-0.20211212211723-1f10f9844311 // indirect
	github.com/pkg/errors v0.8.1 // indirect
	github.com/signintech/gopdf v0.38.6 // indirect
)

require (
	github.com/andybalholm/brotli v1.1.0 // indirect
	github.com/fsvxavier/gopherscope/exporters/pdf v0.0.0
	github.com/google/pprof v0.0.0-20261118010117-084b33a85f63 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/compress v1.17.9 // indirect
	github.com/mattn/go-colorable v0.1.13 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/mattn/go-runewidth v0.0.16 // indirect
	github.com/rivo/uniseg v0.2.0 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	github.com/valyala/fasthttp v1.51.0 // indirect
	github.com/valyala/tcplisten v1.0.0 // indirect
	golang.org/x/exp v0.0.0-20261124000051-d6646c509b6d // indirect
	golang.org/x/sys v0.32.0 // indirect
)

replace github.com/fsvxavier/gopherscope => ../..

replace github.com/fsvxavier/gopherscope/adapters/fiberv2 => ../../adapters/fiberv2

replace github.com/fsvxavier/gopherscope/exporters/pdf => ../../exporters/pdf
