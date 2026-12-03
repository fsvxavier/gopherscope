# Code Review — PR #36

**PR:** [BE-F1-019: testes ao vivo com Docker e testcontainers-go (tests/live)](https://github.com/fsvxavier/gopherscope/pull/36)
**Merge:** `feat/BE-F1-019` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 02:32:45

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (2)

### [M1] Teste de ordem: TestIdleServerLive reprovava com go test -shuffle (CORRIGIDO no commit 5920ce5)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** foco de revisão (ordem dos arquivos)
- **Área:** `tests/live/idle_live_test.go:1-8 · tests/live/README.md`

**📋 Descrição**

O teste ocioso afirmava zero achados io.* em qualquer parte do dump, e dependia de rodar antes de ioint_live_test.go (ordem alfabética dos arquivos) porque as cobaias deixam goroutines esperando o servidor depois de retornar (RoundTrip com context.Background()). Com a ordem alterada, o achado io.conn_pool_starvation de httppool.RunURL.func1 aparece no dump do teste ocioso.

**💥 Impacto**

Falso vermelho com -shuffle, com renomeação de arquivo ou com inclusão de teste novo antes dele; o go test não embaralha por padrão, então o CI atual passa.

**🔁 Como reproduzir**

go test -c -tags=live -race; rodar o binário com -test.shuffle=2 e -test.shuffle=4 (docker disponível): TestIdleServerLive falha em 2 de 4 sementes (1 e 3 passam).

**✅ Exemplo de correção**

```
Ignorar achados cuja Location.File começa em internal/testprog/ (nunca são código do servidor ocioso). Aplicado: o teste filtra esses achados antes de afirmar vazio; README e cabeçalho atualizados.
```

**🧪 Testes de regressão**

go test -tags=live -race -timeout 60s -shuffle=2 e -shuffle=4 passam depois da correção (executado). Alternativas mais fortes, se o owner preferir: rodar o teste ocioso em subprocesso, ou fechar as cobaias com Transport.CloseIdleConnections e drenar no cleanup.

**🔎 Validação**

Reproduzido empiricamente antes e depois da correção, sementes 2 e 4.

---

### [M2] DOCKER_HOST=unix:///nonexistent não simula ausência de Docker: o teste roda ao vivo e passa, também com LIVE_REQUIRED=1  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** foco de revisão (caminho sem Docker)
- **Área:** `Makefile:21-25 · Arch/Plano/Backend/Tarefas/F1/BE-F1-019.md (Verificação e passo 7)`

**📋 Descrição**

testcontainers-go v0.45.0 tenta, em ordem, tc.host, DOCKER_HOST, contexto, /var/run/docker.sock e rootless (internal/core/docker_host.go, extractDockerHost). Com DOCKER_HOST inválido ele cai no socket padrão e conecta. Já o 'docker info' do Makefile usa a CLI, que respeita DOCKER_HOST, falha e imprime 'live: Docker indisponível; os testes ao vivo pulam', mas em seguida os testes rodam ao vivo e passam (exit 0). Os dois comandos da verificação ('DOCKER_HOST=... make live' e 'LIVE_REQUIRED=1 DOCKER_HOST=... make live') não provam o pulo nem a falha.

**💥 Impacto**

O aviso do Makefile mente nesse cenário e a prova de aceite do caminho sem Docker, como escrita, não prova nada. O código em si está correto: reproduzi o caminho real (abaixo) e ele pula com motivo e falha com LIVE_REQUIRED=1.

**🔁 Como reproduzir**

DOCKER_HOST=unix:///nonexistent make live => aviso de indisponível e 5 testes PASS, exit 0. Reprodução fiel: unshare -rm sh -c 'mount -t tmpfs tmpfs /run && HOME=<dir vazio> DOCKER_HOST=unix:///nonexistent live.test -test.v' => 5 SKIP com 'Docker indisponível: ...', lista de pulados e exit 0; com LIVE_REQUIRED=1 => mensagem e exit 1.

**✅ Exemplo de correção**

```
Registrar na entrega e no README a reprodução com unshare (ou com PATH/HOME isolados e socket indisponível) como prova do caminho sem Docker; opcionalmente fazer o Makefile só avisar quando 'docker info' falhar E LIVE_REQUIRED não estiver definido, ou remover o aviso e deixar a decisão ao TestMain, que é a fonte única (ADR-0022 item 8).
```

**🧪 Testes de regressão**

TestDecide cobre a função pura; a prova ponta a ponta fica manual (unshare) porque o CI sempre tem Docker.

**🔎 Validação**

Saídas coladas no relatório da entrega; leitura de docker_host.go da v0.45.0.

---

## 🔵 Baixo (2)

### [B1] Lint e vet do satélite não rodam em make lint nem no CI; o depguard próprio fica inerte  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco de revisão (tests/live/.golangci.yml)
- **Área:** `Makefile:28-31 · .github/workflows/ci.yml · tests/live/.golangci.yml`

**📋 Descrição**

golangci-lint run ./... e go vet ./... na raiz não entram no módulo tests/live. O .golangci.yml do satélite (allow list estrita, r5 e r6 mantidas, sem afrouxar nada) só vale se alguém rodar a ferramenta dentro do satélite. A r6 em si continua protegida pelo archtest do módulo raiz, que varre o satélite.

**💥 Impacto**

Regressão de lint, de godoc (revive exported) ou de import proibido no satélite passa sem alarme em make lint e no CI.

**🔁 Como reproduzir**

Remover um comentário de exportado em tests/live/pkg/ctr/ctr.go e rodar make lint: passa.

**✅ Exemplo de correção**

```
No alvo lint: cd tests/live && go vet -tags=live ./... && test -z "$(gofmt -l .)" && golangci-lint run --build-tags=live ./... (executei à mão: 0 issues).
```

**🧪 Testes de regressão**

make lint falha com o comentário removido.

**🔎 Validação**

golangci-lint run --build-tags=live ./... em tests/live: 0 issues; go vet -tags=live: ok. Alteração de Makefile fora de Arquivos: precisa de decisão do owner, por isso não apliquei.

---

### [B2] TestIdleServerLive pode não manter 50 conexões keep-alive simultâneas  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** leitura de código
- **Área:** `tests/live/idle_live_test.go:35-45`

**📋 Descrição**

Os 50 pedidos são sequenciais e o corpo é fechado sem ser lido; o Transport pode reaproveitar uma só conexão ou fechar a anterior. O teste afirma 'ausência de achado' com um servidor possivelmente com poucas conexões ociosas, o que enfraquece T5 de RFC-0007 §9.

**💥 Impacto**

T5 pode passar sem exercitar 50 goroutines de servidor em IO wait.

**🔁 Como reproduzir**

Contar as goroutines net/http.(*conn).serve no dump durante a janela (não executado).

**✅ Exemplo de correção**

```
Abrir as 50 conexões em paralelo (goroutines com WaitGroup), ou ler o corpo até EOF e manter requisições concorrentes; afirmar no teste a contagem de net/http.(*conn).serve no perfil.
```

**🧪 Testes de regressão**

Asserção de que o dump tem pelo menos 50 grupos net/http.(*conn).serve.

**🔎 Validação**

Leitura de código; contagem não medida.

---


## ❌ Descartados (falsos-positivos)

### [D1] Desvio r6: cobaias HTTP usam http.Transport.RoundTrip

- **Área:** `internal/testprog/slowhttp/main.go · internal/testprog/httppool/main.go`

**Motivo:** Não é defeito. Os símbolos que o detector lê (net/http.(*Transport).roundTrip, (*persistConn).roundTrip, getConn, queueForIdleConn; detector/ioint/extcall.go:40-49) ficam abaixo de Transport.RoundTrip. Só somem os quadros (*Client).Do, do e send, que o catálogo não usa. Perfis regravados: slowhttp com 80 grupos em persistConn.roundTrip, httppool com 30 em Transport.roundTrip e 29 em getConn. Recomendação: (c) manter RoundTrip; (b) é impossível agora (cmd/gopherscope/pkg/httpclient não existe) e o wrapper traria timeouts que mudariam a cobaia defeituosa; (a) enfraquece r6 por ADR sem ganho.

---

### [D2] Caminhos absolutos nos perfis de detector/ioint

- **Área:** `detector/ioint/testdata`

**Motivo:** go tool pprof -raw nos 10 .pprof e grep nos .txt: 0 ocorrências de /home, /mnt e /Users.

---

### [D3] Ryuk, containers e versões

- **Área:** `tests/live/pkg/ctr/ctr.go`

**Motivo:** Ryuk testcontainers/ryuk:0.14.0 subiu (log), nenhum container deste trabalho sobrou no docker ps -a, e testcontainers-go v0.45.0, postgres v0.45.0, pgx v5.13.0 e as imagens fixadas conferem com o ADR-0022 item 6 e a seção Versões conferidas.

---


---

## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** M1 corrigido no commit `5920ce5`; M2 e B1 pedem decisão do owner (Makefile fora de `Arquivos:`); B2 é melhoria.

Revisado: PR #36, branch `feat/BE-F1-019` (head `c3c49aa` + `5920ce5`), tarefa BE-F1-019, ADR-0022 inteiro, RFC-0007 §9 T1 a T5.

| Verificação | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check integration` | todos exit 0; cobertura 99.5% |
| `go list -deps ./... \| grep -E 'testcontainers\|jackc/pgx'` | sem saída; testcontainers e pgx só em `tests/live/go.mod` |
| `make live` (Docker) | ok, 5 testes PASS, sem pulo; janelas: idle 2,01 s, sqlpool 4,11 s, nplus 4,22 s, slowhttp 4,06 s, httppool 4,05 s = 18,45 s < 30 s; pacote 25,8 s com `TestMain` fora do alarme |
| `tests/live`: `go vet -tags=live`, `gofmt -l`, `go mod tidy && go mod verify`, `golangci-lint --build-tags=live` | limpos, sem diff no go.mod/go.sum |
| Caminho sem Docker (ver M2) | `DOCKER_HOST=unix:///nonexistent` não reproduz; com `unshare -rm` e `/run` vazio: 5 SKIP com motivo e lista de pulados, exit 0; com `LIVE_REQUIRED=1`: mensagem e exit 1 |
| Ryuk e containers | Ryuk `0.14.0` subiu; nenhum container deste trabalho sobrou |
| Perfis regravados | 0 caminhos absolutos (`/home`, `/mnt`, `/Users`) em 10 `.pprof` e 6 `.txt` |
| Godoc | em inglês nos arquivos novos; `doc-check` ok |

**Desvio r6 (RoundTrip).** Recomendo (c), manter. O detector `io.*` lê `(*Transport).roundTrip`, `(*persistConn).roundTrip`, `getConn` e `queueForIdleConn`, todos abaixo de `Transport.RoundTrip`; perfil regravado de slowhttp: 80 grupos em `persistConn.roundTrip`; httppool: 30 em `Transport.roundTrip` e 29 em `getConn`. Só somem `(*Client).Do/do/send`, que o catálogo não usa. (b) não é possível (o wrapper `cmd/gopherscope/pkg/httpclient` ainda não existe) e (a) afrouxa r6 por ADR sem ganho.

**Sem conferência:** CI remoto (ignorado a pedido); contagem real de conexões do teste ocioso (B2); se as sobras de `goleakchan` nos perfis de slowhttp já existiam antes desta PR; os `.pprof` do go1.26 só pela leitura dos perfis gravados, sem regravar.
