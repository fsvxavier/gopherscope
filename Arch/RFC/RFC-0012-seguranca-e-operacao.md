# RFC-0012 — Segurança e operação em produção

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0006, ADR-0011
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-07, PRJ-09, PRJ-11, RFC-0002, RFC-0009

## 1. Problema

Um endpoint de profiling é um vetor de negação de serviço e de vazamento de informação (PRJ-07 §1). A ferramenta precisa ser segura sem configuração e previsível sob uso.

## 2. Escopo e fora de escopo

- **Escopo:** autorização, limites, máscara de dados, retenção, disparo automático, log de auditoria.
- **Fora de escopo:** autenticação (é do serviço); TLS (é do servidor HTTP).

## 3. Modelo

```go
type Limits struct {
	MinInterval    time.Duration // entre sessões
	MaxCPUWindow   time.Duration
	MaxTraceWindow time.Duration
	MaxSessions    int   // guardadas em memória
	MaxStoreBytes  int64
}
```

Padrões em PRJ-09 §3.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
// Authorizer devolve nil para permitir. Pode anexar a identidade ao contexto
// com gopherscope.WithActor(ctx, "nome") para o log de auditoria.
type Authorizer func(r *http.Request) error

type Trigger struct {
	Every     time.Duration                    // intervalo de observação
	Condition func(m MetricsSnapshot) (recipe string, fire bool)
	Cooldown  time.Duration
}
func WithTrigger(t Trigger) Option
```

### 4.2 Rotas HTTP

Não acrescenta rotas.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — Autorização.** Toda rota, inclusive `GET /`, chama o autorizador antes de qualquer trabalho. Sem autorizador: `403` (ADR-0011). `WithInsecureNoAuth` registra `slog.Warn` em `New`. `/healthz` também exige autorização: a existência do endpoint não é pública.
- **R2 — Frequência.** `MinInterval` entre o fim de uma sessão e o início da próxima; violação devolve `429` com `Retry-After`.
- **R3 — Janelas.** Janela pedida acima do máximo é recusada com `400`, não truncada em silêncio.
- **R4 — Uma por vez.** Garantida pelo coletor (RFC-0002 §6); o HTTP traduz para `409`.
- **R5 — Máscara de rótulos.** Lista de chaves de rótulo de pprof cujo valor é trocado por `***`; padrão: chaves que contêm `user`, `email`, `token`, `tenant`, `authorization`, sem diferenciar maiúsculas. Configurável.
- **R6 — Retenção.** Sessões em memória, limitadas por `MaxSessions` e `MaxStoreBytes`; a mais antiga sai primeiro. Nada em disco. Uma opção `WithStore(Store)` permite persistência fornecida pelo serviço; a biblioteca não traz implementação em disco na v1.
- **R7 — Pânico.** Pânico em detector ou em renderização é recuperado, vira erro da sessão e nunca derruba o processo. As taxas de `block` e `mutex` são restauradas mesmo assim.
- **R8 — Disparo automático.** Com `WithTrigger`, uma goroutine observa `runtime/metrics` a cada `Every` (padrão 30 s) e chama `Condition`. Se disparar e não houver sessão nem `Cooldown` ativo, roda a receita e guarda o relatório. Condições prontas: memória do heap acima de X, número de goroutines acima de Y, crescimento contínuo por N observações. Esta é a segunda exceção à regra de não ter goroutine permanente (a primeira é o gravador de voo) e só existe se configurada.
- **R9 — Orçamento de memória da análise.** A análise para e devolve resultado parcial se o perfil passa de `max_profile_bytes` (padrão 64 MiB).

## 6. Estados e erros

`ErrUnauthorized`, `ErrRateLimited`, `ErrBusy` (RFC-0001 §4.1).

## 7. Segurança

Este RFC é a seção de segurança dos demais.

## 8. Observabilidade

Registros `slog`:

| Evento | Nível | Campos |
|---|---|---|
| `gopherscope.session.start` | Info | `session_id`, `recipe`, `actor`, `trigger` (`manual` ou `auto`) |
| `gopherscope.session.end` | Info | `session_id`, `state`, `duration`, `findings`, `max_severity` |
| `gopherscope.denied` | Warn | `reason` (`unauthorized`, `cross_origin`, `rate_limited`, `busy`), `remote` |
| `gopherscope.insecure` | Warn | emitido em `New` com `WithInsecureNoAuth` |

Gancho opcional `WithObserver(func(Event))` para o serviço alimentar suas métricas.

## 9. Plano de teste

- **T1.** Sem autorizador: toda rota de RFC-0009 §4.2 devolve 403.
- **T2.** Autorizador que nega e que permite; identidade chega ao log.
- **T3.** R2: segunda sessão antes do intervalo devolve 429 com `Retry-After`.
- **T4.** R3: janela acima do máximo devolve 400.
- **T5.** R5: rótulo `user_id` sai mascarado no JSON, no HTML e no CSV.
- **T6.** R6: a sexta sessão remove a primeira; limite de bytes respeitado.
- **T7.** R7: detector que entra em pânico; sessão `failed`; taxa de mutex restaurada; processo vivo.
- **T8.** R8: condição sintética dispara uma vez e respeita o `Cooldown`; `Scope.Close()` encerra a goroutine (conferido com contagem de goroutines).

## 10. Abertos

- Nome exato das métricas de `runtime/metrics` usadas nas condições prontas: resolvido em §10.1 (2026-11-29, BE-F4-003, PRJ-12 §2 V13).

### 10.1 Revisões registradas

- **2026-11-29 — métricas do disparo automático (BE-F4-003, fecha o item de §10).** Nomes conferidos com `metrics.All()` num programa de sondagem, em Go 1.26.0 e Go 1.27.4 (`GOTOOLCHAIN` fixado). Os dois listam os nomes abaixo com o mesmo tipo e a mesma unidade. Mapeamento de `MetricsSnapshot` para `runtime/metrics`:

  | Campo do `MetricsSnapshot` | Métrica | Tipo | Versões em que existe |
  |---|---|---|---|
  | `HeapInuseBytes` | `/memory/classes/heap/objects:bytes` | bytes (`KindUint64`) | 1.26.0, 1.27.4 |
  | `Goroutines` | `/sched/goroutines:goroutines` | contagem (`KindUint64`) | 1.26.0, 1.27.4 |
  | `GCCPUFraction` | `/cpu/classes/gc/total:cpu-seconds` ÷ `/cpu/classes/total:cpu-seconds` | segundos acumulados (`KindFloat64`) | 1.26.0, 1.27.4 |

  `HeapInuseBytes` é aproximação: o `runtime.MemStats.HeapInuse` inclui também o espaço livre dentro de spans em uso (`/memory/classes/heap/unused:bytes`), que não entra. `GCCPUFraction` é acumulado desde o início do processo, como o `runtime.MemStats.GCCPUFraction`. **Fora desta entrega:** CPU do processo como taxa. `/cpu/classes/user:cpu-seconds` é acumulado e só daria uso por diferença entre observações; a condição de CPU não entra em `MetricsSnapshot` nesta entrega e fica para revisão (lacuna da tarefa BE-F4-003). Métrica ausente numa versão deixa o campo zerado e `New` registra `slog.Warn` com o nome.

- **2026-11-27 — recusa por origem é registrada (decisão do owner; fix-origin-healthy, PR #53, furo M1).** A recusa de origem cruzada (403 de RFC-0009 §5 R7) registra `gopherscope.denied` em Warn, com `reason` = `cross_origin` e `remote` = `r.RemoteAddr`, pelo mesmo logger do autorizador. O motivo `cross_origin` é só do registro: a resposta continua com o código `unauthorized` de §6, sem código novo. Nenhum cabeçalho, token ou query entra no registro. Se o autorizador recusar a mesma requisição, o registro é o dele (`unauthorized`), uma única vez, porque o autorizador roda antes da verificação de origem. Código: `httpapi/handler.go` (`checkOrigin`), teste `TestCrossOriginLogged` e `TestCrossOriginAfterAuthorizer`. Motivo: a tarefa BE-F2-009 pedia o registro com `remote`, e o acervo não o definia.

- **2026-11-27 — tamanho e traço no caminho de sessão (BE-F2-003, PR #38).** Um perfil bruto acima de `max_profile_bytes` é descartado antes de ser lido ou mascarado, com o mesmo motivo de `Load` (`profile larger than max_profile_bytes`), e não fica disponível para download (R9). O execution trace não é perfil pprof e não passa pela máscara de rótulos: a BE-F3-006, que coloca o trace na sessão, decide entre mascarar os eventos de `trace.Log`, task e region ou não servir o trace por download; até lá a sessão não coleta trace. Pânico de detector é recuperado por regra em `detector.Run` e vira `not_evaluated`, e as outras regras rodam; pânico na análise ou no relatório vira erro da sessão (leitura de R7 decidida pelo orquestrador). Motivo: achados M1 e M2 da revisão.

- **2026-11-27 — entrada maior que o limite de bytes (BE-F2-001, PR #33).** O `Put` da Store nunca remove a entrada que acabou de gravar: uma sessão terminada que sozinha passa de `max_bytes` remove as terminadas mais antigas e fica legível até o próximo `Put`. Motivo: sem isso o resultado sumia no próprio `Put` e o `GET` respondia 404 para uma sessão que acabou de terminar. Decisão do orquestrador; o limite passa a ser flexível para uma entrada.

- **2026-11-23 — tipo `Event` (ADR-0016).** O gancho `WithObserver(func(Event))` de §8 passa a ter o tipo `Event` e a ordem de publicação definidos em RFC-0014 §4.1 e §5 R1 e R2. Os registros `slog` de §8 não mudam. Motivo: o módulo de integração com OpenTelemetry consome esse gancho.
- **2026-11-27 — BE-F2-003: decisões de implementação e lacunas.** (a) `remote` do registro `gopherscope.denied` é `r.RemoteAddr`, o endereço da conexão; `X-Forwarded-For` não entra, e o cabeçalho de proxy só existe com a opção de confiar em proxy (BE-F2-006). (b) R9: um perfil cujos bytes passam de `max_profile_bytes` não é lido. Ele vira passo com `skipped: "profile larger than max_profile_bytes"` e um aviso no relatório; os outros perfis seguem. A regra fica em `analysis.Load`, para o caminho de sessão e o de análise offline. (c) R5: os rótulos são mascarados em um ponto só. `analysis.Load` mascara cada entrada antes de qualquer análise, e a sessão mascara os bytes brutos que o download serve (`analysis.MaskProfileBytes`). O traço de execução não é perfil pprof e não é mascarado: lacuna, pois `trace.Log` tem rótulos próprios que a máscara não alcança. (d) R6 e o achado B2: `Config.Store` entra em `httpapi`, e um `Scope` tem um store e um runner, construídos uma vez em `New`. Antes, cada prefixo montava o seu, o que multiplicava o limite de sessões e deixava o intervalo mínimo contornável com `Handler()` e `HandlerAt(prefixo)`. (e) Achado B1: `HandlerAt` devolve a mesma API e ignora `basePath`; as rotas respondem na raiz até BE-F2-006 (prefixo em `httpapi/basepath.go`). Sob prefixo, a rota responde 404 depois da autorização, sem vazamento. (f) R7 e o pânico em detector: `detector.Run` já recupera o pânico de cada regra e o lista em `notEvaluated` com `panic: …`; a sessão termina `done` e as demais regras rodam. R7 diz que o pânico "vira erro da sessão". O comportamento do detector foi mantido, e o conflito fica para decisão do owner. Pânico fora das regras (carga, análise, relatório) vira erro da sessão em `recoverPanic`. (g) R2: o fim da sessão é marcado com o relógio injetado, e a verificação do intervalo e o registro da nova sessão são uma seção crítica do runner. (h) R3: a janela padrão da receita também é conferida contra o máximo, e uma receita que coleta `trace` tem o próprio máximo. Código: `httpapi/auth.go`, `httpapi/limits.go`, `httpapi/runner.go`, `analysis/mask.go`, `gopherscope.go`, `options.go`.
- **2026-11-27 — trace: sem máscara e sem download por padrão (BE-F3-006, decisão do orquestrador).** A decisão herdada de BE-F2-003 foi resolvida assim: o trace bruto não passa pela máscara de rótulos (`trace.Log`, task e region não são mascarados), e por isso não é servido por download: `GET /sessions/{id}/profiles/trace` responde 404 (RFC-0009 §10.1). O trace entra no relatório só pelo resumo (`tracex.Summarize`, BE-F3-007), e o resumo não guarda rótulos de tarefa nem mensagens de `trace.Log`; guarda só nomes de função de até 12 quadros nas esperas (RFC-0008 §10.1). Motivo: mascarar eventos de trace exigiria reescrever o formato binário do trace, fora de escopo, e a superfície de download não se justifica sem isso. A sessão coleta o trace quando a receita pede (`gc-latency`, `full`).
