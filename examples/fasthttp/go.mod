module example.com/gopherscope-examples/fasthttp

go 1.26.0

require github.com/fsvxavier/gopherscope v0.0.0

require (
	github.com/fsvxavier/gopherscope/adapters/fasthttp v0.0.0
	github.com/valyala/fasthttp v1.79.0
)

require (
	github.com/google/pprof v0.0.0-20261118010117-084b33a85f63 // indirect
	github.com/klauspost/compress v1.20.4 // indirect
	github.com/molecule-man/go-brrr v1.3.1 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	golang.org/x/exp v0.0.0-20261124000051-d6646c509b6d // indirect
)

replace github.com/fsvxavier/gopherscope => ../..

replace github.com/fsvxavier/gopherscope/adapters/fasthttp => ../../adapters/fasthttp
