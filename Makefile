# Comandos de desenvolvimento do módulo raiz (CI em .github/workflows/ci.yml).

.PHONY: build test lint archtest coverage-check acervo-check doc-check record

build:
	go build ./...

test:
	go test -race -timeout 30s ./...

lint:
	go vet ./...
	test -z "$$(gofmt -l .)"
	golangci-lint run ./...

archtest:
	go test -race -timeout 30s ./internal/archtest/...

coverage-check:
	go test -race -timeout 30s -coverprofile=coverage.out ./...
	bash tools/coverage/check.sh 0

acervo-check:
	python3 Arch/_tools/check_ids.py Arch
	python3 Arch/Plano/check_order.py Arch/Plano/Backend
	python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend

doc-check:
	bash tools/doccheck/check.sh

# Regrava os perfis dos programas-cobaia com o Go ativo (AGENTS.md §6); o nome traz goX.Y, um arquivo por versão.
# -trimpath grava caminhos do módulo, e não o caminho da máquina de quem gravou.
record:
	go run -trimpath ./tools/record
