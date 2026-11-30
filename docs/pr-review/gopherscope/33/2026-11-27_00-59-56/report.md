# Code Review — PR #33

**PR:** [BE-F2-001: runner de sessões, Store e Service em httpapi](https://github.com/fsvxavier/gopherscope/pull/33)
**Merge:** `feat/BE-F2-001` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 00:59:56

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 7       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **8**.

---

## 🟡 Médio (1)

### [M1] Entrada maior que o limite de bytes some no próprio Put  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/store.go:72-78 · httpapi/store.go:131-139`

**📋 Descrição**

Depois de inserir ou substituir a entrada, o laço de remoção chama oldestFinished, que considera também a entrada recém-gravada. Se uma única sessão terminada sozinha excede maxBytes (ou maxSessions é 0), ela mesma é removida, depois de remover todas as outras terminadas.

**💥 Impacto**

A sessão conclui com sucesso e o resultado desaparece sem aviso: GET /sessions/{id} devolve 404 e o relatório é perdido. Com o padrão de 64 MiB e perfis de heap grandes isso é alcançável; as sessões anteriores também foram expulsas à toa.

**🔁 Como reproduzir**

NewMemStore(5, 10); Put(doneEntry("a", 100)); Get("a") devolve false, e List() fica vazio.

**✅ Exemplo de correção**

```
Decidir a regra e registrar no RFC-0012 §10.1: (a) a entrada recém-gravada nunca é candidata (limite flexível para uma entrada) ou (b) o runner grava failed com 'resultado maior que o limite'. Opção (a): passar o id recém-gravado a oldestFinished e pular.
```

**🧪 Testes de regressão**

TestEvictOversizedEntry: uma entrada done maior que maxBytes continua legível (a) ou vira failed com motivo (b).

**🔎 Validação**

Lido o código; o caso não é coberto por TestEvictBytes (entradas de 400 KiB com limite de 1 MiB). Decisão de regra pertence ao owner/RFC, por isso não corrigi.

---

## 🔵 Baixo (7)

### [B1] Delete de sessão em andamento é desfeito pelo Put final  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/store.go:61-71 · httpapi/store.go:102-112 · httpapi/runner.go:96`

**📋 Descrição**

Put de um id ausente faz append. Se alguém chama Store.Delete numa entrada collecting, a goroutine grava a entrada final com Put e a sessão reaparece.

**💥 Impacto**

Nenhum hoje: BE-F2-002 (Tarefas/F2/BE-F2-002.md:34) define DELETE como 'em andamento cancela, terminada descarta', então o handler não deve chamar Delete em entrada collecting. Não é defeito desta tarefa; é contrato que a BE-F2-002 precisa respeitar.

**🔁 Como reproduzir**

Put(collecting a); Delete(a); Put(done a); Get(a) devolve true.

**✅ Exemplo de correção**

```
Feito neste PR (commit 3b316f5): godoc de Delete avisa que é para entradas terminadas. Em BE-F2-002: o handler chama runner.Cancel para sessão em andamento e Store.Delete só para terminada; teste de DELETE em andamento confere que, depois de Wait, o estado é canceled e não 404.
```

**🧪 Testes de regressão**

BE-F2-002: TestDeleteRunning (Cancel, Wait, Get devolve canceled).

**🔎 Validação**

Lido o código; avaliação: a decisão do implementador (não mexer na Store) está correta, o desfecho pertence à BE-F2-002.

---

### [B2] Janela entre o Put final e a saída de cancels, e cancelamento tardio  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/runner.go:88 · httpapi/runner.go:96-99`

**📋 Descrição**

Cancel devolve true depois que a entrada final já foi gravada e antes de delete(r.cancels). O teste da tarefa pede false para sessão terminada. Além disso, um Cancel que chega entre o retorno do Service (sucesso) e a leitura de ctx.Err() grava canceled para uma sessão que terminou bem (o Report fica guardado).

**💥 Impacto**

Resposta de DELETE ligeiramente inconsistente numa janela de microssegundos; não há vazamento nem corrida de dados (-race limpo).

**🔁 Como reproduzir**

Exige agendamento adverso; não reproduzido.

**✅ Exemplo de correção**

```
Trocar a ordem: remover de cancels antes do Put final (então Cancel devolve false assim que a entrada é final), aceitando que uma leitura nessa janela ainda veja collecting.
```

**🧪 Testes de regressão**

Nenhum determinístico; aceitar como limitação documentada.

**🔎 Validação**

Lido o código; sem reprodução.

---

### [B3] Texto do pânico vai para Entry.Err sem pilha nem log  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/runner.go:104-110`

**📋 Descrição**

O valor do pânico é formatado em Err e, nas rotas, aparecerá em error do JSON. A pilha se perde e o valor pode carregar dados internos. Os Raw já coletados antes do pânico também se perdem.

**💥 Impacto**

Diagnóstico pobre; risco pequeno de exposição de texto interno pela API (ADR-0011, PRJ-07).

**🔁 Como reproduzir**

Service que entra em pânico com um valor que contém caminho ou dados.

**✅ Exemplo de correção**

```
Guardar só 'panic' no Err exposto e mandar valor e debug.Stack() para o log da biblioteca (opção de log existe? confirmar em RFC-0012).
```

**🧪 Testes de regressão**

TestPanicInService já confere o texto atual; ajustar conforme a decisão.

**🔎 Validação**

Lido o código; a tarefa pede 'Err "panic: ..."', então o comportamento atual cumpre o texto da tarefa.

---

### [B4] Entrada collecting não mostra a fase analyzing, e Trigger não é guardado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/runner.go:48 · httpapi/service.go:19-25 · Arch/DER/DER-02-entidades-do-relatorio.md:30,32`

**📋 Descrição**

O runner grava collecting e só então o estado final; durante a análise o GET mostra collecting. Entry (definida pela tarefa) não tem Trigger, então uma sessão failed sem Report perde o trigger de DER-02 §2.

**💥 Impacto**

Lacuna do acervo: o diagrama 01-sessao prevê pending e analyzing, mas Service.Session é uma chamada só. Não é defeito do PR; o runner nunca grava pending nem analyzing, como pedido.

**🔁 Como reproduzir**

GET durante a análise.

**✅ Exemplo de correção**

```
Registrar o furo no RFC-0009 §10.1 ou numa tarefa de F2 (ex.: callback de fase em Meta). Não alterado aqui.
```

**🧪 Testes de regressão**

Teste novo deste PR (TestRunnerWritesOnlyCollectingAndFinal) fixa o comportamento atual.

**🔎 Validação**

Comparado com DER-02 §2 e Arch/Diagramas/estados/01-sessao.md.

---

### [B5] Testes dependiam de relógio (50 ms, ±1 s)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/runner_test.go:63 · httpapi/runner_test.go:180-183`

**📋 Descrição**

TestStartReturnsAtOnce falhava se Start demorasse 50 ms (pausa de GC ou carga com -race). TestDeadline exigia o prazo restante entre 41 s e 42 s, o que quebra se o agendador parar mais de 1 s.

**💥 Impacto**

Falha intermitente sob carga no CI.

**🔁 Como reproduzir**

-count alto sob carga.

**✅ Exemplo de correção**

```
Corrigido no commit 3b316f5: o Service bloqueado já prova que Start não espera; o prazo é comparado ao intervalo [antes, depois] de Start somado a 42 s.
```

**🧪 Testes de regressão**

Rodado com -race -count=20.

**🔎 Validação**

go test -race -count=20 ./httpapi/... verde depois da correção.

---

### [B6] TestDetachedContext não distingue contexto destacado de contexto herdado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/runner_test.go:149-166`

**📋 Descrição**

Start não recebe contexto (RFC-0009 §10.1), logo a prova negativa da tarefa (trocar Background pelo contexto de quem chamou) não se aplica; o teste só confere que ctx.Err() é nil depois de Start. A garantia vem da assinatura e de context.Background() em runner.go:47.

**💥 Impacto**

Nenhum; teste de baixo valor mas honesto no comentário.

**🔁 Como reproduzir**

-

**✅ Exemplo de correção**

```
Nenhuma; manter e registrar a diferença na entrega.
```

**🧪 Testes de regressão**

-

**🔎 Validação**

Lido o teste.

---

### [B7] Checagem de ocupado não é atômica com a criação da sessão  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review (Sonnet 5.5) com go-concurrency-safety e go-context-lifecycle
- **Área:** `httpapi/runner.go:39-54`

**📋 Descrição**

Dois Start concorrentes podem passar por busy() antes de o coletor ocupar o semáforo; o segundo cria uma entrada collecting que termina failed com ErrBusy. A tarefa descreve esse caminho (Passo 8) e TestBusyFromService o cobre.

**💥 Impacto**

Uma entrada failed extra no armazenamento; sem corrida.

**🔁 Como reproduzir**

Dois POST /sessions simultâneos.

**✅ Exemplo de correção**

```
Nenhuma nesta tarefa.
```

**🧪 Testes de regressão**

TestBusyFromService (existe).

**🔎 Validação**

Conforme o Passo 8 da tarefa.

---


## ❌ Descartados (falsos-positivos)

### [D1] Goroutine da sessão pode vazar

- **Área:** `httpapi/runner.go:53-54,77-101`

**Motivo:** Refutado: wg.Add antes do go; defer wg.Done; call recupera pânico; ctx tem prazo e Cancel; cancel() chamado no fim. TestGoroutineEnds e -count=20 verdes.

---

### [D2] Corrida em Entry entre Put e leitores

- **Área:** `httpapi/store.go:61-79 · httpapi/runner.go:80-96`

**Motivo:** Refutado: o runner nunca altera um Entry gravado; grava uma cópia nova; só e.bytes é escrito, antes do lock e antes de o ponteiro ser publicado.

---

### [D3] Entrada em andamento sai pela regra do limite

- **Área:** `httpapi/store.go:131-139`

**Motivo:** Refutado: oldestFinished só considera done, failed e canceled. TestEvictSkipsRunning e TestEvictNothingFinished.

---

### [D4] randRead variável global é corrida

- **Área:** `httpapi/store.go:19 · httpapi/runner_test.go:136`

**Motivo:** Refutado: TestStartIDError troca a variável sem goroutine de sessão viva e restaura com defer; testes do pacote não usam t.Parallel.

---


## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** Revisado: PR #33, branch `feat/BE-F2-001`, tarefa BE-F2-001, commit revisado `5ae3e6b`, mais o commit `3b316f5` desta revisão. Ressalva a tratar ou registrar: M1 (entrada acima do limite de bytes some no próprio Put; regra a decidir). B1 pertence à BE-F2-002.

- Critérios de aceite: sexta sessão remove a primeira (TestEvictCount), limite de bytes (TestEvictBytes), goroutine termina (TestGoroutineEnds). Cumpridos.
- Runner nunca grava pending nem analyzing: confirmado no código e por TestRunnerWritesOnlyCollectingAndFinal (novo).
- Goroutine por sessão: uma só, contexto destacado com prazo Window+PairGap+30 s, pânico recuperado, `cancel()` e `wg.Done()` no fim; nenhuma goroutine permanente (ADR-0006).
- Resultados: `make build lint archtest doc-check acervo-check coverage-check integration` sem falha; `go test -race -timeout 30s -count=20 ./httpapi/...` ok, cobertura 100%; `tools/checktree.sh` ok; `go vet`, `gofmt -l` e `go mod tidy && go mod verify` limpos.
- `make integration`: instabilidade de `TestBusyLoopLive` não reproduzida (1 execução completa, 8 execuções isoladas na develop, 5 do pacote no worktree). O pacote não importa httpapi e o diff não toca `internal/`.
- Documentação (§7): cabeçalhos e godoc em inglês presentes; `make doc-check` ok.
- Não conferido: CI remoto (ignorado por pedido); causa da instabilidade de `TestBusyLoopLive`.
