module example.com/gopherscope-examples/echo

go 1.26.0

require github.com/fsvxavier/gopherscope v0.0.0

require (
	github.com/fsvxavier/gopherscope/adapters/echo v0.0.0
	github.com/labstack/echo/v5 v5.4.7
)

require (
	github.com/google/pprof v0.0.0-20261118010117-084b33a85f63 // indirect
	golang.org/x/exp v0.0.0-20261124000051-d6646c509b6d // indirect
)

replace github.com/fsvxavier/gopherscope => ../..

replace github.com/fsvxavier/gopherscope/adapters/echo => ../../adapters/echo
