module example.com/gopherscope-examples/echov4

go 1.26.0

require github.com/fsvxavier/gopherscope v0.0.0

require (
	github.com/fsvxavier/gopherscope/adapters/echov4 v0.0.0
	github.com/labstack/echo/v4 v4.16.6
)

require (
	github.com/google/pprof v0.0.0-20261118010117-084b33a85f63 // indirect
	github.com/labstack/gommon v0.5.0 // indirect
	github.com/mattn/go-colorable v0.1.15 // indirect
	github.com/mattn/go-isatty v0.0.22 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	github.com/valyala/fasttemplate v1.2.2 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/exp v0.0.0-20261124000051-d6646c509b6d // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
)

replace github.com/fsvxavier/gopherscope => ../..

replace github.com/fsvxavier/gopherscope/adapters/echov4 => ../../adapters/echov4
