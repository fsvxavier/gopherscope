# Code Review — PR #108

**PR:** [BE-F5-014: p99 de rt.sched_latency só com as esperas do programa](https://github.com/fsvxavier/gopherscope/pull/108)
**Merge:** `feat/BE-F5-014` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 03:41:41

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] TestProblemFound em contêiner com CPU limitada cai em defect.func1 em parte das execuções (pré-existente)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** armadilha: desvio de local em contêiner (ponto A do pedido)
- **Área:** `examples/problem-rt-sched-latency/example_test.go:30-33 · tracex/summary.go:520 (addRunnable, regra de local TopRunnable)`

**📋 Descrição**

Rodada discriminante, só o defeito, golang:1.27.4, --network none, --memory 1g, mesmo método do RFC-0008 §10.1, sem outro processo pesado na máquina. Código antigo (tracex/summary.go de 40198cc, idêntico ao de origin/develop): 2 de 10 com --cpus=1 e 1 de 10 com --cpus=2 deram o local em defect.func1 (main.go:50) e TestProblemFound falhou. Código do PR: 3 de 10 com --cpus=1 e 1 de 10 com --cpus=2. Total 3 de 20 contra 4 de 20 (teste exato de Fisher, p próximo de 1): não distinguíveis. Portanto o desvio é pré-existente; a mudança não o introduz de forma demonstrável. Pelo código, os insumos de TopRunnable das goroutines do programa com pilha são os mesmos nas duas versões: readyEnded cai em addRunnable para toda goroutine fora do conjunto do runtime e sem pendência, e a pendente só guarda esperas sem pilha, que addRunnable já descartava (len(frames) == 0). O que sai de TopRunnable são esperas de goroutines do runtime, que já eram filtradas por runtimeWait e runtimeOnly na maior parte; remover concorrentes não favorece defect.func1 sobre churn. Mecanismo provável (hipótese lida do código, sem inspecionar a tabela por execução): a espera pronta de uma goroutine recém-criada (NotExist→Runnable) usa como pilha o new_stack, isto é, a função de entrada defect.func1 (main.go:50), e soma na mesma chave (motivo, pilha); com cota de CPU o número de goroutines criadas dentro da janela e a granularidade da preempção variam, e a soma de criação pode passar a de churn. Atenção: o 30 de 30 da BE-F5-013 citado no PR e no RFC não se reproduziu hoje com o código antigo (17 de 20 em churn).

**💥 Impacto**

O critério do host (defeito em churn 10 de 10) passa; em contêiner com --cpus de 1 a 2, o TestProblemFound do exemplo é instável em cerca de 10% a 15% das execuções, antes e depois do PR (3 de 20 e 4 de 20 nesta rodada). Um CI com cota de CPU baixa pode reprovar sem relação com a tarefa. Não bloqueia o merge: a regra de local está fora do escopo da BE-F5-014.

**🔁 Como reproduzir**

docker run --rm --network none --memory 1g --cpus 1 -v <arvore>:/src:ro -v ~/go/pkg/mod:/go/pkg/mod:ro -v <volume>:/gocache -w /src/examples/problem-rt-sched-latency -e GOFLAGS=-mod=readonly -e GOTOOLCHAIN=local -e GOPROXY=off -e GOCACHE=/gocache golang:1.27.4 go test -race -timeout 30s -count=1 -run TestProblemFound -v . (10 execuções por valor de --cpus).

**✅ Exemplo de correção**

```
Devolver ao orquestrador e ao owner (O5): ou a regra de local passa a separar a espera de criação (reason de criação, pilha de new_stack) da espera de preempção, ou o TestProblemFound do exemplo aceita defect.func1 em main.go como local da carga quando o contêiner limita a CPU. Nenhuma das duas cabe nesta tarefa (Fora de escopo: regra de local).
```

**🧪 Testes de regressão**

Rodada discriminante repetida com N maior (50 por cenário) e comparação por cenário de --cpus; teste unitário de TopRunnable com uma espera de criação e outra de preempção de pesos próximos.

**🔎 Validação**

Medição empírica nesta revisão: tabela da rodada discriminante em Resultados da verificação. Leitura de tracex/summary.go (readyEnded, flush, addRunnable). Mecanismo não confirmado por execução.

---

## 🔵 Baixo (4)

### [B1] droppedRuntime conta transições, não goroutines, e infla o aviso  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** armadilha: conjunto limitado e contado no Warning
- **Área:** `tracex/summary.go:391-406 (classify) · tracex/summary.go:594-596 (warnings)`

**📋 Descrição**

classify roda a cada transição que traz pilha classificadora. Com o conjunto cheio, uma goroutine do runtime que não está nele incrementa droppedRuntime a cada transição, e o aviso diz 'N runtime goroutines not tracked'. O número é de transições, não de goroutines. O comentário do campo diz 'the runtime goroutines the set refused'.

**💥 Impacto**

Só o texto de Warning (diagnóstico) fica inflado, e só depois de 4096 goroutines do runtime vivas ao mesmo tempo (maxEntries). Sem efeito em achado, limiar ou memória.

**🔁 Como reproduzir**

Encher runtimeSet com maxEntries goroutines do runtime e alimentar mais uma, fora do conjunto, com três transições que trazem pilha runtime.bgsweep: droppedRuntime = 3.

**✅ Exemplo de correção**

```
Ou trocar o texto do aviso para 'runtime goroutine transitions not tracked', ou deduplicar por GoID com um conjunto limitado. A primeira é a menor.
```

**🧪 Testes de regressão**

Estender TestGoroutineTableBounded: a goroutine recusada com três transições dá o valor esperado de droppedRuntime, 1 se o contador for por goroutine.

**🔎 Validação**

Leitura do código; não executado.

---

### [B2] Entrada de §10.1 compara o contêiner com o '30 de 30' da BE-F5-013 sem a rodada discriminante  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** ponto A do pedido
- **Área:** `Arch/RFC/RFC-0008-execution-trace.md:189 · corpo do PR #108`

**📋 Descrição**

O texto sugere que o desvio apareceu depois da mudança porque antes deu 30 de 30. A rodada discriminante desta revisão deu 3 de 20 com o código antigo na mesma sessão, então o contraste não se sustenta como evidência de regressão.

**💥 Impacto**

O owner decide O5 com uma comparação enganosa. Sem efeito em código.

**🔁 Como reproduzir**

Ler a entrada de 2026-12-02 e comparar com a tabela da rodada discriminante.

**✅ Exemplo de correção**

```
Acrescentar uma entrada nova em §10.1 (o registro não se reescreve) com a tabela antigo x novo por --cpus e a conclusão 'pré-existente, não distinguível'.
```

**🧪 Testes de regressão**

make acervo-check e make doc-check após a entrada.

**🔎 Validação**

Tabela da rodada discriminante, em Resultados da verificação.

---

### [B3] Trailer de co-autoria dos commits da branch diverge do modelo da tabela (Haiku em vez de Opus)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** ponto E do pedido; só registrado
- **Área:** `commits 5e3bafa, b10b824, 530af4c, 101a185`

**📋 Descrição**

O pedido do orquestrador fixa o trailer 'Co-Authored-By: Claude Opus 5.5'; os commits do implementador trazem o do Haiku, que é o papel de desenvolvimento em AGENTS.md §5. Registro apenas.

**💥 Impacto**

Nenhum no código.

**🔁 Como reproduzir**

git log --format=%B origin/develop..feat/BE-F5-014

**✅ Exemplo de correção**

```
Nenhuma: reescrever histórico publicado não compensa.
```

**🧪 Testes de regressão**

Não se aplica.

**🔎 Validação**

git log.

---

### [B4] Summarize ficou cerca de 6% mais lento, sem medição na entrega  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** skill go-performance-evidence (medir antes e depois)
- **Área:** `tracex/summary.go:343-346 (rootOf e classify a cada transição com pilha)`

**📋 Descrição**

goroutine() lê a pilha inteira (até 127 quadros) e consulta mapas a cada transição que traz pilha. Benchmarks existentes (tracex/tracex_benchmark_test.go), código de 40198cc contra o do PR, mesma máquina, nada em paralelo, -benchtime 2s -count 4: Summarize 6,62 ms para 7,00 ms (+5,7%, p=0,029); serial.trace 209,6 ms para 222,9 ms (+6,4%, p=0,029); gcheavy.trace 73,4 ms para 75,2 ms (diferença não significativa, p=0,057). Alocações iguais (B/op e allocs/op sem mudança). Só 4 amostras: o intervalo de confiança não é calculável.

**💥 Impacto**

Custo de CPU da análise em cerca de 6% em traces com muitas transições. O PR não traz benchmark. Não há limite de PRJ-09 violado que eu tenha conferido (não li PRJ-09 §2 nesta revisão).

**🔁 Como reproduzir**

go test -run xxx -bench Summarize -benchtime 2s -count 10 ./tracex/ em cada árvore, e benchstat dos dois arquivos.

**✅ Exemplo de correção**

```
Opcional: chamar rootOf só quando a goroutine não tem classificação conhecida (fora de runtimeSet e sem entrada conhecida como do programa), ou só em GoCreate e GoStatusStack; exige guardar o conjunto do programa, que a regra evita (revisão do PR #99, M2). Alternativa: aceitar o custo e registrá-lo em §10.1.
```

**🧪 Testes de regressão**

BenchmarkSummarize e BenchmarkSummarizeMegabyte com count >= 10 e benchstat registrado.

**🔎 Validação**

Medição empírica nesta revisão (benchstat); arquivos bench-old.txt e bench-new.txt no scratchpad da sessão.

---


## ❌ Descartados (falsos-positivos)

### [D1] Classificação pela pilha cortada de copyFrames

- **Área:** `tracex/summary.go:266`

**Motivo:** rootOf lê a exptrace.Stack inteira e recusa pilha com 128 quadros (MaxFramesPerStack = 128 em x/exp/trace/internal/tracev2/events.go:583); coberto por teste.

---

### [D2] Raiz tomada de Event.Stack() do GoCreate

- **Área:** `tracex/summary.go:299`

**Motivo:** O código passa st.Stack da StateTransition; conferido em x/exp/trace event.go:1066 (GoCreate: Stack = args[1], o new_stack).

---

### [D3] Pendente somada ao histograma antes de classificar, ou sem TopRunnable

- **Área:** `tracex/summary.go:411-430`

**Motivo:** A pendente só guarda esperas sem pilha (readyStack devolve nil para status sem pilha), que addRunnable já descartava; o flush só alimenta o histograma, sem perda de local. Medido: N de 122/124/5339 coincide com o PR.

---

### [D4] TestConstantMemoryPending fora da lista de Arquivos

- **Área:** `tracex/summary_integration_test.go:44`

**Motivo:** Justificado: constmem_*_test.go só define constMemTraceBytes; TestConstantMemory e TestConstantMemoryManyGoroutines moram em summary_integration_test.go. O teste confere o teto de tabela e droppedPending, não o heap; aceitável, declarado na entrega.

---


---

## Veredito e resultados da verificação (BE-F5-014)

**Veredito: aprovado com ressalvas.** Nenhum achado Crítico ou Alto. Revisão do commit 101a185 da branch `feat/BE-F5-014` (tarefa BE-F5-014) contra o Foco de revisão e o Aceite; o bloco de `next_steps/F5.md` prevalece. A revisão foi manual contra as armadilhas do Foco e com medição; a skill `/code-review` em subagentes não foi disparada.

**Rodada discriminante (A).** Só o defeito (`TestProblemFound`), `golang:1.27.4`, `--network none`, `--memory 1g`, `go test -race -count=1`, contêiner `--rm` por execução, cache de compilação aquecido antes, nada mais rodando na máquina (conferido com `ps` antes de cada rodada). Local do achado de cada execução: C = `churn` (`main.go:36`), F = `defect.func1` (`main.go:50`).

| Código | --cpus | Execuções 1 a 10 | Em churn | Em defect.func1 |
|---|---|---|---|---|
| antigo (`tracex/summary.go` de 40198cc = origin/develop) | 1 | F C C C F C C C C C | 8 | 2 |
| antigo | 2 | F C C C C C C C C C | 9 | 1 |
| PR (101a185) | 1 | C C C C C F F F C C | 7 | 3 |
| PR | 2 | C C C C C C C C C F | 9 | 1 |

Antigo 3 de 20 em `defect.func1`, PR 4 de 20 (Fisher exato, p próximo de 1: não distingue). Conclusão: o desvio é **pré-existente** e não se distingue do ruído entre as versões; pelo código, a mudança não altera os insumos de `TopRunnable` das goroutines do programa com pilha. O "30 de 30" da BE-F5-013 não se reproduziu hoje com o código antigo. Ver M1 e B2. Não há conserto pequeno e claro dentro desta tarefa: a regra de local está fora do escopo e a decisão é do owner (O5).

**Números de criação do RFC (B).** Sonda temporária (apagada) sobre os traces gravados, `RunnableWait.N`: antigo `oversub-fixed` 171 (go1.26) e 174 (go1.27), `gcheavy` 17 456 (go1.26); PR `oversub-fixed` 122 e 124, `gcheavy` 5 339 (go1.26) e 5 121 (go1.27). Confirma 122/124/5 339 e desmente 126/128/5 345.

**Arquivo fora da lista (C).** `tracex/summary_integration_test.go`: justificado; `constmem_*_test.go` só define `constMemTraceBytes`, e os outros dois testes de memória constante moram naquele arquivo.

**Cobertura (D).** `go test -cover ./tracex/`: todas as funções novas de `summary.go` (`systemEntry`, `rootOf`, `classify`, `readyEnded`, `flush`, `discard`) a 100%; `openPending` a 87,5%, com as linhas 436-437 (goroutine já pendente que mostra outro status sem pilha) sem cobertura. Esta revisão acrescentou `TestPendingKeptOnSecondStacklessStatus` (passa com `-race`); `openPending` fica a 100%. Mutação de `tracex/` não foi rodada (não é gate, ADR-0019); o panic do gremlins com 8 trabalhadores não foi reproduzido.

**Trailer (E).** Os commits do implementador têm o trailer do Haiku, não o do Opus; só registrado (B3).

**Comandos (raiz do worktree), todos com o exit verificado:**

| Comando | Exit |
|---|---|
| `go test -race -timeout 30s ./...` | 0 |
| `go test -race -timeout 60s -tags integration ./tracex/` | 0 |
| `make lint` (0 issues, raiz e `tests/live`) | 0 |
| `make doc-check` | 0 |
| `make acervo-check` (74 tarefas, 73 dependências) | 0 |
| `make apicheck` (11 módulos conferem) | 0 |
| `make record-check` (6 catálogos em go1.26 e go1.27) | 0 |
| `gofmt -l tracex`, `go vet ./tracex/`, `golangci-lint run ./tracex/...` após o teste novo | limpos |

**Fonte conferida.** `golang.org/x/exp` v0.0.0-20261124000051-d6646c509b6d: `event.go:1066`, no `GoCreate` `StateTransition.Stack` é `args[1]` (`new_stack`); `internal/tracev2/events.go:583`, `MaxFramesPerStack = 128`.

**Documentação do código (§7).** Funções novas com godoc e referência a RFC-0008 §10.1; `make doc-check` verde.

**Sem conferência:** a ordem folha-raiz de `Frames()` não foi lida na fonte (só indireta, pelos traces gravados de `oversub-fixed`, que classificam como esperado); PRJ-09 não foi lido, então o limite de custo de B4 não foi comparado; o mecanismo de M1 não foi confirmado por execução; `make mutation`, `make live`, `make examples` e `make coverage-check` não foram rodados.
