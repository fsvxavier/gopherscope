# Code Review — PR #41

**PR:** [BE-F3-006: trace por janela e flight recorder na sessão](https://github.com/fsvxavier/gopherscope/pull/41)
**Merge:** `feat/BE-F3-006` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 06:03:43

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 6       | P3 — quando possível          |
| ❌ Descartados | 6 | —                             |

Total de achados confirmados: **8**.

---

## 🟡 Médio (2)

### [M1] MaxTraceWindow não limitava a janela real do trace  ·  🟡 Médio · P2

- **Estado:** Corrigido no commit da revisão
- **Origem:** Foco: validação de receita, MaxTraceWindow
- **Área:** `httpapi/limits.go:checkWindow (linha 56)`

**📋 Descrição**

checkWindow comparava só rc.Window com MaxTraceWindow. A janela que o trace grava é rc.TraceWindow (5 s em gc-latency e full), que a API não define. Com MaxTraceWindow menor que 5 s, um POST com window curto passava e o trace gravava 5 s.

**💥 Impacto**

O teto de RFC-0012 §5 R3 não vale para o tempo de trace de fato; o operador que baixa MaxTraceWindow não é obedecido.

**🔁 Como reproduzir**

Config com MaxTraceWindow=2s e POST {recipe:gc-latency, window:1s}: 202, e a sessão grava 5 s de trace.

**✅ Exemplo de correção**

```
A conferência passou a usar max(rc.Window, rc.TraceWindow) e ignora RecentTrace (não abre janela). Aplicado no commit da revisão.
```

**🧪 Testes de regressão**

httpapi/limits_test.go:TestWindowAboveMax ganhou o caso MaxTraceWindow=2s com window=1s esperando 400.

**🔎 Validação**

go test -race ./httpapi/ verde; o caso novo falha sem a correção (202).

---

### [M2] Trace Skipped saía da análise e o motivo se perdia  ·  🟡 Médio · P2

- **Estado:** Corrigido no commit da revisão
- **Origem:** Foco: trace excluído de analysis.Load
- **Área:** `gopherscope.go:session (laço de montagem de analysis.Input)`

**📋 Descrição**

O laço descartava todo Raw de kind trace. O filtro por kind é correto para esconder só o trace e não mascara erro de perfil pprof (os outros kinds seguem). Mas um trace Skipped ('execution trace already in use', 'flight recorder not enabled') também saía, e analysis.Load guarda o motivo em Bundle.Skipped, que detector.missing usa para explicar a regra não executada.

**💥 Impacto**

Quando BE-F3-007 existir, o detector de trace não saberia por que faltou o trace; antes desta PR o motivo chegava.

**🔁 Como reproduzir**

Run com receita RecentTrace sem gravador: o Input de trace não é criado.

**✅ Exemplo de correção**

```
O trace só é filtrado quando tem bytes (r.Skipped == ""); o Skipped entra sem dados e Load apenas o registra. Aplicado.
```

**🧪 Testes de regressão**

options_flight_test.go:TestRunRecentTraceSkipped (sem erro e sem aviso). A visibilidade do motivo no relatório só é observável com um detector de trace (BE-F3-007).

**🔎 Validação**

Leitura de analysis/bundle.go:90 (Skipped faz continue antes de parse) e detector/detector.go:138.

---

## 🔵 Baixo (6)

### [B1] Scope.Close não espera: trace de sessão pode ficar ligado por instantes  ·  🔵 Baixo · P3

- **Estado:** Confirmado (aceito no RFC)
- **Origem:** Foco: Scope.Close, goroutine ou trace pendurado
- **Área:** `gopherscope.go:Close e session (goroutine de cancelamento)`

**📋 Descrição**

Close fecha o canal e para o gravador; o cancelamento da sessão corre numa goroutine e a collectTrace para depois. Entre o retorno de Close e o traceStop, trace.IsEnabled() pode ser verdadeiro. A goroutine termina com a sessão (select em ctx.Done), não é permanente; Close é idempotente (sync.Once, closed) e Run depois de Close devolve context.Canceled.

**💥 Impacto**

Um trace.Start da aplicação logo após Close pode falhar por alguns milissegundos.

**🔁 Como reproduzir**

Sessão com trace em curso, Close, trace.Start imediato.

**✅ Exemplo de correção**

```
Se importar, Close poderia esperar o fim da sessão (registrar em RFC-0008 §10.1 já diz que não espera).
```

**🧪 Testes de regressão**

Teste com sessão de trace e Close seguido de poll em trace.IsEnabled() até false em tempo curto.

**🔎 Validação**

Leitura de gopherscope.go; TestCloseCancelsSession e TestCloseIdempotent verdes.

---

### [B2] Gravador de voo é global do pacote: RecentTrace de um Scope usa o de outro  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: um gravador por processo
- **Área:** `collector/flight.go:currentFlight (linha 80), collector/trace.go:traceStep`

**📋 Descrição**

O gravador fica em activeFlight, de pacote. Um Scope sem WithFlightRecorder que rode receita RecentTrace usa o gravador de outro Scope, e o Close do dono o desliga sob o outro. ErrFlightActive e a exclusividade estão corretos.

**💥 Impacto**

Acoplamento implícito entre Scopes no mesmo processo; raro (um Scope por processo é o uso previsto).

**🔁 Como reproduzir**

Dois Scopes, só um com a opção, o outro com RecentTrace.

**✅ Exemplo de correção**

```
Passar o *Flight do Scope ao Runner, em vez de ler o global.
```

**🧪 Testes de regressão**

Teste com dois Scopes.

**🔎 Validação**

Leitura.

---

### [B3] Flight.Close segura flightMu durante Stop  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: Stop bloqueia até os WriteTo
- **Área:** `collector/flight.go:Close (linhas 66-77)`

**📋 Descrição**

FlightRecorder.Stop bloqueia até os WriteTo em curso (go doc, go1.26.0 e go1.27.4). Close mantém flightMu nesse tempo, então NewFlight e currentFlight esperam. Não há deadlock: Snapshot não toma flightMu.

**💥 Impacto**

Espera curta de quem inicia sessão com RecentTrace durante o Close.

**🔁 Como reproduzir**

—

**✅ Exemplo de correção**

```
Marcar closed e soltar o mutex antes de Stop, ou aceitar.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Leitura e go doc.

---

### [B4] Recipe.MaxDuration não soma TraceWindow  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: validação de receita
- **Área:** `collector/recipe.go:MaxDuration (linha 117)`

**📋 Descrição**

O cálculo usa Window e PairGap; o passo de trace roda depois da janela e acrescenta TraceWindow (5 s). O comentário diz 'upper bound'. Não há chamador fora de teste, então nada quebra hoje.

**💥 Impacto**

Limite superior falso se alguém usar MaxDuration como timeout (RFC-0002 §5 R7).

**🔁 Como reproduzir**

Receita full: 60 s + 5 s + margem de 5 s, mais 5 s de trace.

**✅ Exemplo de correção**

```
Somar TraceWindow quando há trace sem RecentTrace.
```

**🧪 Testes de regressão**

TestMaxDuration com receita de trace.

**🔎 Validação**

Grep: sem chamadas fora de recipe_test.go.

---

### [B5] RFC-0008 §10.1 atribui ao go doc uma frase que ele não traz  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: conferir chamadas com go doc
- **Área:** `Arch/RFC/RFC-0008-execution-trace.md (§10.1, entrada de 2026-11-27)`

**📋 Descrição**

A entrada diz que FlightRecorder.Start falha 'se há trace ativo'. O go doc diz: 'Only one call to trace.Start may be active... currently only one flight recorder... Returns an error if the flight recorder cannot be started or is already started'. O comportamento com trace.Start (janela e gravador juntos) está provado só por TestFlightThenWindow.

**💥 Impacto**

Afirmação de API sem fonte exata (ADR-0015).

**🔁 Como reproduzir**

—

**✅ Exemplo de correção**

```
Reescrever como 'o go doc não proíbe; TestFlightThenWindow fixa o observado em go1.26.0 e go1.27.4'.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

go doc nas duas versões; testes de collector verdes em go1.26.0 e go1.27.4.

---

### [B6] Buffer do trace cresce sem teto durante a janela  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: ADR-0006
- **Área:** `collector/trace.go:collectTrace (bytes.Buffer)`

**📋 Descrição**

O trace é gravado num bytes.Buffer; max_profile_bytes só corta depois (maskRaws). Em aplicação muito ativa, 5 s de trace pode ser de dezenas de MB.

**💥 Impacto**

Pico de memória no processo hospedeiro durante a sessão.

**🔁 Como reproduzir**

gc-latency em serviço de alta carga.

**✅ Exemplo de correção**

```
Writer com limite que aborta a janela ao passar de max_profile_bytes.
```

**🧪 Testes de regressão**

Teste com writer limitado.

**🔎 Validação**

Leitura.

---


## ❌ Descartados (falsos-positivos)

### [D1] Goroutine permanente ou trace sempre ligado

- **Área:** `gopherscope.go:session`

**Motivo:** Refutado: a goroutine do Scope termina com a sessão (defer cancel); o gravador só existe com WithFlightRecorder e Close o desliga (TestCloseStopsFlight, TestNoFlightByDefault). A leitura de RFC-0008 §3 como opt-in com a vida do Scope é coerente com ADR-0006 e está registrada em §10.1.

---

### [D2] Trace deixado ligado em cancelamento, erro ou pânico

- **Área:** `collector/trace.go`

**Motivo:** Refutado: traceStop em defer cobre pânico e cancelamento (TestTraceStopsOnCancel); com trace de fora a janela vira Skipped sem parar o de fora (TestTraceInUse).

---

### [D3] trace.Start falha com o gravador ligado

- **Área:** `collector/trace_test.go:TestFlightThenWindow`

**Motivo:** Refutado: janela e gravador convivem em go1.26.0 e go1.27.4 (testes de collector e da raiz verdes nas duas).

---

### [D4] Outro caminho serve o trace bruto

- **Área:** `httpapi`

**Motivo:** Refutado: e.Raw só é lido em httpapi/routes.go:profile (404 para trace) e na contagem de bytes do store; export e JSON do relatório não incluem Raw.

---

### [D5] Exclusão do trace esconde erro de perfil pprof real

- **Área:** `gopherscope.go:session`

**Motivo:** Refutado: o filtro é por Kind==trace; os demais kinds seguem para analysis.Load com erro e aviso. O resíduo era o motivo do trace Skipped (M2).

---

### [D6] Corrida em Close, NewFlight ou sessão concorrente

- **Área:** `collector/flight.go, gopherscope.go`

**Motivo:** Refutado: go test -race -count=20 (collector e raiz) sem falha.

---


---

## Veredito e verificações

**Veredito: aprovado com ressalvas.** M1 e M2 foram corrigidos no commit `ebe3dd8` da revisão; B1 a B6 são baixos e ficam registrados.
Revisado: PR #41, branch `feat/BE-F3-006`, tarefa BE-F3-006, ADR-0006, ADR-0007, RFC-0002, RFC-0008, RFC-0009, RFC-0012 (§10.1 lido primeiro).

| Verificação | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check integration` | todos saem 0; cobertura 99,5% (limiar 98%); lint `0 issues` |
| `go test -race -count=20 -run 'Trace\|Flight\|Close' .` | ok (113 s, o timeout total de 30 s não comporta count=20) |
| `go test -race -timeout 580s -count=20 -run 'Trace\|Flight' ./collector/` | ok (177 s) |
| `GOTOOLCHAIN=go1.26.0 go test -race ./collector/` e `-run 'Flight\|Trace\|Close' .` | ok |
| go1.27.4 (toolchain padrão) | ok; `go doc` de `FlightRecorder.Stop/Start/WriteTo` e `trace.Start` idêntico nas duas versões |
| `bash tools/checktree.sh`, `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify` | ok / vazio / `all modules verified` |
| Godoc em inglês, cabeçalho de arquivo, `make doc-check` | conforme |

Arquivos fora de `Arquivos:` da tarefa: `collector/collector.go`, `gopherscope.go`, `httpapi/routes.go` (404 do trace), `collector/recipe_test.go`, RFCs; justificados em RFC §10.1, exceto `httpapi/routes.go` no registro da entrega.
Sem conferência: CI remoto (ignorado por instrução); `engenheiro-senior-golang` e a visibilidade do motivo do trace Skipped no relatório (depende de BE-F3-007).
