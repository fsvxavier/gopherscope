# Comandos de desenvolvimento do módulo raiz (CI em .github/workflows/ci.yml).

.PHONY: build test integration live live-dashboards integrations lint archtest tidy-check examples e2e examples-record coverage-check acervo-check doc-check rbcheck record record-check bench apicheck apicheck-update

# Módulo do CLI gopherscope (BE-F3-008, RFC-0013 §3): tem go.mod próprio, por isso o go build ./... da raiz não o alcança. O binário
# vai para bin/gopherscope, e a versão confere a saída do binário.
build:
	go build ./...
	cd cmd/gopherscope && go build -o ../../bin/gopherscope .

test:
	go test -race -timeout 30s ./...
	cd cmd/gopherscope && go test -race -timeout 30s ./...

# Testes ao vivo (cobaias em processo, tag integration). -p 1 roda um pacote por vez: a fração de CPU medida por eles depende da carga
# que os outros pacotes põem nos núcleos (BE-F1-007, review M2 of PR #23).
integration:
	go test -tags=integration -race -timeout 30s -p 1 ./...

# Testes ao vivo (ADR-0022): Postgres e servidor HTTP lento em container, no módulo satélite tests/live. Antes do go test, o alvo faz o
# pull das imagens fixadas e o build do servidor, para que esses passos fiquem fora das janelas de coleta (ADR-0022 item 7). Sem Docker,
# o alvo avisa e os testes pulam com o motivo; com LIVE_REQUIRED=1 eles falham (ADR-0022 item 8).
LIVE_IMAGES = postgres:18.7-alpine golang:1.27.4-alpine alpine:3.24 testcontainers/ryuk:0.14.0
LIVE_STACK_IMAGES = otel/opentelemetry-collector-contrib:0.166.0 prom/prometheus:v3.16.0 grafana/loki:3.7.11 grafana/tempo:3.1.1 grafana/grafana:13.3.2

# O alvo não inclui ./dashboards nem ./pkg/stack: eles precisam da receita live-dashboards (que os roda). Com LIVE_REQUIRED=1 no CI, falhariam
# sem a stack e dividiriam com ela o projeto e as portas (review A1 do PR 101).
live:
	@if docker info >/dev/null 2>&1; then \
		for i in $(LIVE_IMAGES); do docker pull -q $$i >/dev/null || exit 1; done; \
		docker build -q -t gopherscope-slowsrv:live tests/live/slowsrv >/dev/null || exit 1; \
	else echo "live: docker info falhou; pull e build pulados. Quem decide pular é o TestMain, pelo provedor do testcontainers, que pode achar o socket padrão mesmo com DOCKER_HOST inválido"; fi
	cd tests/live && go test -v -count=1 -tags=live -race -timeout 30s -p 1 $$(go list -tags=live ./... | grep -v -e /dashboards -e /pkg/stack)

# Testes ao vivo dos dashboards (RFC-0017 §9 T9 a T14). O make remove qualquer stack que tenha sobrado (cmd/down), sobe a stack com cmd/up
# (que envia os comandos), inicia o feed contínuo em segundo plano (cmd/feed: uma rodada a cada 5 s até ser parado), espera o arquivo de
# pronto (até 300 s), roda ./pkg/stack e ./dashboards com go test -timeout 30s só contra os backends e, em qualquer resultado (trap), para o feed e derruba a stack com cmd/down.
# Sem Docker, os testes pulam com o motivo; com LIVE_REQUIRED=1 o alvo falha (ADR-0022 item 8). Exige make examples (os binários de T13
# e T14). O Ryuk fica desligado: sem isso, o reaper do testcontainers remove a stack quando cmd/up termina; a remoção é de cmd/down.
# Os três programas são compilados antes (go run devolve 1 para qualquer código de saída do filho, e o 2 de cmd/up é o "sem Docker"); eles,
# o arquivo de pronto e o log do feed ficam em bin/live-dashboards (ignorado pelo git).
LIVE_DASH_DIR = $(CURDIR)/bin/live-dashboards

live-dashboards: examples
	@if docker info >/dev/null 2>&1; then \
		for i in $(LIVE_STACK_IMAGES); do docker pull -q $$i >/dev/null || exit 1; done; \
	else echo "live-dashboards: docker info falhou; pull pulado"; fi
	mkdir -p $(LIVE_DASH_DIR)
	cd tests/live && export TESTCONTAINERS_RYUK_DISABLED=true; d=$(LIVE_DASH_DIR); fp=; u=0; rc=0; : > $$d/ready; \
	for c in up feed down; do go build -o $$d/$$c ./dashboards/cmd/$$c || exit 1; done; \
	cleanup() { if [ -n "$$fp" ]; then kill $$fp 2>/dev/null; wait $$fp 2>/dev/null; fi; \
		$$d/down || true; }; \
	trap cleanup EXIT; trap 'exit 130' INT TERM; \
	$$d/down >/dev/null 2>&1 || true; \
	go test -count=1 -tags=live -race -timeout 30s ./pkg/stack/ || exit 1; \
	$$d/up || u=$$?; rc=$$u; \
	if [ $$u -eq 0 ]; then \
		$$d/feed -ready $$d/ready 2>$$d/feed.log & fp=$$!; \
		n=0; until [ -s $$d/ready ] || ! kill -0 $$fp 2>/dev/null || [ $$n -ge 300 ]; do sleep 1; n=$$((n+1)); done; \
		if [ -s $$d/ready ]; then go test -count=1 -tags=live -race -timeout 30s -v ./dashboards/...; rc=$$?; \
		else cat $$d/feed.log; rc=1; fi; \
	elif [ $$u -eq 2 ]; then go test -count=1 -tags=live -race -timeout 30s -v ./dashboards/...; rc=$$?; fi; \
	exit $$rc

# Módulo de integração com OpenTelemetry (BE-F3-010, ADR-0016): testes com -race e o teste ao vivo com a tag integration. O CI roda
# o mesmo na matriz de satélites (.github/workflows/ci.yml).
integrations:
	cd integrations/otel && go test -race -timeout 30s ./... && go test -tags=integration -race -timeout 30s -run TestEndToEndExemplar ./...

lint:
	go vet ./...
	cd integrations/otel && go vet ./... && golangci-lint run ./...
	cd cmd/gopherscope && go vet ./... && golangci-lint run ./...
	test -z "$$(gofmt -l .)"
	golangci-lint run ./...
	cd tests/live && go vet -tags=live ./... && golangci-lint run --build-tags=live ./...

archtest:
	go test -race -timeout 30s ./internal/archtest/...

# Módulos sem diferença: go mod tidy -diff nos go.mod versionados (adapters, examples, exporters e tests/live), exceto os fixtures de
# internal/archtest/testdata (que são entradas do teste de arquitetura, não módulos do produto). O passo de tidy do CI cobria só a raiz; adapters/*, examples/* e tests/live não tinham
# nenhum, e o go.sum dos exemplos ficou sem golang.org/x/exp/trace depois da BE-F3-007.
tidy-check:
	@set -e; for m in go.mod adapters/*/go.mod examples/*/go.mod exporters/*/go.mod integrations/*/go.mod cmd/*/go.mod tests/live/go.mod tools/e2e/pdfref/go.mod; do \
		d=$$(dirname $$m); (cd $$d && go mod tidy -diff) || { echo "go mod tidy -diff falhou em $$d"; exit 1; }; \
	done

# Exemplos de uso (RFC-0016 §5 R7, ADR-0020 item 7): cada examples/<nome>/ é um módulo próprio, descoberto pela pasta.
# Para no primeiro erro e cita o nome do exemplo. bin/examples/<nome> é o binário que o README executa.
examples: tidy-check
	@set -e; mkdir -p bin/examples; \
	(cd cmd/gopherscope && go build -o ../../bin/gopherscope .); \
	for m in examples/*/go.mod; do \
		d=$$(dirname $$m); n=$$(basename $$d); echo "exemplo $$n"; \
		(cd $$d && go build -o ../../bin/examples/$$n . && go vet ./... && go test -race -timeout 30s ./...) || { echo "exemplo $$n falhou"; exit 1; }; \
	done
	go test -race -timeout 30s ./tools/examples/...

# Teste ponta a ponta por framework (BE-F2-010, RFC-0009 §9 T7): sobe os binários que examples compila em bin/examples/.
e2e: examples
	(cd tools/e2e/pdfref && go build -o ../../../bin/pdfref .)
	go test -tags=e2e -race -timeout 30s -count=1 ./tools/e2e/...

# Regrava output/ e output-fixed/ dos exemplos (RFC-0016 §5 R5). EXAMPLE=<nome> regrava um só; sem ele, todos. Não roda no CI.
examples-record:
	bash tools/examples/record.sh $(EXAMPLE)

coverage-check:
	go test -race -timeout 30s -coverprofile=coverage.out ./...
	bash tools/coverage/check.sh

acervo-check:
	python3 Arch/_tools/check_ids.py Arch
	python3 Arch/Plano/check_order.py Arch/Plano/Backend
	python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend

doc-check:
	bash tools/doccheck/check.sh

# Guias de diagnóstico (BE-F2-008, RFC-0015 §4.1): cada código do catálogo tem o seu guia e cada guia tem código; os blocos go
# com package compilam e os trechos passam pelo go/format. Convenção em Arch/Runbooks/README.md §9.1.
rbcheck:
	go run ./tools/rbcheck -catalog report/catalog -runbooks Arch/Runbooks/Backend

# Regrava os perfis dos programas-cobaia com o Go ativo (AGENTS.md §6); o nome traz goX.Y, um arquivo por versão.
# -trimpath grava caminhos do módulo, e não o caminho da máquina de quem gravou.
# O binário é construído em /tmp: com go run ele ficaria no cache de build, cujo caminho (com o home de quem grava) entra no mapeamento do perfil.
# Depois dos perfis, grava os traces de tracex/testdata/<goX.Y> (BE-F3-005); "traces" não regrava os perfis.
record:
	go build -trimpath -o /tmp/gopherscope-record ./tools/record
	/tmp/gopherscope-record
	/tmp/gopherscope-record traces
	/tmp/gopherscope-record rt

# Confere os sha256 dos perfis gravados com internal/testprog/MANIFEST.json, e os símbolos dos catálogos com os perfis de cada versão
# suportada (BE-F4-007, RFC-0003 §5 R6). Roda no CI em cada versão do Go (job go-matrix).
record-check:
	go run ./tools/record check
	go run ./tools/symcheck

# Benchmarks de custo (BE-F4-005, PRJ-08 §5, PRJ-09 §2). O benchmark é a única exceção ao -race (AGENTS.md §2): a instrumentação do
# -race distorce o tempo. Cada pacote roda à parte com -timeout de 20 min, porque -count 10 com o benchtime padrão passa de 30 s em
# pacotes com três benchmarks, e o -timeout de 30 s do go test cortaria a medição. BENCHOUT recebe a saída bruta. O benchstat é fixado
# por versão e não entra no go.mod (BE-F4-005). Leva vários minutos e não roda no CI.
BENCHOUT ?= bench.txt
BENCHSTAT = go run golang.org/x/perf/cmd/benchstat@v0.0.0-20260929162123-406019bb8b68
bench:
	: > $(BENCHOUT)
	for p in $$(go list ./...); do go test -run '^$$' -bench . -benchmem -timeout 20m -count 10 $$p >> $(BENCHOUT) || exit 1; done
	cd integrations/otel && go test -run '^$$' -bench . -benchmem -timeout 20m -count 10 ./... >> $(abspath $(BENCHOUT)) || exit 1
	$(BENCHSTAT) $(BENCHOUT)

# Superfície exportada de cada módulo (BE-F4-008): api/*.txt contra o código. apicheck falha quando algo mudou; apicheck-update
# regrava os arquivos, e a mudança entra no PR com a justificativa. Só a biblioteca padrão: sem dependência nova (PRJ-05 §3).
apicheck:
	go run ./tools/apicheck

apicheck-update:
	go run ./tools/apicheck -update

# Mutation testing (ADR-0019): gremlins fixado fora do go.mod. PKG lista os pacotes (padrão: detector e analysis);
# OUT recebe o JSON; o gate bloqueante só vale em detector/** (tools/mutation/gate.sh, piso 0.90 desde a v1.0.0).
# MUTATION_WORKERS (opcional) repassa --workers ao gremlins; sem ela vale o padrão dele. Ex.: MUTATION_WORKERS=1 make mutation PKG=./detector/rt/...
mutation:
	bash tools/mutation/run.sh "$(or $(PKG),./detector/... ./analysis/...)" "$(or $(OUT),$(or $(TMPDIR),/tmp)/gopherscope-mutation)"

mutation-test:
	bash tools/mutation/gate_test.sh
