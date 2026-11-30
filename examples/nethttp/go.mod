module example.com/gopherscope-examples/nethttp

go 1.26.0

require github.com/fsvxavier/gopherscope v0.0.0

require (
	github.com/phpdave11/gofpdi v1.0.14-0.20211212211723-1f10f9844311 // indirect
	github.com/pkg/errors v0.8.1 // indirect
	github.com/signintech/gopdf v0.38.6 // indirect
)

require (
	github.com/fsvxavier/gopherscope/exporters/pdf v0.0.0
	github.com/google/pprof v0.0.0-20261118010117-084b33a85f63 // indirect
	golang.org/x/exp v0.0.0-20261124000051-d6646c509b6d // indirect
)

replace github.com/fsvxavier/gopherscope => ../..

replace github.com/fsvxavier/gopherscope/exporters/pdf => ../../exporters/pdf
