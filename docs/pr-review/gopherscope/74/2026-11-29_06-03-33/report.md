# Code Review — PR #74

**PR:** [BE-F4-003: disparo automático por limiar](https://github.com/fsvxavier/gopherscope/pull/74)
**Merge:** `feat/BE-F4-003` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 06:03:33

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **8**.

---

## 🟠 Alto (1)

### [A1] MinInterval do disparo e o da API não se enxergavam (RFC-0012 §5 R2)  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Foco do owner, ponto 1
- **Área:** `trigger.go:149-155 · httpapi/runner.go:Start · gopherscope.go:session`

**📋 Descrição**

O disparo guardava o fim da própria última sessão em variável local e o limitador do runner de httpapi guardava só o fim das sessões da API. R2 vale para 'uma sessão' e a próxima: uma sessão manual por POST logo depois de uma automática (e o inverso) ignorava MinInterval.

**💥 Impacto**

Quem confia em MinInterval para limitar o custo de coleta em produção podia ter duas coletas seguidas (automática + manual) sem 429.

**🔁 Como reproduzir**

WithTrigger + WithLimits(MinInterval: 1h): após a sessão automática, POST /sessions devolvia 202.

**✅ Exemplo de correção**

```
CORRIGIDO neste PR (commit da revisão): Scope.lastEnd (atomic) gravado por session() para sessões da API e do disparo (sessionMeta.limited); httpapi.Config.LastEnd (campo novo, aditivo) consultado em runner.Start; o disparo lê s.lastSessionEnd().
```

**🧪 Testes de regressão**

TestMinIntervalAfterAuto (API após automática = 429), TestMinIntervalAfterAPI (disparo após API = rate_limited e depois dispara), httpapi TestRateLimitedByLastEnd.

**🔎 Validação**

Testes acima falhavam antes da correção por construção (limitadores separados); go test -race verde. Run direto não conta (decisão: mantém o comportamento anterior de Run).

---

## 🟡 Médio (2)

### [M1] Sessão automática invisível e não cancelável pela API enquanto roda  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco do owner, ponto 1
- **Área:** `trigger.go:185-214 · httpapi/runner.go (cancels)`

**📋 Descrição**

runAuto grava a entrada no Store só ao terminar e não passa pelo runner: durante a coleta GET /sessions/{id} devolve 404 e DELETE /sessions/{id} (RFC-0009 §4.2) não alcança a sessão. Só Close a cancela. O 409 de POST continua correto (Busy).

**💥 Impacto**

Operador não consegue abortar uma coleta automática de até minutos pela API; o custo é limitado pela janela da receita e por Close.

**🔁 Como reproduzir**

Disparar a condição com receita de janela longa e chamar DELETE: não há id conhecido/entrada.

**✅ Exemplo de correção**

```
Recomendação (não implementada, mudança grande): expor no httpapi um ponto de entrada interno que o Scope use para iniciar sessões com Trigger auto pelo runner (mesmos cancels, entrada 'collecting' e log), ou gravar a entrada 'collecting' no início e registrar o cancel em um mapa compartilhado.
```

**🧪 Testes de regressão**

POST de DELETE em sessão automática em andamento termina em canceled.

**🔎 Validação**

Leitura de runner.go (cancels só preenchido em Start) e de runAuto. RFC-0012 R8 só exige rodar e guardar o relatório; o cancelamento por DELETE não é exigido para a automática, por isso Médio e não Alto.

---

### [M2] Pacote raiz roda em ~28 s com timeout de 30 s (make test)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Verificação
- **Área:** `Makefile (go test -timeout 30s) · trigger_test.go`

**📋 Descrição**

go test -race -timeout 30s . leva 28,1 s com os testes novos (25,9 s com cobertura antes da revisão). Os testes do disparo usam ticker injetado, mas as sessões reais de 1 s (busy, race, MinInterval) somam segundos.

**💥 Impacto**

Margem de 2 s: em CI lento o pacote estoura o timeout e falha de forma intermitente.

**🔁 Como reproduzir**

go test -race -timeout 30s -count=1 . em máquina carregada.

**✅ Exemplo de correção**

```
Reduzir janelas das sessões de teste ou medir o que domina o tempo do pacote (go test -v | sort) e mover os mais lentos para tag/pacote próprio.
```

**🧪 Testes de regressão**

Tempo do pacote raiz abaixo de 20 s no CI.

**🔎 Validação**

Medido nesta revisão. Não corrigido: AGENTS.md §2 fixa -timeout 30s e a lentidão é anterior ao PR em grande parte.

---

## 🔵 Baixo (5)

### [B1] Registro session.start emitido para sessão automática que perde a corrida de ErrBusy  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco do owner, ponto 2
- **Área:** `trigger.go:185-195`

**📋 Descrição**

runAuto checa Busy(), registra gopherscope.session.start e só então chama session; se outra sessão ocupar o slot nessa janela, session devolve ErrBusy e o início já foi registrado sem fim. A linha 194 não tinha teste.

**💥 Impacto**

Registro de início órfão, na janela de microssegundos; nenhuma entrada nem evento de observador (began=false).

**🔁 Como reproduzir**

Seam isBusy devolvendo false com sessão manual ativa (agora em TestBusyRaceSkips).

**✅ Exemplo de correção**

```
Registrar o início no hook Started do coletor (hoje só montado com observadores) em vez de antes de session.
```

**🧪 Testes de regressão**

TestBusyRaceSkips (adicionado): cobre a linha, confere reason=busy e nenhuma entrada.

**🔎 Validação**

Teste novo com o seam isBusy.

---

### [B2] Close não espera a goroutine do disparo  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco do owner, ponto 3
- **Área:** `gopherscope.go:Close · trigger.go:watch`

**📋 Descrição**

A goroutine termina logo após Close (select em s.closed; a sessão é cancelada pelo mesmo canal). Esperar em Close deadlocka se um Observer (que roda na própria goroutine do disparo, dentro de session) chamar Close, caso plausível (encerrar ao achar problema). Não há como distinguir o chamador sem id de goroutine.

**💥 Impacto**

goleak.VerifyNone logo após Close pode ver a goroutine por alguns ms; o goleak repete por padrão (até 20 tentativas), então só falha se a análise do relatório demorar. Consistente com Close que já não espera a sessão manual.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Aplicado: godoc de Close agora diz que não espera a sessão nem a goroutine do disparo e por quê. Alternativa futura: Close esperar com WaitGroup só quando um sinalizador 'dentro do observer' não estiver ativo, o que exige contexto marcado.
```

**🧪 Testes de regressão**

TestCloseStopsTrigger (contagem de goroutines < 1s) e TestAutoCloseCancelsSession.

**🔎 Validação**

Leitura de session()/publish. Decisão: documentar.

---

### [B3] Seams de pacote (now, read, lookupRecipe, newTicker, isBusy) escritos em testes  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco do owner, ponto 4
- **Área:** `trigger.go:29-39 · trigger_test.go:75-79`

**📋 Descrição**

São variáveis não exportadas, lidas pela goroutine do disparo. Os testes só as escrevem antes de New e restauram depois de a goroutine sair (cleanup espera r.exited). Nenhum teste do pacote raiz usa t.Parallel, então não há corrida; -race -count=20/50 -shuffle=on limpo. Um futuro t.Parallel em teste do disparo criaria corrida.

**💥 Impacto**

Nenhum hoje.

**🔁 Como reproduzir**

Marcar um teste de trigger_test.go com t.Parallel.

**✅ Exemplo de correção**

```
Se um dia precisar, mover os seams para campos de config do Scope.
```

**🧪 Testes de regressão**

go test -race -shuffle=on -count=50.

**🔎 Validação**

grep t.Parallel no pacote raiz: nenhum; execuções com -race.

---

### [B4] GCCPUFraction acumulado e HeapInuseBytes aproximado  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco do owner, ponto 5
- **Área:** `trigger_metrics.go:14-41 · trigger.go:49-58`

**📋 Descrição**

GCCPUFraction é gc/total acumulado desde o início do processo (como MemStats.GCCPUFraction); num processo longo quase não varia, e nenhuma condição pronta o usa. HeapInuseBytes usa heap/objects:bytes, que exclui o espaço livre em spans em uso (abaixo de MemStats.HeapInuse). O RFC-0012 §10.1 já documentava as duas; o godoc de MetricsSnapshot só remetia ao RFC.

**💥 Impacto**

Condição de usuário sobre GCCPUFraction deve comparar com History (variação), não limiar absoluto.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Aplicado: godoc de MetricsSnapshot descreve as duas aproximações.
```

**🧪 Testes de regressão**

TestReadMetricsCheap, TestMetricNamesExist, TestSampleKinds.

**🔎 Validação**

Leitura de trigger_metrics.go e RFC-0012 §10.1.

---

### [B5] Furo do acervo: tarefa cita ADR-0006 §8 como exceção à goroutine permanente  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco do owner, ponto 6
- **Área:** `Arch/Plano/Backend/Tarefas/F4/BE-F4-003.md:10`

**📋 Descrição**

ADR-0006 não tem §8 de exceções: seu item 8 é 'Cancelamento restaura tudo'. A exceção está em RFC-0012 §5 R8 ('segunda exceção à regra de não ter goroutine permanente'). ADR não foi editado.

**💥 Impacto**

Referência errada no campo Lê antes da tarefa; o código cita corretamente RFC-0012 §5 R8.

**🔁 Como reproduzir**

grep '^#' e leitura de Arch/ADR/backend/ADR-0006-*.md.

**✅ Exemplo de correção**

```
Owner decide: corrigir a referência da tarefa para RFC-0012 §5 R8, ou um novo ADR que registre as exceções (gravador de voo e disparo).
```

**🧪 Testes de regressão**

check_ids.py não pega seção inexistente; considerar validar números de seção.

**🔎 Validação**

Leitura do ADR-0006.

---


## ❌ Descartados (falsos-positivos)

### [D1] Taxa de amostragem alterada fora de sessão

- **Área:** `trigger*.go`

**Motivo:** Refutado: o disparo só lê runtime/metrics e chama Scope.session (que usa o coletor); nenhuma chamada a runtime.SetMutexProfileFraction, SetBlockProfileRate ou MemProfileRate fora do coletor.

---

### [D2] Dado sensível no log do disparo

- **Área:** `trigger.go:191,210,218`

**Motivo:** Refutado: campos session_id, recipe, actor vazio, trigger, state, duration, findings, max_severity, reason, metric (nome) e o texto do pânico da Condition; sem remote, cabeçalho, rótulo, argumento nem linha de comando.

---

