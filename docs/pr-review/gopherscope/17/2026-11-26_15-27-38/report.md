# Code Review — PR #17

**PR:** [BE-F1-003: block e mutex com restauração das taxas](https://github.com/fsvxavier/gopherscope/pull/17)
**Merge:** `feat/BE-F1-003` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 15:27:38

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **3**.

---

## 🔵 Baixo (3)

### [B1] Receita só com block também liga a fração de mutex na janela  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão manual (ADR-0006 §3: ligar só na janela e só o pedido)
- **Área:** `collector/contention.go:81-96`

**📋 Descrição**

enableContention(rc, prev) não recebe os kinds. Com Recipe{Kinds: [block]} a fração de mutex (padrão 100) é ligada e restaurada na janela, e o mesmo vale para mutex-only ligando block. A assinatura enableContention(Recipe, *Rates) é a fixada pela tarefa, mas contentionWindow tem os kinds.

**💥 Impacto**

Custo de amostragem de mutex durante a janela sem que o usuário tenha pedido o kind. Restaurado ao fim, sem efeito persistente; LastRates reporta ambas as taxas.

**🔁 Como reproduzir**

Collect com Recipe{Kinds: []Kind{report.KindBlock}} e ler runtime.SetMutexProfileFraction(-1) dentro do lookup de block: retorna 100.

**✅ Exemplo de correção**

```
Opção A: passar kinds (ou dois booleanos) a enableContention e ligar só o que consta em kinds. Opção B: registrar como decisão (block e mutex são sempre ligados juntos) no RFC-0002 §10.1.
```

**🧪 Testes de regressão**

Teste com Kinds=[block] que lê a fração de mutex dentro da janela e exige o valor anterior.

**🔎 Validação**

Leitura do código; TestBlockPrevious usa Kinds=[block] e não cobre a fração de mutex.

---

### [B2] Pânico na janela descarta os retratos já tirados  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão manual
- **Área:** `collector/session.go:76-86 · collector/contention.go:107-120`

**📋 Descrição**

runStep substitui todos os Raw do passo por Skipped quando há pânico. Se o pânico ocorre no segundo retrato, o primeiro (válido) é perdido. A restauração em defer é correta e testada.

**💥 Impacto**

Perda de dado parcial só em pânico (caminho raro); sem vazamento de taxa nem do slot.

**🔁 Como reproduzir**

spyLookup que entra em pânico na 2a chamada de lookup('block').

**✅ Exemplo de correção**

```
Opcional: contentionWindow acumular em variável nomeada e runStep devolver o parcial junto dos Skipped. Ou aceitar e documentar.
```

**🧪 Testes de regressão**

Teste com pânico apenas no segundo retrato verificando o que volta.

**🔎 Validação**

Leitura do código de runStep.

---

### [B3] Alterações fora de Arquivos: (session.go, RFC-0002) e BlockRate/MutexFrac sem validação  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** AGENTS.md §2; revisão manual
- **Área:** `collector/session.go · Arch/RFC/RFC-0002-coletor-de-perfis.md · collector/collector.go:44-47`

**📋 Descrição**

A tarefa diz 'Nenhum outro arquivo', mas session.go precisou de step multi-kind e janela compartilhada (necessário para a interface Runner/step); o RFC recebeu a revisão em §10.1 (o Passo 5 da tarefa o lista). A diferença deve constar na entrega. Além disso, BlockRate<0 desliga o block na janela e MutexFrac<0 apenas lê, sem ligar, e LastRates reportaria o valor negativo; nada valida.

**💥 Impacto**

Rastreabilidade (DoD) e entrada inválida produzindo janela sem amostra silenciosamente.

**🔁 Como reproduzir**

Recipe{BlockRate:-1, MutexFrac:-1, Kinds:[block mutex]}.

**✅ Exemplo de correção**

```
Registrar a diferença na entrega; tratar valor negativo como padrão ou erro na validação da receita (tarefa própria da Recipe).
```

**🧪 Testes de regressão**

Caso de taxa negativa em TestRecipeRates.

**🔎 Validação**

git diff --stat origin/develop...HEAD; go doc runtime.SetMutexProfileFraction (rate<0 só lê).

---


## ❌ Descartados (falsos-positivos)

### [D1] Corrida entre LastRates e Collect

- **Área:** `collector/session.go:88-93`

**Motivo:** rates protegido por mu em setRates e LastRates; -race x10 limpo.

---

### [D2] Restauração não cobre cancelamento/pânico

- **Área:** `collector/contention.go:104`

**Motivo:** defer restore(); prova negativa (sem defer) faz TestRestoreOnCancel e TestRestoreOnPanic falharem.

---

### [D3] Multi-kind quebra CPU/snapshots/semáforo

- **Área:** `collector/session.go:45-115`

**Motivo:** cpu e snapshots continuam um Raw por step; slot liberado por defer; testes de BE-F1-001/002 verdes, cobertura 100%.

---

### [D4] Existe leitura da taxa de block

- **Área:** `runtime`

**Motivo:** go doc runtime: só SetBlockProfileRate(rate int) sem retorno; BlockProfile devolve registros.

---


## Verificação, QA e veredito

**Veredito: aprovado com ressalvas** (3 achados Baixos, nenhum bloqueante).

Comandos (saída resumida):

- `make build test lint archtest doc-check acervo-check coverage-check` -> `0 issues.`, `doc-check ok`, `check_ids OK`, `check_order OK`, `check_tarefas OK: 57/57`, cobertura total 94.0% (limiar 0%), `EXIT=0`.
- `go test -race -timeout 30s ./collector/... -count=1 -cover` -> `ok ... coverage: 100.0% of statements`.
- `go test -race -timeout 120s ./collector/... -count=10` -> `ok ... 52.171s`.
- `go vet ./...` limpo; `gofmt -l .` vazio; `go mod tidy && go mod verify` -> `all modules verified`, sem diff.
- `go doc runtime.SetBlockProfileRate` (sem retorno) e `go doc runtime.SetMutexProfileFraction` (devolve a anterior; `rate<0` só lê): conferem R4 e §10.1; não há leitura da taxa de block.

Provas negativas (código restaurado após cada uma):

- `TestAppRateRespected`: forçando a sessão a sobrescrever a fração da aplicação, falha com `mutex fraction inside the window = 100, want 7`.
- Troca de `defer restore()` por chamada sem defer: `TestRestoreOnCancel` falha (`after ... = 100, want 0`) e `TestRestoreOnPanic` também.

Pontos conferidos sem defeito: restauração em `defer` cobre cancelamento e pânico; mutex da aplicação preservado e só restaurado quando foi ligado pela sessão; block restaurado para `WithPreviousBlockRate` (padrão 0); dois retratos por kind (ordem block1, mutex1, block2, mutex2) com o segundo tirado também após cancelamento; `LastRates`/`setRates` sob `mu` (sem corrida sob -race x10); nenhuma goroutine criada, `runtime.MemProfileRate` não é tocado; CPU e snapshots seguem um Raw por step e o slot é liberado por `defer`; testes de tempo usam margens largas (janela garantida pelo relógio monotônico). Documentação godoc/cabeçalhos em inglês conforme §7.

QA: adicionado `TestStepsShareOneWindow` (block e mutex dividem uma janela, no lugar do primeiro; ordem dos demais kinds preservada).

Sem conferência: execução em CI do GitHub; comportamento com taxa de block ligada pela aplicação (limite documentado em RFC-0002 §10.1).
