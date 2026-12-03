# Code Review — PR #90

**PR:** [Plano: BE-F5-012 — exemplos problem-* dos três códigos de trace](https://github.com/fsvxavier/gopherscope/pull/90)
**Merge:** `docs/F5-problem-pages` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-30 16:34:00

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **3**.

---

## 🔵 Baixo (3)

### [B1] Arch/Plano/README.md §8 manda a tarefa nova para o fim da fase; a BE-F5-012 entra antes da BE-F5-011  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão: posição e ID (Plano §8)
- **Área:** `Arch/Plano/README.md:73 · Arch/Plano/Backend/next_steps/F5.md:3 · Arch/Plano/Backend/next_steps.md:130-131`

**📋 Descrição**

§8 diz 'Tarefa nova entra no fim da fase, com o próximo número'. A PR dá o próximo número (BE-F5-012, sem renumerar) mas a posiciona antes da BE-F5-011 (publicação) e muda a dependência da BE-F5-011 para BE-F5-012. O precedente existe e foi seguido: BE-F2-011..013 ficam antes da BE-F2-010 (next_steps.md:82-85), e o texto de next_steps/F5.md:3 cita isso. check_order e check_tarefas passam.

**💥 Impacto**

Nenhum para a execução: a fila lida de cima para baixo e as dependências estão corretas. Só a regra escrita não descreve a prática (publicação sempre por último), o que pode gerar dúvida na próxima auditoria.

**🔁 Como reproduzir**

Ler Arch/Plano/README.md §8 e comparar com a ordem de next_steps.md nas fases F2 e F5.

**✅ Exemplo de correção**

```
Em Arch/Plano/README.md §8, acrescentar: 'Quando a fase termina em tarefa de publicação, a tarefa nova entra antes dela (ID próximo, posição anterior à publicação), que passa a depender dela; precedentes: BE-F2-011..013 e BE-F5-012.'
```

**🧪 Testes de regressão**

Nenhum automatizável; check_order.py já recusa dependência para frente.

**🔎 Validação**

Conclusão: o analista seguiu o precedente da F2 e a escolha é aceitável. Conferido em next_steps.md e check_order/check_tarefas (verdes). Ressalva só documental.

---

### [B2] Texto da tarefa deixa ambíguo o destino do GOMAXPROCS interno copiado da cobaia  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão: receitas coerentes com o código atual
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-012.md:52 · internal/testprog/serial/main.go:35-36 · internal/testprog/oversub/main.go:33-34`

**📋 Descrição**

As cobaias serial e oversub chamam runtime.GOMAXPROCS(procs) dentro de run e fixed (e fixam antes, via testprog.Program.Procs, na gravação). A tarefa manda scenario fixar antes de Run e devolver depois, mas não diz se a chamada interna copiada permanece (inócua, mesmo valor) ou sai. Se ficar, o defer de run devolve o valor 16/2 que scenario fixou, e o de scenario devolve o original: correto, só redundante.

**💥 Impacto**

Implementador pode gastar tempo decidindo, ou remover a chamada de run e quebrar a fidelidade com a cobaia (ADR-0021 item 4). Sem risco de resultado errado.

**🔁 Como reproduzir**

Ler o item 'GOMAXPROCS e GOGC' do Passo 5 e as funções run/fixed das cobaias.

**✅ Exemplo de correção**

```
Acrescentar ao Passo 5: 'a chamada runtime.GOMAXPROCS dentro de run e corrected é mantida como na cobaia (mesmo valor, sem efeito); o que vale para o resumo é a de scenario, antes de Run.'
```

**🧪 Testes de regressão**

TestProblemFound e TestFixedClean já cobrem a conferência do GOMAXPROCS lido no resumo (evidência de Procs).

**🔎 Validação**

Leitura das três cobaias (serial:34-36, 59-61; oversub:32-34, 49-51; gcheavy:28-30 só GC).

---

### [B3] roadmap.md §gate da F1 diz que só conc.low_parallelism é de trace (são três)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Consistência das contagens (fora do diff)
- **Área:** `Arch/Plano/Backend/roadmap.md:68`

**📋 Descrição**

A linha do gate F1 diz '19 problemas ... (todos menos conc.low_parallelism, que é de trace, F3)'. Os códigos de trace são três (conc.low_parallelism, rt.gc_latency, rt.sched_latency), 22-19=3. Linha anterior à PR e não alterada por ela; a PR já edita o gate da F5 na mesma tabela.

**💥 Impacto**

Imprecisão histórica; sem efeito em validador.

**🔁 Como reproduzir**

grep -n 'todos menos' Arch/Plano/Backend/roadmap.md

**✅ Exemplo de correção**

```
Trocar por '(todos menos os três códigos de trace, F3)'.
```

**🧪 Testes de regressão**

Nenhum automatizável.

**🔎 Validação**

Conferido contra PRJ-04 §3 e ADR-0021 (item 2 e §Contexto: 22 códigos, 3 de trace, 19 de perfil).

---


## ❌ Descartados (falsos-positivos)

### [D1] Dependência para frente / ordem

- **Área:** `BE-F5-012 Depende de BE-F5-010; BE-F5-011 Depende de BE-F5-012`

**Motivo:** check_order.py OK (72 tarefas, 71 dependências). A tarefa só consome gopherscope.New/WithLang/Run, collector.Recipe, report.KindTrace/KindAllocs e exampletest.*, todos existentes (go doc).

---

### [D2] Referências inexistentes

- **Área:** `BE-F5-012.md:13-17`

**Motivo:** ADR-0021 item 2/3/4 e a frase 'ganham exemplo na F3, junto com RFC-0008' (ADR-0021:31) conferidos; RFC-0016 R1,R2,R4,R5,R6,T1-T6 e §10 conferidos; RFC-0008 §5 R1-R3 e as entradas de 2026-11-27 (Procs antes do trace.Start, fração, proxy do local, gcheavy sem sync.Pool, serial 16, janela 2 s) existem em §10.1.

---

### [D3] Receita Recipe incompatível

- **Área:** `collector/recipe.go:67-93`

**Motivo:** Validate exige TraceWindow>0 quando há trace sem RecentTrace; Window pode ficar zero com só trace e allocs. KindTrace e KindAllocs existem; a tarefa já manda conferir com go doc.

---

### [D4] Lacunas sem tratamento de parada

- **Área:** `BE-F5-012.md:Lacunas`

**Motivo:** Local de rt.sched_latency (10 execuções, -count=10, parar e devolver ao orquestrador, sem afrouxar a asserção) e fração de conc.low_parallelism (registrar idle_share e fração, parar se não disparar) estão bem tratadas; coerentes com RFC-0008 §10.1 (proxy TopWaits, confiança low, denominador com quadros do programa).

---

### [D5] Contagens inconsistentes

- **Área:** `next_steps.md, roadmap.md, PRD*, README*`

**Motivo:** 72 tarefas e 128,5 pd conferidos em next_steps.md:4,22, roadmap.md:31, PRD.md/pt-BR/es-ES §11 e README.md/pt-BR/es-ES (soma por fase 14,5+37+24+21,5+13+18,5=128,5; tarefas 9+19+13+11+8+12=72). Sem resíduo de 71/127/60 fora de docs/pr-review.

---


## Verificações e veredito (AGENTS.md §5)

**Revisado:** PR #90, branch `docs/F5-problem-pages`, commit `c8cd6c5`, tarefa BE-F5-012 (criação, só acervo/plano). Skills: `/anti-hallucination` (`.claude/skills/anti-hallucination/SKILL.md`) e `/pr-review` (`.claude/skills/pr-review/SKILL.md`).

| Verificação | Resultado |
|---|---|
| `python3 Arch/_tools/check_ids.py Arch` | OK: 65 IDs, 189 arquivos |
| `python3 Arch/Plano/check_order.py Arch/Plano/Backend` | OK: 72 tarefas, 71 dependências |
| `python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend` | OK: 72/72 arquivos |
| `make doc-check` | ok |
| `go test -race -timeout 30s ./internal/archtest/...` | ok (9,9 s) |
| `go doc` de `collector.Recipe`, `Validate`, `report.KindTrace/KindAllocs/Codes`, `exampletest.*`, `gopherscope.WithLang/WithThresholds` | existem como a tarefa os usa; trace sem janela é recusado, só com `Window` zero é aceito |
| Cobaias `serial` (`run`, `work`), `gcheavy` (`run`), `oversub` (`run`) | existem; marcadores `gopherscope:expect` em `work`, `run`, `run`; `serial` 16 e `oversub` 2 processadores; `gcheavy` sem `sync.Pool`, `SetGCPercent(10)` com `defer` |
| Contagens (72 tarefas, 128,5 pd) | consistentes em next_steps, roadmap, PRD x3, README x3 |

**Documentação do código (§7):** a PR não toca `.go`; a tarefa exige cabeçalho de arquivo, `Command <nome>` e godoc em inglês nos `main.go`, e os três README. Sem observação.

**Posição e ID (Plano §8):** o precedente da F2 (BE-F2-011..013 antes da BE-F2-010) é aceitável e foi seguido com `check_order` verde; só a regra escrita fica desatualizada (B1).

**Não conferido:** a execução da própria tarefa (exemplos ainda não existem): o local de `rt.sched_latency` (`main.run` vs `main.scenario`) e a fração de `conc.low_parallelism` são hipóteses não medidas, declaradas como Lacunas com parada na tarefa.

**Veredito: APROVADO COM RESSALVAS.** Três achados Baixos, só documentais (B1 §8 do Plano, B2 ambiguidade do `GOMAXPROCS` copiado, B3 linha antiga do roadmap fora do diff); nenhum bloqueia o merge.
