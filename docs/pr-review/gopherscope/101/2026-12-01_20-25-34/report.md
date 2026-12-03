# Code Review — PR #101

**PR:** [BE-F5-008: provar ao vivo que cada painel recebe dados](https://github.com/fsvxavier/gopherscope/pull/101)
**Merge:** `feat/BE-F5-008` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 20:25:34

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 6       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **9**.

---

## 🟠 Alto (1)

### [A1] `make live` (job de CI com LIVE_REQUIRED=1) passou a incluir os testes de dashboards e o teste de pkg/stack, que falham ou estouram o alarme sem a receita live-dashboards  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Foco Makefile / aceite da tarefa (`make live` verde)
- **Área:** `Makefile:31 · .github/workflows/ci.yml:128-129 · tests/live/dashboards/main_live_test.go:22-32 · tests/live/pkg/stack/stack_live_test.go:16-35`

**📋 Descrição**

O alvo `live` roda `go test -tags=live -p 1 ./...` em tests/live, e `./...` agora alcança `./dashboards/` e `./pkg/stack/`. Os testes de `dashboards` só leem backends que a receita `live-dashboards` sobe; sem ela, `skipWithoutStack` pula, e com `LIVE_REQUIRED=1` faz `t.Fatal`. O job `live` do CI roda exatamente `LIVE_REQUIRED=1 make live`. Além disso `TestUpDownComposeFile` sobe a stack real dentro do alarme de 30 s, com o mesmo projeto fixo `gs-f5-008-live` e as mesmas portas de `live-dashboards`. A tarefa pedia o alvo `live` (verificação: `make live` ok; `LIVE_REQUIRED=1 DOCKER_HOST=unix:///nonexistent make live` falha), e a RFC-0017 §9 T13 chama `make examples` de pré-requisito de `make live`; a implementação criou `live-dashboards` (registrado em §10.1) mas não separou os dois.

**💥 Impacto**

O job `live` do CI falha no merge: seis testes de `dashboards` com `LIVE_REQUIRED=1: Docker indisponível ou stack fora do ar`, e `TestUpDownComposeFile` sobe a stack em 25,0 s de 30 s (sem folga; em máquina mais lenta vira `panic: test timed out`, deixando containers). Localmente, `make live` com Docker perde 25 s e pode colidir com uma stack de `live-dashboards` em uso (mesmo projeto, mesmas portas).

**🔁 Como reproduzir**

cd tests/live && LIVE_REQUIRED=1 go test -count=1 -tags=live -race -timeout 30s ./dashboards/  (FAIL: TestReadmeCommands, TestDemoRealData, TestFeedSynthetic, TestBackendNames, TestExemplarLinksTrace, TestEveryPanelHasData). E: go test -count=1 -tags=live -race -timeout 30s -run TestUpDownComposeFile ./pkg/stack/  (ok 25.024s, sobe a stack inteira).

**✅ Exemplo de correção**

```
Makefile, alvo live: excluir os pacotes que só rodam sob live-dashboards:
-	cd tests/live && go test -v -count=1 -tags=live -race -timeout 30s -p 1 ./...
+	cd tests/live && go test -v -count=1 -tags=live -race -timeout 30s -p 1 $$(go list -tags=live ./... | grep -v -e /dashboards -e /pkg/stack)
E em tests/live/pkg/stack/stack_live_test.go: remover o teste (a stack é provada por live-dashboards) ou exigir uma variável que só a receita define.
```

**🧪 Testes de regressão**

No CI, um passo que rode `LIVE_REQUIRED=1 make live` num runner com Docker (já existe) deve ficar verde; localmente: `LIVE_REQUIRED=1 make live` sem nenhuma stack no ar passa, e `go list -tags=live ./... | grep -c dashboards` não aparece na linha do go test.

**🔎 Validação**

Reproduzido nesta revisão: a execução direta de `./dashboards/` com LIVE_REQUIRED=1 e sem stack falhou nos seis testes; o teste de pkg/stack passou em 25,0 s (stack real subida). O job de CI (ci.yml:128-129) roda `make live` com LIVE_REQUIRED=1.

---

## 🟡 Médio (2)

### [M1] Falha de `stack.Up` por prazo deixa a stack no ar, e `cmd/up` sai com 2 (pular), então a receita não roda `cmd/down`  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco trap/limpeza da receita
- **Área:** `tests/live/pkg/stack/stack.go:48-52 · tests/live/dashboards/cmd/up/main.go:51-58 · Makefile:50`

**📋 Descrição**

Em `Up`, quando `dc.Up` falha, a limpeza chama `dc.Down(ctx, ...)` com o mesmo `ctx` da subida. Se a falha é o próprio prazo (cmd/up usa 300 s), `ctx` já venceu e o `Down` falha em silêncio (erro descartado). `cmd/up` trata qualquer erro de `Up` como 'sem Docker' e devolve `exitSkipped` (2) quando não há LIVE_REQUIRED, e a receita só roda `cmd/down` quando `u != 2` (Makefile:50). Resultado: containers órfãos e os testes 'pulam' em vez de falhar, mesmo com Docker funcionando.

**💥 Impacto**

Containers `gs-f5-008-live-*` e portas 3000/3100/3200/4318/9090 ocupadas depois de uma subida lenta ou de um erro parcial, e falha real de infraestrutura contada como pulo (verde). Com LIVE_REQUIRED=1 o caminho é o de falha (exit 1) e `cmd/down` roda, então o efeito se limita à execução local sem a variável.

**🔁 Como reproduzir**

Chamar stack.Up com context.WithTimeout de 15 s sobre examples/dashboards/compose.yaml: retorna `network list: ... context deadline exceeded` e `docker ps` mostra 5 containers gs-f5-008-live-* ainda no ar (medido nesta revisão; removidos com bin/live-dashboards/down).

**✅ Exemplo de correção**

```
stack.go: usar um contexto próprio na limpeza:
-		_ = dc.Down(ctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true))
+		dctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
+		_ = dc.Down(dctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true))
+		cancel()
Makefile: rodar `$$d/down` também quando u=2 (ele é idempotente e não falha sem projeto), ou fazer cmd/up devolver 2 só quando o daemon do Docker não responde.
```

**🧪 Testes de regressão**

Teste ao vivo que sobe com prazo curto e confere por `docker ps` (via cliente de pkg/stack) que nenhum container do projeto sobrou; teste de tabela em cmd/up para o código de saída por tipo de erro, se a decisão for separar 'sem daemon' de 'falha da stack'.

**🔎 Validação**

Reproduzido com um programa descartável (removido): erro de prazo e 5 containers vivos depois. A limpeza com contexto vencido é leitura direta de stack.go:49.

---

### [M2] Prazo de 20 s por teste não cabe, somado, no alarme de 30 s do pacote: o `go test` pode abortar com panic e perder a mensagem com os alvos vazios  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco testes (repetição de até 20 s, pacote < 30 s)
- **Área:** `tests/live/dashboards/feed_live_test.go:21 · tests/live/dashboards/panels_live_test.go:63-110 · tests/live/dashboards/demo_live_test.go:35-80`

**📋 Descrição**

Cada teste cria `context.WithTimeout(ctx, deadline)` com `deadline = 20 s` fixo e independente do que os outros já gastaram. O pacote roda `-timeout 30s`, e a ordem alfabética é demo, feed, panels. Se um teste anterior gastar o seu prazo (por exemplo `TestDemoRealData` a 20 s numa falha real), o `TestEveryPanelHasData` nunca completa o seu: o runtime encerra com `panic: test timed out after 30s` e a mensagem final com os alvos vazios (o ponto do desenho) não é impressa.

**💥 Impacto**

Numa falha real ou numa stack lenta o diagnóstico (uid e título do painel) some e aparece só o dump de goroutines. No verde o pacote leva 2 a 13 s (run 3 desta revisão: 13,2 s, com T11 em 11 s e 12 tentativas), então hoje há folga; ela depende da sorte da primeira consulta.

**🔁 Como reproduzir**

Fazer dois testes consecutivos esgotarem os 20 s (por exemplo apontar M2 de T14 para um nome inexistente e O3 para `gopherscope_denied`): o segundo é interrompido pelo alarme de 30 s. Não reproduzido nesta revisão (análise do código e das medições).

**✅ Exemplo de correção**

```
Em main_live_test.go, um helper que respeita o alarme do pacote:
func pollCtx(t *testing.T) (context.Context, context.CancelFunc) {
	d := deadline
	if dl, ok := t.Deadline(); ok { if left := time.Until(dl) - 2*time.Second; left < d { d = left } }
	return context.WithTimeout(context.Background(), d)
}
e usar `pollCtx(t)` nos seis testes.
```

**🧪 Testes de regressão**

Teste de unidade do helper (sem tag) com `t.Deadline` simulado por função injetada, ou um teste ao vivo de prova negativa (O3 sem `_total`) que confira que a mensagem com o uid do painel aparece dentro de 30 s.

**🔎 Validação**

Leitura dos três arquivos e do Makefile (-timeout 30s). O run 3 mostrou T11 em 11 s (3 alvos vazios na primeira consulta, dado na tentativa 12): o consumo do prazo é real.

---

## 🔵 Baixo (6)

### [B1] `cmd/feed` só registra a falha ao gravar o arquivo de pronto, e a receita espera por ele sem limite  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco feed contínuo (arquivo de pronto) e receita
- **Área:** `tests/live/dashboards/cmd/feed/main.go:38-43 · Makefile:56`

**📋 Descrição**

Se `os.WriteFile(*ready, ...)` falha, o `Ready` apenas imprime o erro e o feed segue enviando. O laço `until [ -s $$d/ready ] || ! kill -0 $$fp` só termina quando o arquivo existe ou o feed morre; nenhum dos dois acontece.

**💥 Impacto**

A receita fica em laço infinito com a stack no ar (só Ctrl-C resolve, e o trap então limpa). Improvável (diretório bin/live-dashboards criado pela própria receita), mas o custo é um job pendurado.

**🔁 Como reproduzir**

Tornar bin/live-dashboards somente leitura depois de `mkdir -p` (ou apontar -ready para um caminho inválido) e rodar a receita.

**✅ Exemplo de correção**

```
No Ready, em caso de erro: registrar e chamar `stop()` (cancela o contexto) e devolver código 1 de `run`; ou limitar o laço da receita ao ReadyTimeout (por exemplo `n=0; until ... || [ $$n -ge 260 ]; do sleep 1; n=$$((n+1)); done`).
```

**🧪 Testes de regressão**

Teste de `run` com `-ready` num diretório inexistente: espera código 1 em poucos segundos (exige tornar o endpoint configurável, ver B5).

**🔎 Validação**

Leitura do código; não executado.

---

### [B2] A mensagem final de T11 pode trocar o motivo real por 'context deadline exceeded' nos alvos da última passada  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco testes (mensagem final com os alvos vazios)
- **Área:** `tests/live/dashboards/panels_live_test.go:88-110`

**📋 Descrição**

`fails` é zerado a cada passada e a passada final roda com o contexto que vence no meio dela: os alvos ainda não consultados voltam como `status 0, erro context deadline exceeded`, e a razão 'sem linha' (o diagnóstico útil) fica só em `firstPass` (que é impresso apenas quando tudo passa).

**💥 Impacto**

Na falha, a lista de alvos vazios é correta (todos os pendentes aparecem com uid e título), mas parte deles traz o erro de contexto no lugar de 'sem linha' ou 'valor 0'.

**🔁 Como reproduzir**

Tornar vários alvos vazios de modo que a última passada seja cortada pelos 20 s.

**✅ Exemplo de correção**

```
Guardar o motivo mais recente que não seja erro de contexto por alvo (`lastReason[check]`) e imprimir esse; ou imprimir também `firstPass` na falha.
```

**🧪 Testes de regressão**

Teste do laço com um `check.run` injetável que devolve vazio e contexto vencido, conferindo o texto final.

**🔎 Validação**

Leitura do código; a lista de nomes foi conferida, o texto do motivo não foi reproduzido.

---

### [B3] A regra depguard do OpenTelemetry vale para todo o satélite, não só para dashboards/feed  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco isolamento (AGENTS §3, depguard)
- **Área:** `tests/live/.golangci.yml:12-26`

**📋 Descrição**

O prefixo `go.opentelemetry.io/otel` entrou na lista `allow` da regra `satellite`, que cobre `**/*.go`. Qualquer pacote de tests/live passa a poder importar a API e o SDK do OTel, inclusive os exportadores OTLP/HTTP (cliente HTTP para o coletor), quando só `dashboards/feed` precisa deles. O módulo `compose` e o cliente HTTP dos backends ficam isolados em pkg/stack (verificado: nenhum import de `net/http` nos arquivos novos fora de pkg/stack; `net/http` em idle_live_test.go e slowsrv/main.go já existia).

**💥 Impacto**

Isolamento do AGENTS §3 mais fraco que o necessário; sem efeito hoje. Avaliação: o OTel no feed é aceitável (é o produto sob teste, não infraestrutura de terceiros), mas o escopo deveria ser o do feed.

**🔁 Como reproduzir**

Importar go.opentelemetry.io/otel em tests/live/pkg/stack/client.go: o lint passa.

**✅ Exemplo de correção**

```
Voltar a allow sem otel e acrescentar uma regra com `files: ["!**/dashboards/feed/**", "!**/dashboards/cmd/**"]` negando `go.opentelemetry.io/otel` (mesmo padrão de infra-only-pkg), mais a permissão só nos arquivos do feed.
```

**🧪 Testes de regressão**

`make lint` com um import de OTel temporário em pkg/stack deve falhar.

**🔎 Validação**

Leitura do .golangci.yml; `make lint` limpo (0 issues nos quatro módulos).

---

### [B4] RFC-0017 §4.2 marca `code_function_name`, `code_file_path` e `code_line_number` como conferidos, mas nenhum teste nem a saída de §10.1 os cobre  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco RFC §4.2 sem [não verificado] bate com a saída dos backends
- **Área:** `Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:111 · tests/live/dashboards/feed_live_test.go:108`

**📋 Descrição**

T10 confere cinco chaves de metadado do Loki; a linha de §4.2 diz 'conferido' para o conjunto com os três nomes `code_*`, e a saída registrada em §10.1 também só lista cinco. O feed sintético não leva Location, então só a demonstração (otel-demo) os emite. Conferi à mão contra a stack no ar nesta revisão: `{service_name="otel-demo"}` devolve `code_file_path`, `code_function_name`, `code_line_number`. Os nomes estão certos; falta o teste. O mesmo vale para os rótulos `gopherscope_evidence_metric` e `_role` (T14 cobre só `_role`).

**💥 Impacto**

Se a conversão de nomes do Loki mudar numa versão futura, a documentação mostraria consulta com nome errado sem teste que avise (ADR-0016 item 15).

**🔁 Como reproduzir**

Remover `code_function_name` de uma consulta: nenhum teste falha.

**✅ Exemplo de correção**

```
Em TestDemoRealData, depois do M3, consultar `{service_name="otel-demo"} | gopherscope_finding_code="cpu.hot_path"` e exigir as chaves `code_function_name`, `code_file_path` e `code_line_number` em `Metadata`.
```

**🧪 Testes de regressão**

O próprio teste acima, rodando em `make live-dashboards`.

**🔎 Validação**

Verificação manual contra o Loki da stack do run 3 desta revisão (chaves listadas).

---

### [B5] `feed.Run` não tem teste sem Docker: o endpoint OTLP é constante, e a lista de evidências é cópia sem teste de deriva  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco feed contínuo (contexto, shutdown, ReadyTimeout)
- **Área:** `tests/live/dashboards/feed/feed.go:38,256-310 · tests/live/dashboards/feed/feed_test.go`

**📋 Descrição**

O comportamento pedido (encerrar ao cancelar o contexto, desligar os provedores com contexto próprio, devolver erro no ReadyTimeout, criar o pronto só com todos os gates) foi lido no código e funciona nas três rodadas ao vivo (receita encerrou o feed com SIGTERM; nenhum processo ficou), mas nenhum teste de unidade o cobre. Tentei um teste com contexto já cancelado: `Run` devolve `context canceled` (os exportadores recusam o contexto vencido), então o caminho 'retorna nil ao parar' só é alcançável com o contexto vivo e o coletor em `127.0.0.1:4318`, constante que um teste hermético não deve usar (enviaria dado a um coletor real do desenvolvedor). `evidenceList` é cópia de integrations/otel/evidence_names.go; `TestEvidenceCodesAreCatalogCodes` confere só os códigos, não os pares.

**💥 Impacto**

Regressão em shutdown, ReadyTimeout ou nos gates só aparece no ciclo de 3,5 min do `live-dashboards`.

**🔁 Como reproduzir**

Remover o `defer` de Shutdown de feed.go: nenhum teste sem Docker falha.

**✅ Exemplo de correção**

```
Tornar o endpoint um campo de `Options` (padrão OTLPEndpoint) e testar `Run` com `httptest` como coletor falso (ReadyTimeout curto devolve erro com os gates abertos; cancelamento devolve nil e fecha as conexões). Para a lista, um teste que compare `evidenceList` com `integrations/otel` (o módulo já é dependência do satélite).
```

**🧪 Testes de regressão**

Os dois testes acima, sem tag, no pacote feed.

**🔎 Validação**

Execução do teste experimental (descartado) e leitura de feed.go.

---

### [B6] T12 confere o trace de `GET /x`, mas não afirma o do 'trace da sessão'; a causa do atraso de O1 e O4 na primeira consulta segue sem medida  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco testes / RFC §9 T12
- **Área:** `tests/live/dashboards/feed_live_test.go:143-209 · Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:301`

**📋 Descrição**

RFC-0017 T12 pede 200 do Tempo 'para esse trace e para o da sessão'. O teste só consulta o de `GET /x`; como as sessões do feed levam `Parent: parent`, os spans de sessão estão no mesmo trace, então a exigência é atendida na prática, mas sem asserção explícita. Em T11, no run 3, três alvos (O1 A, O4 A e B) vieram vazios na primeira consulta e passaram na tentativa 12 (cerca de 11 s); §10.1 admite que a causa não foi medida e a repetição de 20 s a cobre.

**💥 Impacto**

A repetição pode mascarar uma janela de rate que demora a ter pontos (comportamento visível ao usuário nos primeiros segundos do painel), e o teste passa mesmo assim.

**🔁 Como reproduzir**

Rodar `make -o examples live-dashboards` e ler o t.Logf de T11 (aparece em parte das rodadas).

**✅ Exemplo de correção**

```
Em T12, buscar também `{ name = "gopherscope.session" && resource.service.name = "..." }` e exigir que o trace id seja o mesmo (ou 200 do Tempo para ele). Para o atraso, medir com `query_range` de 5 s como feito para O8 e registrar em §10.1.
```

**🧪 Testes de regressão**

A asserção acima em TestExemplarLinksTrace.

**🔎 Validação**

Leitura do teste e do log do run 3: 'T11: 3 alvo(s) sem dado na primeira consulta, com dado depois de 12 tentativa(s)'.

---


## ❌ Descartados (falsos-positivos)

### [D1] Trap da receita não derruba a stack em INT/TERM

- **Área:** `Makefile:36-58`

**Motivo:** Refutado: `trap cleanup EXIT; trap 'exit 130' INT TERM` leva o EXIT a parar o feed e rodar cmd/down; a RFC §10.1 registra a medição do SIGINT. Os comandos são POSIX (`[ ]`, `until`, `kill -0`, `wait`, `$$!`); nada de bashismo. Três rodadas desta revisão terminaram com 0 containers gs-f5 e 0 processos feed/up.

---

### [D2] Caminho sem Docker sai com erro ou chama cmd/down

- **Área:** `Makefile:36-58`

**Motivo:** Refutado: `DOCKER_HOST=unix:///nonexistent make -o examples live-dashboards` saiu 0 com seis SKIP e motivo; com LIVE_REQUIRED=1 saiu com erro (make Error 1).

---

### [D3] Dado sintético com nome de cliente ou de serviço real

- **Área:** `tests/live/dashboards/feed/feed.go:35`

**Motivo:** Refutado: service.name é `gopherscope-dashboards-live` e `otel-demo`; nenhum nome real.

---

### [D4] Espera fixa (time.Sleep) e `go run` dentro do teste

- **Área:** `tests/live/dashboards`

**Motivo:** Refutado: grep sem `time.Sleep` e sem `go run` nos testes; a espera é `stack.Poll`, e T13/T14 usam os binários de make examples (executados por cmd/up).

---

### [D5] `metrics_flush_interval: 15s` sem fonte ou quebrando TestStackSettings

- **Área:** `examples/dashboards/collector/config.yaml:14-16`

**Motivo:** Refutado: a fonte (README do spanmetricsconnector v0.166.0, padrão 60 s) e a validação da imagem estão em §10.1; `go test -race -timeout 30s ./tools/dashboards/...` passa e a stack subiu três vezes com a configuração.

---


---

## Complemento da revisão (AGENTS.md §5)

**Revisado:** PR #101, branch `feat/BE-F5-008` (HEAD `b3cb2a5` + commit desta revisão), tarefa BE-F5-008, base `develop`. Skills lidas: `anti-hallucination`, `pr-review`, `golang-testing`, `go-context-lifecycle`, `golang-observability-opentelemetry` (esta última lida por seções: instalação, spans, health, shutdown, anti-padrões e boas práticas; os trechos de métricas Prometheus e slog não foram lidos).

**Veredito: aprovado com ressalvas.** A receita, o feed e os testes funcionam e deixam a máquina limpa; a ressalva A1 (alvo `live` e CI) deve ser tratada antes do merge, porque quebra o job `live`.

### Resultados

| Verificação | Resultado |
|---|---|
| `make -o examples live-dashboards`, rodada 1 | verde, 3m35s; pacote `dashboards` 2,5 s, `feed` 1,1 s |
| rodada 2 (seguida) | verde, 3m27s; 2,2 s e 1,2 s; `docker ps`: 0 containers `gs-f5`; 0 processos feed/up |
| rodada 3 (depois do commit desta revisão) | verde, 3m45s; `dashboards` 13,2 s (T11 com 12 tentativas, 3 alvos vazios na primeira consulta); 0 containers |
| `DOCKER_HOST=unix:///nonexistent make -o examples live-dashboards` | saída 0; seis SKIP com motivo |
| `LIVE_REQUIRED=1 DOCKER_HOST=unix:///nonexistent make -o examples live-dashboards` | falha (Error 1) |
| `make lint` (quatro módulos) | 0 issues |
| `make doc-check`, `make acervo-check` (ids, ordem, tarefas) | ok |
| `go test -race -timeout 30s ./tools/dashboards/...` | ok |
| `go vet -tags=live ./...` e `go mod tidy -diff` em tests/live; vet e tidy em examples/otel-demo | ok |
| `LIVE_REQUIRED=1 go test -tags=live ./dashboards/` sem stack | FAIL em seis testes (A1) |
| `go test -tags=live -run TestUpDownComposeFile ./pkg/stack/` | ok em 25,0 s de 30 s (A1) |

### Teste completado nesta revisão

`stack.PadTraceID` (tests/live/pkg/stack/client.go) extrai o preenchimento do trace id do Tempo até 32 dígitos (antes embutido em `getTraceIDs`, sem teste); `TestPadTraceID` em `stack_test.go` cobre 31, 32, 30, 0 e 33 dígitos, sem Docker. O T12 ao vivo usa a função (rodada 3 verde).

### Documentação do código (§7)

Arquivos novos e alterados têm cabeçalho separado de `package`, `doc.go` com `Package ...`, e godoc nos exportados (`make doc-check` ok). Regra de detector: não se aplica.

### Arquivos fora de `Arquivos:`

Justificados em RFC-0017 §10.1 (2026-12-01): `Makefile` (alvo `live-dashboards`, separado de `live`; ver A1), `cmd/feed|up|down`, `feed/`, `panels.go`, `panels_test.go`, `tests/live/.golangci.yml` (ver B3), `examples/dashboards/collector/config.yaml`, `examples/otel-demo/go.mod`. Os passos 1 a 6 da tarefa estão marcados; o passo 7 e a linha de status ficam com o orquestrador.
