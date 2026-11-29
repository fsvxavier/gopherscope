module example.com/gopherscope-e2e/pdfref

go 1.26.0

require (
	github.com/fsvxavier/gopherscope v0.0.0
	github.com/fsvxavier/gopherscope/exporters/pdf v0.0.0
)

require (
	github.com/phpdave11/gofpdi v1.0.14-0.20211212211723-1f10f9844311 // indirect
	github.com/pkg/errors v0.8.1 // indirect
	github.com/signintech/gopdf v0.38.6 // indirect
)

replace (
	github.com/fsvxavier/gopherscope => ../../..
	github.com/fsvxavier/gopherscope/exporters/pdf => ../../../exporters/pdf
)
