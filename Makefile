# Comandos de desenvolvimento do módulo raiz. BE-F0-002 acrescenta os demais alvos.

.PHONY: build test

build:
	go build ./...

test:
	go test -race -timeout 30s ./...
