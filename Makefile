# Comandos de desenvolvimento do módulo raiz (CI em .github/workflows/ci.yml).

.PHONY: build test integration lint archtest coverage-check acervo-check doc-check record

build:
	go build ./...

test:
	go test -race -timeout 30s ./...

# Testes ao vivo (cobaias em processo, tag integration). -p 1 roda um pacote por vez: a fração de CPU medida por eles depende da carga
# que os outros pacotes põem nos núcleos (BE-F1-007, review M2 of PR #23).
integration:
	go test -tags=integration -race -timeout 30s -p 1 ./...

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
# O binário é construído em /tmp: com go run ele ficaria no cache de build, cujo caminho (com o home de quem grava) entra no mapeamento do perfil.
record:
	go build -trimpath -o /tmp/gopherscope-record ./tools/record
	/tmp/gopherscope-record

# Mutation testing (ADR-0019): gremlins fixado fora do go.mod. PKG lista os pacotes (padrão: detector e analysis);
# OUT recebe o JSON; o gate bloqueante só vale em detector/** (tools/mutation/gate.sh, piso 0.80).
mutation:
	bash tools/mutation/run.sh "$(or $(PKG),./detector/... ./analysis/...)" "$(or $(OUT),$(or $(TMPDIR),/tmp)/gopherscope-mutation)"

mutation-test:
	bash tools/mutation/gate_test.sh
