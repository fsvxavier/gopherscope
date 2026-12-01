# Code Review — PR #92

**PR:** [BE-F5-005: examples/otel-demo dispara os 22 códigos](https://github.com/fsvxavier/gopherscope/pull/92)
**Merge:** `feat/BE-F5-005` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 02:12:20

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Faixa da fatia do site de churn difere entre README e comentário do código  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Consistência de números (foco da rodada 2)
- **Área:** `examples/otel-demo/demo.go:75-76 · examples/otel-demo/README.md:53`

**📋 Descrição**

O comentário de mem.churn_share diz que a fatia do site mediu de 0,069 a 0,112; os três README (alterados no commit 47af2fa) dizem de 0,07 a 0,12. 0,112 arredonda para 0,11, não 0,12. O RFC-0017 §10.1 traz ainda a faixa 0,087 a 0,110 depois da correção. Não localizei no acervo a medição que dá 0,12.

**💥 Impacto**

Só documentação: três números para a mesma grandeza. Não muda o comportamento nem o limiar (0,05, bem abaixo de qualquer valor citado).

**🔁 Como reproduzir**

grep -n '0,12\|0.12\|0.112' examples/otel-demo/README*.md examples/otel-demo/demo.go

**✅ Exemplo de correção**

```
Ou citar 0,11 nos README, ou registrar no §10.1 a medição que chegou a 0,12 e alinhar o comentário de demo.go.
```

**🧪 Testes de regressão**

Nenhum; é texto.

**🔎 Validação**

Leitura do diff d83eadb..47af2fa e de demo.go. Não medi a fatia do site nesta rodada, só a fração retida.

---

### [B2] loadsFor depende de Window e de warmup por convenção, e cancel não vai em defer  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** go-context-lifecycle
- **Área:** `examples/otel-demo/demo.go:36 · 78-82 · 214-219 · 227`

**📋 Descrição**

loadsFor (1900 ms) é um valor solto: a sessão heap-churn tem Window de 2 s e warmup 0, e a margem de 100 ms vale só enquanto Run começar a janela logo após criar o contexto (o WithTimeout conta de antes dos goroutines e do warmup). O cancel() é chamado de forma explícita depois de s.Run, não por defer; um panic em s.Run deixaria o timer e as cargas até o prazo. O padrão já existia com WithCancel antes do diff, então não é regressão. Não há vazamento no caminho normal: cancel() sempre roda após Run (com erro ou não), wg.Wait() espera as cargas e o WithTimeout libera o timer.

**💥 Impacto**

Latente: uma sessão nova com loadsFor e warmup diferentes de zero que esqueça de somar o warmup, ou um Run lento para iniciar, reduz a margem de 100 ms sem aviso. Nenhuma execução das 10 + 14 desta rodada falhou.

**🔁 Como reproduzir**

Não dispara nas configs atuais.

**✅ Exemplo de correção**

```
Derivar loadsFor de sess.recipe.Window (por exemplo Window - 100ms) ou validar loadsFor < Window na montagem das sessões; trocar para defer cancel() com chamada explícita adicional (cancel é idempotente) antes de wg.Wait().
```

**🧪 Testes de regressão**

Teste da tabela demoSessions que confira loadsFor == 0 ou loadsFor < recipe.Window.

**🔎 Validação**

Leitura de demo.go:190-227 contra .claude/skills/go-context-lifecycle (regra 4: cancel via defer onde é criado). Sem vazamento no fluxo normal confirmado por TestDemoNoGoroutineAfterSession verde 10 vezes.

---


## ❌ Descartados (falsos-positivos)

### [D1] A1 da rodada 1 persiste

- **Área:** `examples/otel-demo/demo.go:78-82`

**Motivo:** Refutado por medição: 14 execuções isoladas da sessão heap-churn com mem.churn_retained_ratio aberto para 1 deram fração retida de 0 a 0,0028 (limiar 0,05); a causa (carga rodando durante o GC do segundo retrato) foi removida, não o limiar.

---

### [D2] TestRecordReport não prova o fluxo de main com -otlp

- **Área:** `examples/otel-demo/example_test.go:19-43`

**Motivo:** Já declarado em §10.1 como fora do teste (precisa de coletor); o caminho de -record é coberto (cpu.busy_loop, report.json e report.html).

---

### [D3] Teste de goroutines com after > before esconderia vazamento

- **Área:** `examples/otel-demo/demo_test.go:70`

**Motivo:** Um vazamento líquido ainda eleva a contagem acima da anterior; só a saída de goroutine pré-existente passa a ser tolerada, o que é o caso do B2 da rodada 1.

---


---

## Complemento da revisão (rodada 2, AGENTS.md §5)

**Escopo:** PR #92, branch `feat/BE-F5-005`, commit `47af2fa`, tarefa BE-F5-005; só o diff desde `d83eadb`. Rodada 1: `docs/pr-review/gopherscope/92/2026-12-01_01-39-15/report.md` (reprovado por A1).

**Veredito: aprovado com ressalvas** (B1 e B2, ambos Baixo, P3).

**Achados da rodada 1**
- A1 resolvido na causa: as cargas da sessão heap-churn terminam 1,9 s depois de começar (100 ms antes do fim da janela de 2 s), então nenhuma fatia do site é alocada durante o GC do segundo retrato; o limiar `mem.churn_retained_ratio` ficou no padrão 0,05. Medição desta revisão: 14 execuções isoladas da sessão, com o limiar aberto só para ler a evidência, deram fração retida de 0 a 0,0028 (o §10.1 diz 0 a 0,0037 em 12).
- B2 (`after > before`) e B3 (`TestRecordReport`) corretos.

**Verificação**
- `go test -race -timeout 30s -count=1 ./...` em `examples/otel-demo`, 10 processos separados: 10 de 10 ok, de 20,9 s a 22,3 s (§10.1: 10 de 10, 20,9 s a 22,5 s).
- `make lint` (módulo raiz, cmd/gopherscope, tests/live): 0 issues. `golangci-lint run ./...`, `go vet ./...`, `gofmt -l .` e `go mod tidy -diff` no exemplo: limpos.
- `make doc-check`: ok. `make acervo-check`: check_ids 65 IDs/189 arquivos, check_order 72 tarefas, check_tarefas 72/72, todos ok.
- Documentação do código (§7): campo `loadsFor`, `TestRecordReport` e os comentários alterados têm godoc/cabeçalho no padrão.

**Sem conferência:** o fluxo de `main` com `-otlp` (precisa de coletor, já registrado no §10.1); a faixa de 0,12 da fatia do site (B1) não tem medição localizada; não rodei a suíte em outra versão do Go ou sem `-race`.
