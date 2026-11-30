# Code Review — PR #29

**PR:** [BE-F1-014: detectores io.slow_external_call, io.conn_pool_starvation e io.n_plus_one](https://github.com/fsvxavier/gopherscope/pull/29)
**Merge:** `feat/BE-F1-014` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 21:36:14

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **7**.

---

## 🟠 Alto (1)

### [A1] R1 nunca dispara para handler HTTP que chama serviço externo (exclusão de (*conn).serve)  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** pr-review Sonnet 5.5 (Software Engineer Specialist)
- **Área:** `detector/ioint/extcall.go:86 · detector/ioint/extcall.go:150 (antes do commit 3f78543)`

**📋 Descrição**

extCall.Detect e siteGrowth descartavam todo grupo cuja pilha contém net/http.(*conn).serve (catálogo httpserver). A pilha de um handler esperando client.Do tem (*conn).serve na raiz, então era descartada. O servidor ocioso (T5) já não casava, pois a pilha dele não tem quadro de httpclient nem de sql; o filtro só produzia falso negativo. T5 e a cobaia slowhttp (sem servidor na pilha) não cobriam o caso.

**💥 Impacto**

O caso dominante em produção (serviço HTTP que chama outro serviço ou banco, sem timeout) ficava sem achado io.slow_external_call.

**🔁 Como reproduzir**

Pilha: pollWait, persistConn.roundTrip, cl.Fetch, app.Handle, (*conn).serve com 60 goroutines: 0 achados antes da correção.

**✅ Exemplo de correção**

```
Remover server(s) do if de Detect e do filtro de siteGrowth, e o catálogo httpserver (feito em 3f78543).
```

**🧪 Testes de regressão**

TestExtCallHandlerCall (adicionado em 3f78543), mantendo TestServerIdle.

**🔎 Validação**

Teste vermelho antes da correção (findings = [], want one on cl.Fetch), verde depois; QA completo verde. Corrigido nesta revisão; RFC-0007 §10.1 ganhou entrada.

---

## 🟡 Médio (3)

### [M1] R3 acusa quadros acima do ponto de entrada (run, harness; em app real, handler e main)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review Sonnet 5.5 (Software Engineer Specialist)
- **Área:** `detector/ioint/nplus.go:68-82 · Arch/RFC/RFC-0007-detectores-de-io-e-integracao.md §10.1 (rodada 2, R3)`

**📋 Descrição**

O laço acusa todo quadro do usuário acima do primeiro quadro database/sql, exceto o ponto de entrada. Num caminho único, todo chamador acima passa por 100% das amostras e supera nplus_share. Medido nos perfis gravados (Go 1.26 e 1.27): 3 achados por perfil: nplus.listOrders:42 (o correto), nplus.run:53 e testprog.Collect.func5:154 (harness), todos ratio 1,0. A prova negativa usa InFunc(nplus.fixed), o que esconde que a versão corrigida também acusa o harness acima de fixed.

**💥 Impacto**

Num app real com mais de 10% da CPU em database/sql, até uma consulta única legítima gera um achado em main.main, no handler e no serviço (confiança low, severidade low), escondendo o local do laço no meio de ruído e acusando código errado.

**🔁 Como reproduzir**

go test -run ZZ (sonda temporária, removida) sobre recordedCPU(nplus): três Findings por versão.

**✅ Exemplo de correção**

```
Acusar só o primeiro quadro do usuário acima do ponto de entrada (onde fica o laço): em nPlus.Detect, depois de achar entry, considerar apenas j = índice do primeiro quadro do usuário depois de entry; retirar o restante do laço. Atualizar a entrada de §10.1 'quadros acima do ponto de entrada'.
```

**🧪 Testes de regressão**

Teste do corrigido sem nenhum achado em nplus.* além do chamador direto; recorded: exatamente 1 achado por versão, em listOrders:42.

**🔎 Validação**

Evidência empírica acima. Médio: decisão de desenho que altera a regra registrada no RFC; não aplicada.

---

### [M2] R1 por contagem pode disparar em servidor movimentado com chamadas rápidas  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review Sonnet 5.5 (Software Engineer Specialist)
- **Área:** `detector/ioint/extcall.go:93-96 · Arch/RFC/RFC-0007-detectores-de-io-e-integracao.md §5 R1, §9 T5`

**📋 Descrição**

Com a extensão persistConn.roundTrip, toda requisição em voo conta. Um retrato com mais de 50 chamadas simultâneas dispara (em 500 req/s com 100 ms são cerca de 50 em voo), mesmo com chamadas saudáveis. T5 só cobre o servidor ocioso; não há teste de carga alta e rápida. Com a chamada de saída feita dentro do handler (A1 corrigido), o efeito aumenta. A confiança medium e o texto 'pode ser lentidão por um tempo' atenuam, mas não evitam o achado.

**💥 Impacto**

Falso positivo em serviços de alto volume.

**🔁 Como reproduzir**

Dump sintético com 60 goroutines em roundTrip, todas com poucos milissegundos de espera: dispara.

**✅ Exemplo de correção**

```
Com par de retratos, exigir crescimento positivo (siteGrowth > 0) ou espera de minutos para disparar por contagem; no retrato único, manter e rebaixar para low, ou registrar no RFC que o limiar é de carga em voo.
```

**🧪 Testes de regressão**

Teste com par de retratos estável (60 e 60) sem achado, e o de crescimento (10 para 60) com achado.

**🔎 Validação**

Leitura do código e do RFC; sem teste de carga real.

---

### [M3] Dumps gravados carregam centenas de goroutines de outras cobaias (6 arquivos, cerca de 6 MB e 136 mil linhas)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review Sonnet 5.5 (Software Engineer Specialist)
- **Área:** `tools/record/main.go · detector/ioint/testdata/*.goroutine.go1.2[67].dump.txt`

**📋 Descrição**

make record roda todas as cobaias no mesmo processo; os dumps de slowhttp, httppool e sqlpool trazem 1263 a 1633 goroutines, das quais 624 (no sqlpool) são de goleakchan, goleakhttp, workerpool e outras cobaias que vazam, e apenas 30 são do sqlpool. O dump não isola a cobaia, e as asserções só conferem a presença do achado, não a ausência de outros (os vazamentos de outras cobaias também são I/O e podem gerar achados de R1 e R2 no mesmo dump).

**💥 Impacto**

Repositório 6 MB maior sem necessidade; os testes gravados são menos precisos e podem passar por motivo errado; mudar a ordem das cobaias muda o dump.

**🔁 Como reproduzir**

grep -c '^goroutine ' detector/ioint/testdata/sqlpool.goroutine.go1.27.dump.txt: 1622; awk por testprog/sqlpool: 30; por cobaias que vazam: 624.

**✅ Exemplo de correção**

```
Em tools/record, gravar o dump de cada cobaia I/O num processo próprio (ou filtrar, ao gravar, os grupos sem o pacote da cobaia na pilha, com cabeçalho do dump preservado), e regravar com make record. Dump filtrado cai para poucas dezenas de KB.
```

**🧪 Testes de regressão**

Em recorded_test, afirmar que os achados vêm todos do local marcado (nenhum de testprog/goleak*).

**🔎 Validação**

Contagens medidas. Não corrigido: exige make record e mudança no gravador (fora do achado baixo e inequívoco).

---

## 🔵 Baixo (3)

### [B1] R1 com crescimento e conc.goroutine_leak podem emitir dois achados no mesmo local  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review Sonnet 5.5 (Software Engineer Specialist)
- **Área:** `detector/ioint/extcall.go:123-126 · detector/conc/leak.go · Arch/RFC/RFC-0003 §5 R9`

**📋 Descrição**

R9 funde só achados de mesmo código e local. Goroutines em chamada HTTP sem timeout que crescem geram conc.goroutine_leak (crescimento, medium) e io.slow_external_call (com evidência growth) na mesma linha. O RFC-0006 T2 já prevê o leak para goleak-http, então não é erro, mas o relatório mostra duas causas para um sintoma. Não achei exclusão de grupos de I/O em leak.go (busca por IO wait, poll, http: sem resultado). Não conferi por execução, pois não há acessor do registro.

**💥 Impacto**

Ruído no relatório; sem perda de dado.

**🔁 Como reproduzir**

Par de retratos em que o grupo de roundTrip cresce.

**✅ Exemplo de correção**

```
Decidir em BE-F1-015 (pipeline): correlacionar achados de códigos diferentes no mesmo local, ou citar um no outro.
```

**🧪 Testes de regressão**

Teste de pipeline em BE-F1-015.

**🔎 Validação**

Leitura de código.

---

### [B2] make integration: internal/iolive usa 17,4 s do limite de 30 s  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review Sonnet 5.5 (Software Engineer Specialist)
- **Área:** `internal/iolive/*_integration_test.go · Makefile (integration)`

**📋 Descrição**

Quatro testes ao vivo de cerca de 4 s cada, em série. Em 3 execuções do make integration e 3 diretas: 0 falhas, 17,43 a 17,52 s. Margem de cerca de 12 s; máquina carregada pode estourar o -timeout 30s.

**💥 Impacto**

Intermitência possível em CI lento.

**🔁 Como reproduzir**

go test -tags=integration -race -timeout 30s -count=1 ./internal/iolive/

**✅ Exemplo de correção**

```
Reduzir a janela de 2 s ou dividir o pacote; ou registrar o custo.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

6 medições, 0 falhas.

---

### [B3] R3 só lê CPU (RFC pede CPU ou allocs) e o texto diz 'consultas' para fração de amostras de CPU  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review Sonnet 5.5 (Software Engineer Specialist)
- **Área:** `detector/ioint/nplus.go:41 · report/catalog (texto io.n_plus_one)`

**📋 Descrição**

Needs lista só KindCPU, enquanto RFC-0007 §5 R3 diz 'perfil de CPU ou de allocs'. O título renderizado 'Uma linha concentra 70% das consultas ao banco' fala de consultas, mas o valor é a fração das amostras de CPU em database/sql. O texto de why traz 'indício', o que atenua.

**💥 Impacto**

Leitura enganosa leve; banco lento por latência (sem CPU) não aparece.

**🔁 Como reproduzir**

Renderizar o achado (seção 7).

**✅ Exemplo de correção**

```
Registrar em §10.1 que allocs fica de fora, e trocar 'consultas' por 'tempo de CPU nas chamadas ao banco' no catálogo (RFC-0015).
```

**🧪 Testes de regressão**

TestRenderTexts.

**🔎 Validação**

Leitura de código e saída renderizada.

---


## ❌ Descartados (falsos-positivos)

### [D1] pkg/sqltest viola r6 ou é importado por código de produção

- **Área:** `pkg/sqltest`

**Motivo:** Refutado: só internal/testprog/{sqlpool,nplus} e tools/record (via testprog, ferramenta de gravação) o importam; go list -deps de todos os pacotes de produção não o inclui; detector/ioint não importa database/sql; archtest verde.

---

### [D2] Perfil gravado editado à mão ou caminho de máquina em testdata

- **Área:** `detector/ioint/testdata`

**Motivo:** Refutado: grep por /home/ e /mnt/ em testdata sem resultado.

---


---

## Veredito e respostas às perguntas do owner

**Veredito: aprovado com ressalvas.** A1 (alto) foi corrigido nesta revisão (commit 3f78543). Ficam M1, M2 e M3 (médios, com correção sugerida) e B1 a B3.
Revisado: PR #29, branch feat/BE-F1-014 (head 8e8877a, mais 3f78543), tarefa BE-F1-014, contra RFC-0007 (§10.1, §3, §5, §9, §10), PRJ-04 §3.4 e §5, ADR-0017 §11, AGENTS.md §2, §3, §7. Skills lidas: `.claude/skills/pr-review/SKILL.md`, `golang-profile-goroutine/SKILL.md`, `go-pprof-profiling/SKILL.md` (cabeçalhos e trechos), `anti-hallucination/SKILL.md`.

1. **pkg/sqltest.** Respeita r6 e ADR-0017 §11: `database/sql` fica só em `pkg/`. Importadores: `internal/testprog/sqlpool`, `internal/testprog/nplus` e, indiretamente, `tools/record` (gravador, não produção). `go list -deps` de todos os pacotes fora de testprog e de sqltest não inclui `pkg/sqltest`, e `detector/ioint` não importa `database/sql` (casa por nome de símbolo). O alias `DB = sql.DB` faz sentido: `Open` devolve `*sql.DB`, e as cobaias o nomeiam como `*sqltest.DB` sem importar o pacote. Ressalva: `pkg/` é público no módulo raiz, então o driver de teste vira API importável por terceiros; `internal/` seria mais estrito, mas o r6 só admite `pkg/`.
2. **R1 com persistConn.roundTrip.** A extensão é necessária (RFC §10.1) e correta para o cliente. Achados: A1 (falso negativo em handler, corrigido) e M2 (falso positivo por carga em voo; T5 só cobre o servidor ocioso).
3. **Crescimento de R1.** Coerente com §5 R1 (par de retratos, nunca um retrato só; teste `TestExtCallNoGrowthWithoutPair`). Sobre duplicar com conc.goroutine_leak: R9 só funde mesmo código; ver B1 (leitura de código, sem execução).
4. **R3 e quadros acima do ponto de entrada.** Risco real e medido: M1 (3 achados por perfil gravado, dois deles em `run` e no harness).
5. **Teste ao vivo.** make integration x3: 0 falhas; internal/iolive 17,464 s (a 1ª, as demais em cache); mais 3 execuções diretas com -count=1: 17,454, 17,428 e 17,452 s, 0 falhas. Testes: Idle 0,24 s, SlowHTTP 4,06 s, HTTPPool 4,03 s, SQLPool 4,05 s, NPlus 4,02 s. Margem de cerca de 12 s para o -timeout 30s (B2).
6. **Tamanho dos dumps.** Não necessário: 6 dumps de 0,86 a 1,1 MB cada (cerca de 136 mil linhas, 6 MB); 1263 a 1633 goroutines por dump, das quais só dezenas são da cobaia (M3). Proposta: gravar cada cobaia de I/O em processo próprio ou filtrar no gravador os grupos sem o pacote da cobaia. Não apliquei: exige make record e mudança do gravador.
7. **Texto renderizado** (`go test -run TestRenderTexts -v ./detector/ioint/`):

| Código | Idioma | Título / Por quê / Correção |
|---|---|---|
| io.slow_external_call | pt-BR | **60 goroutines esperam uma chamada externa lenta.** Provavelmente este ponto do código tem 60 goroutines paradas esperando resposta de rede (HTTP ou banco). Pode ser uma dependência externa lenta por um tempo, sem defeito no seu código. A lentidão da dependência vira lentidão do serviço; sem prazo, vira vazamento de goroutine. Correção: Ponha context.WithTimeout em toda chamada externa e configure Timeout no http.Client; use QueryContext nas consultas. |
| io.slow_external_call | en-US | **60 goroutines wait on a slow external call.** Probably this point in the code has 60 goroutines stuck waiting for a network response (HTTP or database). It may be a slow external dependency for a while, with no defect in your code. The slow dependency becomes a slow service; without a deadline, it turns into a goroutine leak. Fix: Put context.WithTimeout on every external call and set Timeout on the http.Client; use QueryContext for queries. |
| io.conn_pool_starvation | pt-BR | **12 goroutines esperam uma conexão livre.** Este ponto do código tem 12 goroutines esperando uma conexão livre no pool. As requisições fazem fila por conexão, mesmo com o banco ou o serviço de destino ociosos. Correção: Ajuste SetMaxOpenConns, SetMaxIdleConns e MaxConnsPerHost à concorrência real, e feche rows e resp.Body com defer. |
| io.conn_pool_starvation | en-US | **12 goroutines wait for a free connection.** This point in the code has 12 goroutines waiting for a free connection in the pool. Requests queue up per connection, even with the database or target service idle. Fix: Tune SetMaxOpenConns, SetMaxIdleConns and MaxConnsPerHost to the real concurrency, and close rows and resp.Body with defer. |
| io.n_plus_one | pt-BR | **Uma linha concentra 70% das consultas ao banco.** Há indício de que este ponto do código concentra 70% das chamadas ao banco (database/sql); confira no código antes de mudar. Uma requisição pode fazer dezenas ou centenas de consultas, e a latência cresce com o tamanho da lista. Correção: Busque tudo de uma vez com WHERE id = ANY($1) ou JOIN, e carregue em lote. |
| io.n_plus_one | en-US | **One line accounts for 70% of database calls.** There are signs that this point in the code accounts for 70% of the database/sql calls; check the code before changing it. One request can make dozens or hundreds of queries, and latency grows with the size of the list. Fix: Fetch everything at once with WHERE id = ANY($1) or a JOIN, and load in batches. |

## QA (após 3f78543)

`make build test lint archtest doc-check acervo-check coverage-check`: exit 0 (golangci-lint 0 issues; cobertura 83,0%, limiar 0 nesta fase). `make integration`: verde. `bash tools/checktree.sh`: ok. `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify`: limpos. testdata sem `/home/` nem `/mnt/`. Sem make record nesta revisão.

## Sem conferência

Execução de conc.goroutine_leak junto de R1 no mesmo par de retratos (B1: não há acessor do registro de detectores); carga real para M2; CI remoto (ignorado por instrução); versão do Go 1.26 além dos perfis gravados.
