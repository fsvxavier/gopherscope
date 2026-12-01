# Code Review — PR #92

**PR:** [BE-F5-005: examples/otel-demo dispara os 22 códigos](https://github.com/fsvxavier/gopherscope/pull/92)
**Merge:** `feat/BE-F5-005` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 01:39:15

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **5**.

---

## 🟠 Alto (1)

### [A1] TestDemoCodes instável: mem.alloc_churn falta em cerca de 1 de cada 4 execuções com -race  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** estabilidade (foco 3) e limiares (foco 4)
- **Área:** `examples/otel-demo/demo.go:75 · examples/otel-demo/demo_test.go:163`

**📋 Descrição**

A sessão heap-churn baixou mem.churn_share para 0,05, mas deixou mem.churn_retained_ratio no padrão 0,05 (detector/mem/churn.go:107, regra estrita). Numa sonda (sessão heap-churn 8 vezes com -race, churn_share 0,001 e retained_ratio 1 só para ler a evidência), o site demo_mem.go:27 teve alloc_share de 0,0757 a 0,115 (acima de 0,05 em todas) e retained_ratio de 0 a 0,0120 em 7 execuções, mas 0,1669 numa delas: acima de 0,05, o site é descartado como retenção. A causa da fração retida não foi isolada (hipótese: garbage flutuante alocado durante o GC do ForceGC, com a carga ainda rodando). O RFC §10.1 de 2026-12-01 registra a fração retida entre 0 e 0,018, e a falha em 2 de dezenas de execuções, sem causa.

**💥 Impacto**

O teste que prova os 22 códigos reprova sozinho: em 8 execuções completas de go test -race -timeout 30s -count=1 ./... em processos separados, 2 falharam (a falha capturada foi 'mem.alloc_churn: no finding on demo_mem.go:27'). Num CI com matriz, o PR fica vermelho ao acaso e o critério de aceite 'cada código na linha marcada' não é estável.

**🔁 Como reproduzir**

cd examples/otel-demo && for i in 1 2 3 4 5 6 7 8; do go test -race -timeout 30s -count=1 ./...; done

**✅ Exemplo de correção**

```
demo.go:75, na sessão heap-churn: thresholds: detector.Thresholds{"mem.readall_min_bytes": 8 << 20, "mem.concat_min_objects": 1e4, "mem.churn_share": 0.05, "mem.churn_retained_ratio": 0.30}. E registrar o limiar e a medição (0,1669) em RFC-0017 §10.1 e na lista de limiares dos três README. Só a configuração pública muda; nenhum detector.
```

**🧪 Testes de regressão**

TestDemoCodes já cobre o código; repetir go test -race -count=1 pelo menos 10 vezes em processos separados antes de aprovar. Com a correção acima, 6 de 6 execuções de TestDemoCodes passaram (20,9 s a 22,2 s) na verificação desta revisão; amostra pequena.

**🔎 Validação**

Reproduzido em duas rodadas de execuções; sonda com a evidência alloc_share e retained_ratio do site. A correção foi testada localmente e revertida: a decisão de aplicar é do implementador, por mexer no RFC §10.1.

---

## 🟡 Médio (1)

### [M1] Margem pequena contra o limite de 30 s do binário de teste  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** estabilidade (foco 3)
- **Área:** `examples/otel-demo/demo.go:42-146 · .github/workflows/ci.yml:91`

**📋 Descrição**

O binário de teste do otel-demo levou de 20,3 s a 23,5 s (go test mostra 22,4 s a 23,5 s nas execuções verdes) contra -timeout 30s. As sessões são sequenciais e somam janelas fixas (3 x 1 s, 1 x 2 s, 5 x 2 s, 1 s e 2 s de trace, mais PairGaps de 1 s). Um runner de CI com menos núcleos que o WSL2 de 8 processadores alonga a parte de CPU e o -race.

**💥 Impacto**

Em runner lento o pacote pode estourar o timeout, e o otel-demo entrou na matriz do ci.yml. O examples/otel padrão ficou de 18,4 s a 19,1 s (< 20 s, dentro do pedido).

**🔁 Como reproduzir**

Rodar go test -race -timeout 30s -count=1 ./... no otel-demo num runner de 2 vCPU e ler o tempo.

**✅ Exemplo de correção**

```
Sem mudança de código agora; acompanhar o primeiro CI. Se passar de 27 s, reduzir PairGap das sessões heap-leak e goroutine-leak ou fundir sessões, e registrar em RFC §10.1.
```

**🧪 Testes de regressão**

Rodar o job do CI três vezes e registrar o tempo do pacote.

**🔎 Validação**

Tempos medidos nesta revisão: 22,6 s, 20,7 s (falha), 22,7 s, 23,5 s, 22,6 s, 22,5 s, 19,8 s (falha), 22,4 s.

---

## 🔵 Baixo (3)

### [B1] A regra de aceite de rt.sched_latency é só por função e arquivo  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco 2
- **Área:** `examples/otel-demo/demo_test.go:129`

**📋 Descrição**

Para rt.sched_latency o teste aceita qualquer achado com esse código cujo arquivo comece por demo e cuja função contenha demo, sem comparar a linha. É coerente com AttributionNearest em detector/rt/sched.go (confiança baixa, RFC-0008 §10.1) e está declarada no comentário. A prova negativa funcionou: sem a carga demoSchedLatency o teste falhou com 'rt.sched_latency: no finding on demo_rt.go:103'. Fica frouxo só no sentido de aceitar outro quadro demo*.

**💥 Impacto**

Um achado apontando para outra carga demo* passaria. Não esconde a ausência do código.

**🔁 Como reproduzir**

Não se aplica.

**✅ Exemplo de correção**

```
Opcional: exigir também que Location.Function contenha demoSchedGroup.
```

**🧪 Testes de regressão**

A própria TestDemoCodes.

**🔎 Validação**

Provas negativas feitas: marcador de cpu.regex_compile removido (falha 'has no marker'), carga demoLogging retirada da sessão (falha 'cpu.logging: no finding on demo_cpu.go:75'), demoSchedLatency retirada (falha em rt.sched_latency). Os três falharam na mesma execução, e a árvore foi restaurada.

---

### [B2] A verificação de goroutine trata 'menos goroutines' como vazamento  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco 1
- **Área:** `examples/otel-demo/demo_test.go:53 · examples/otel-demo/demo.go:172-180`

**📋 Descrição**

settleGoroutines espera só enquanto n > before, e o teste compara after != before. Se uma goroutine que já existia antes da sessão (por exemplo do runtime ou de um provider anterior) terminar durante a sessão, after < before reprova sem vazamento. Hoje não ocorreu em 8 execuções.

**💥 Impacto**

Falso positivo raro; não esconde vazamento.

**🔁 Como reproduzir**

Não reproduzido.

**✅ Exemplo de correção**

```
Reprovar só quando after > before.
```

**🧪 Testes de regressão**

TestDemoNoGoroutineAfterSession. Prova negativa feita: sem o laço que recebe dos canais em demoGoroutineLeak, o teste falhou com 'goroutine-leak: 2 goroutines before the session, 199 after'.

**🔎 Validação**

Leitura de demo.go e demo_test.go, mais a prova negativa.

---

### [B3] O fluxo de main (./otel-demo, -otlp, saída 1) não tem teste  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco 6
- **Área:** `examples/otel-demo/main.go:117-144 · examples/otel-demo/README.md:64`

**📋 Descrição**

O único bloco verificável do README lê output/report.json com sed e grep. Nenhum teste roda o binário, nem o -record, nem o -otlp. A mudança em exampletest.RunReadme faz o otel-demo pular a compilação por isso (RFC §10.1: cerca de 7 s). Os 22 códigos são provados por runDemo, não pelo fluxo de main.

**💥 Impacto**

Uma regressão em main (flag, ordem de impressão, código de saída) não é pega. O RFC registra o ./otel-demo manual: 15,9 s a 19,7 s, saída 0, 22 códigos em 3 de 3.

**🔁 Como reproduzir**

Não se aplica.

**✅ Exemplo de correção**

```
Opcional: um teste curto de recordReport que confira que o relatório da sessão cpu-hot tem os 3 códigos de output/report.json.
```

**🧪 Testes de regressão**

Teste de recordReport.

**🔎 Validação**

Leitura de README.md, main.go e output/commands.txt (3 códigos: cpu.hot_path, cpu.busy_loop, io.n_plus_one).

---


## ❌ Descartados (falsos-positivos)

### [D1] RunReadme deixou de verificar algum exemplo

- **Área:** `tools/examples/exampletest/readme.go:125`

**Motivo:** A condição strings.Contains(c.Script, "./"+name) é a mesma que a substituição na linha 130 usa; um bloco sem ./<name> nunca usava o binário. go test ./tools/examples/... passou, e os READMEs de nethttp, gin e problem-conc-deadlock (todos rodam o binário) passaram.

---

### [D2] Goroutine permanente ou taxa de runtime não restaurada

- **Área:** `examples/otel-demo/demo.go:201-206 · demo_rt.go:31-33,76-77`

**Motivo:** GOMAXPROCS, fração de mutex, GC percent e MemProfileRate voltam ao valor anterior; confirmado pelo teste novo TestDemoRatesRestored, e por prova negativa (sem o defer da fração de mutex o teste falhou: mutexFraction 0 antes, 1 depois). Toda carga espera a própria WaitGroup; httptest e transportes são fechados. As threads do sistema criadas por demoThreadCreation não são goroutines e o runtime não as devolve, o que é inerente à cobaia.

---


## Veredito e verificações (rodada 2026-12-01_01-39-15)

**Veredito: reprovado nesta rodada, com um único bloqueio (A1).** Corrigido A1, o veredito passa a aprovado com ressalvas (M1 a acompanhar no primeiro CI). PR 92, branch feat/BE-F5-005, commit 154470b, tarefa BE-F5-005.

Verificações (Go 1.27.4, WSL2):

- `go test -race -timeout 30s -count=1 ./...` em examples/otel-demo, 8 processos separados: 6 ok (22,4 s a 23,5 s), 2 falhas (A1).
- examples/otel padrão, 3 execuções: 19,1 s, 18,5 s, 18,4 s (< 20 s).
- Provas negativas: marcador removido, carga removida, carga de vazamento sem drenar, defer da fração de mutex removido: todas falharam como esperado (árvore restaurada).
- `go test ./tools/examples/...` ok; READMEs de nethttp, gin e problem-conc-deadlock ok.
- `make lint`, `golangci-lint run ./...` em examples/otel-demo e examples/otel, `make doc-check`, `make apicheck`, `make acervo-check`, `make tidy-check`: verdes.
- Teste acrescentado na branch: `TestDemoRatesRestored` (GOMAXPROCS, fração de mutex, GC percent, MemProfileRate).
- Acervo: BE-F5-008, 009, 012, next_steps, roadmap e BE-F5-005 só trocam o nome do modo para o exemplo e os comandos; RFC-0017 só ganha entradas em §10.1.
- Decisões pendentes: `-record` só com cpu-hot (desvio de R9 item 4) é aceitável, porque o layout pede um relatório e o README o declara, mas veja B3; otel-demo na matriz do ci.yml é aceitável, com M1 a acompanhar.
- Documentação do código (AGENTS.md §7): cabeçalhos e godoc presentes nos arquivos novos; doc-check verde.
