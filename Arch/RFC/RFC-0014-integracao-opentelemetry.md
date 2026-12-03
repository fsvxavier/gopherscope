# RFC-0014 — Integração com OpenTelemetry

- **Status:** rascunho
- **Data:** 2026-11-23
- **Decisões que implementa:** ADR-0016, ADR-0002, ADR-0017
- **Origem:** pedido do owner em 2026-11-23 ("deve poder integrar com opentelemetry")
- **Referências:** PRJ-03, PRJ-05, PRJ-07, PRJ-09, PRJ-12, DER-02, RFC-0001, RFC-0003, RFC-0009, RFC-0012, RFC-0017

## 1. Problema

Quem opera um serviço Go com OpenTelemetry quer ver o diagnóstico no backend de observabilidade que já usa: saber que uma sessão rodou, receber alerta quando aparece um problema grave e sair de um problema para o trace da requisição que o causou. O relatório HTML sozinho exige que a pessoa abra a página de cada réplica.

O módulo raiz não pode importar o OTel (PRJ-05 §3 regra 1). A integração precisa viver fora dele e funcionar com o SDK e o destino que a aplicação já configurou.

Fatos conferidos em 2026-11-23 (PRJ-12 §2 V16 a V19): `go.opentelemetry.io/otel` v1.47.0 tem traces, métricas e logs estáveis e exige Go 1.26; o sinal de profiles está em Alpha; rótulos de pprof aparecem nas amostras de CPU e nos perfis `goroutine` e `goroutineleak`, e não nos demais.

## 2. Escopo e fora de escopo

- **Escopo:** o módulo `integrations/otel` (pacote `otelscope`); o tipo `Event` e o gancho `WithObserver` do núcleo; a leitura de rótulos de correlação na análise; o campo `exemplars` do problema; o catálogo de nomes de telemetria.
- **Fora de escopo:** configuração de SDK, exportador, coletor ou backend, que são da aplicação; exportação de perfis pelo sinal de profiles do OTel (ADR-0016 §10); propagação de contexto de trace nas requisições da aplicação; os registros `slog` do núcleo (RFC-0012 §8), que continuam como estão.

## 3. Modelo

Duas partes independentes. Quem usa uma não é obrigado a usar a outra.

**Parte A, achados como telemetria.** O núcleo publica eventos de sessão para o observador registrado. O `otelscope` traduz cada evento:

| Evento do núcleo | Span | Métrica | Log |
|---|---|---|---|
| `EventSessionStart` | abre `gopherscope.session` | não | não |
| `EventStepEnd` | span filho `gopherscope.collect` ou `gopherscope.analyze`, com início e fim do passo | não | não |
| `EventSessionEnd` | fecha `gopherscope.session` com os atributos de resultado | `gopherscope.sessions` +1; `gopherscope.session.duration`; `gopherscope.findings` +1 por problema | um registro `gopherscope.finding` por problema |
| `EventDenied` | não | `gopherscope.denied` +1 | não |

**Parte B, correlação entre perfil e trace.** O `TracerProvider` embrulhado grava rótulos de pprof na goroutine do span. A análise do núcleo lê esses rótulos das amostras e preenche `Finding.exemplars` (DER-02 §3).

Catálogo de nomes. É fechado: o teste T7 falha se o módulo emitir nome fora desta tabela.

| Tipo | Nome | Unidade ou tipo | Atributos |
|---|---|---|---|
| span | `gopherscope.session` | interno | `gopherscope.session.id`, `gopherscope.recipe`, `gopherscope.trigger`, `gopherscope.session.state`, `gopherscope.findings.count`, `gopherscope.max_severity` |
| span | `gopherscope.collect` | interno | `gopherscope.profile.kind`, `gopherscope.step.skipped` |
| span | `gopherscope.analyze` | interno | `gopherscope.detectors.count` |
| contador | `gopherscope.sessions` | `{session}` | `gopherscope.recipe`, `gopherscope.session.state`, `gopherscope.trigger` |
| histograma | `gopherscope.session.duration` | `s` | `gopherscope.recipe`, `gopherscope.session.state` |
| contador | `gopherscope.findings` | `{finding}` | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence` |
| contador | `gopherscope.denied` | `{request}` | `gopherscope.denied.reason` |
| gauge | `gopherscope.finding.evidence.duration` | `s` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` (R14; vigente desde a decisão do owner de 2026-11-29) |
| gauge | `gopherscope.finding.evidence.size` | `By` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` (R14) |
| gauge | `gopherscope.finding.evidence.count` | `{item}` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` (R14) |
| gauge | `gopherscope.finding.evidence.ratio` | `1` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` (R14) |
| log | `gopherscope.finding` | evento | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence`, `gopherscope.session.id`, `gopherscope.finding.profile`, `gopherscope.finding.attribution`, `code.function.name`, `code.file.path`, `code.line.number`, `gopherscope.finding.exemplar.trace_id` (só com exemplar `trace_id`, R7; vigente desde o aceite do ADR-0026 em 2026-11-29) |

Nome do escopo de instrumentação: `github.com/fsvxavier/gopherscope/integrations/otel`, com a versão do módulo.

Invariante de cardinalidade: atributo de métrica só tem valor de enum do acervo (código de PRJ-04, severidade, confiança, estado, gatilho, motivo) ou nome de receita, e, desde 2026-11-29, nome de métrica de evidência da lista fechada de R14 e o papel `value` ou `threshold`. Função, arquivo, linha e identificador de sessão só aparecem em span e em log.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

No módulo raiz (o tipo `Event` completa o gancho citado em RFC-0012 §8):

```go
package gopherscope

type EventKind string

const (
	EventSessionStart EventKind = "session.start"
	EventStepEnd      EventKind = "step.end"
	EventSessionEnd   EventKind = "session.end"
	EventDenied       EventKind = "denied"
)

type Event struct {
	Kind      EventKind
	Time      time.Time
	SessionID string
	Recipe    string
	Trigger   string          // "manual", "auto", "cli" (DER-02 §2)
	Parent    context.Context // contexto de quem pediu a sessão; pode ser nil
	Step      *StepInfo       // só em EventStepEnd
	Report    *report.Report  // só em EventSessionEnd; não deve ser alterado
	Reason    string          // só em EventDenied: "unauthorized", "rate_limited", "busy"
}

type StepInfo struct {
	Name     string // "collect:<kind>" ou "analyze"
	Start    time.Time
	End      time.Time
	Skipped  string // motivo, quando o passo foi pulado
}

func WithObserver(fn func(Event)) Option
func WithExemplarLabels(keys ...string) Option // padrão: "trace_id", "span_id"
```

No módulo `integrations/otel`:

```go
package otelscope

// Parte A.
func Observer(opts ...Option) func(gopherscope.Event)

type Option func(*config)

func WithTracerProvider(tp trace.TracerProvider) Option
func WithMeterProvider(mp metric.MeterProvider) Option
func WithLoggerProvider(lp log.LoggerProvider) Option
func WithoutTraces() Option
func WithoutMetrics() Option
func WithoutLogs() Option
func WithMinSeverity(s report.Severity) Option // registros de log só a partir desta severidade; padrão: info

// Parte B.
func NewTracerProvider(tp trace.TracerProvider, opts ...LabelOption) trace.TracerProvider

type LabelOption func(*labelConfig)

func WithAllSpans() LabelOption // rotula todo span; o padrão é só o span raiz local
```

Uso esperado:

```go
tp := otelscope.NewTracerProvider(sdkTracerProvider) // parte B, opcional
otel.SetTracerProvider(tp)

scope, err := gopherscope.New(
	gopherscope.WithAuthorizer(authz),
	gopherscope.WithObserver(otelscope.Observer()), // parte A
)
```

As assinaturas do OTel usadas (`trace.TracerProvider`, `metric.MeterProvider`, `log.LoggerProvider`, `log.Logger.Emit`, `trace.WithLinks`, `trace.SpanContextFromContext`) foram conferidas com `go doc` na v1.47.0 (PRJ-12 §2 V16). As demais são conferidas na tarefa, antes do uso (`AGENTS.md` §3).

### 4.2 Rotas HTTP

Não acrescenta rota. O JSON do relatório ganha o campo `exemplars` em cada problema (DER-02 §3), e a página mostra a lista no cartão do problema.

### 4.3 Eventos

Os de §3. São chamadas de função em memória, síncronas, na goroutine da sessão; não há fila nem entrega garantida.

## 5. Algoritmos e regras

- **R1 — Ordem dos eventos.** Para cada sessão o núcleo publica `EventSessionStart`, zero ou mais `EventStepEnd` e exatamente um `EventSessionEnd`, inclusive em falha, cancelamento e pânico recuperado (RFC-0012 §5 R7). `EventStepEnd` é publicado depois que o passo terminou, nunca durante a janela de coleta.
- **R2 — Observador isolado.** Pânico no observador é recuperado e registrado em `slog`; a sessão e o relatório seguem. O observador roda com o rótulo de pprof `gopherscope=1`, para sair da análise (RFC-0003 §5 R7).
- **R3 — Provedores.** Cada sinal usa o provedor dado por opção; sem opção, o provedor global da API do OTel. O módulo nunca cria SDK, exportador nem leitor.
- **R4 — Span da sessão.** Criado com o instante de `EventSessionStart` e fechado com o de `EventSessionEnd`. Se `Event.Parent` tem contexto de span válido, o span da sessão é raiz de um trace novo e leva um *link* para aquele contexto; não é filho, porque a sessão roda fora do contexto da requisição (RFC-0009 §5 R2). Sessão `failed` marca o span com erro.
- **R5 — Spans de passo.** Um por `EventStepEnd`, com os instantes de `StepInfo`, filho do span da sessão. Passo pulado tem `gopherscope.step.skipped` com o motivo.
- **R6 — Métricas.** Emitidas em `EventSessionEnd` e em `EventDenied`. `gopherscope.findings` soma um por problema do relatório, depois da fusão de RFC-0003 §5 R9. Vigente desde o aceite do ADR-0026 em 2026-11-29, o contexto de cada medida segue RFC-0017 §5 R5: trace da requisição pelo primeiro exemplar `trace_id` do problema, senão o span da sessão amostrado, senão o contexto de base; com o filtro padrão do SDK, a medida sai com exemplar desse trace.
- **R7 — Logs.** Um registro por problema com severidade igual ou acima de `WithMinSeverity`, emitido com o contexto do span da sessão. Mapeamento de severidade: `critical` e `high` viram `ERROR`, `medium` vira `WARN`, `low` e `info` viram `INFO`; o texto de severidade do registro leva o valor original do problema. O corpo é o título do problema no idioma `en-US`, gerado por `report.RenderText` (RFC-0015 §4.1). `code.line.number` só é emitido quando a linha é maior que zero. Vigente desde o aceite do ADR-0026 em 2026-11-29, `gopherscope.finding.exemplar.trace_id` leva o `Value` do primeiro exemplar quando o `Label` dele é `trace_id`, e não é emitido sem ele (RFC-0017 §5 R6).
- **R8 — Rótulos de correlação.** `NewTracerProvider` devolve um provedor cujo `Tracer.Start` chama o provedor original e, para span selecionado com contexto amostrado, grava na goroutine os rótulos `trace_id` e `span_id` (hexadecimal em minúsculas, como o OTel os escreve) com `pprof.SetGoroutineLabels`. O `End` do span restaura os rótulos que a goroutine tinha antes. Span não amostrado não é rotulado.
- **R9 — Seleção de span.** Padrão: só o span raiz local (sem pai, ou com pai remoto). Com `WithAllSpans`, todo span. Os rótulos valem para a goroutine que iniciou o span e para as goroutines que ela criar depois.
- **R10 — Leitura dos rótulos na análise.** Para os perfis `cpu`, `goroutine` e `goroutineleak`, a análise lê das amostras os rótulos cujas chaves estão em `WithExemplarLabels`. Para cada problema, agrupa as amostras do local pelo valor do primeiro rótulo presente e guarda os `max_exemplars` grupos de maior valor em `Finding.exemplars`, com a participação de cada um.
- **R11 — Sem rótulo, sem lista.** Problema de perfil que não carrega rótulo (`heap`, `allocs`, `block`, `mutex`, `threadcreate`, `trace`) não tem `exemplars`, e o relatório diz que a correlação não existe para aquele perfil. Problema de perfil que carrega rótulo, mas sem amostra rotulada, tem lista vazia e nenhum aviso.
- **R12 — Máscara.** As chaves de correlação passam pela máscara de RFC-0012 §5 R5 como qualquer outra; as chaves padrão não casam com a lista de chaves sensíveis.
- **R13 — Determinismo.** `exemplars` é ordenado por valor decrescente e, no empate, pelo identificador (ADR-0004).
- **R14 — Evidência como métrica (vigente desde a decisão do owner de 2026-11-29).** Em `EventSessionEnd`, depois de `gopherscope.findings`, o observador grava o valor e o limiar da evidência dos problemas do relatório num dos quatro *gauges* de §3, escolhido pela unidade de DER-01 §1 item 3: `nanoseconds` vai para `.duration`, convertido para segundos (valor ÷ 10⁹, sem arredondar); `bytes` vai para `.size`; `count` vai para `.count`; `ratio` vai para `.ratio`. Cada gravação leva `gopherscope.finding.code`, `gopherscope.evidence.metric` (o `Evidence.Metric`) e `gopherscope.evidence.role`, que é `value` para `Evidence.Value` e `threshold` para `Evidence.Threshold`. Regras:
  1. **Lista fechada.** Só grava o par (código, métrica) que está na lista não exportada de `integrations/otel/evidence_names.go`, com a unidade da lista. Essa lista é escrita à mão em `integrations/otel/evidence_names.go` (opção (c) do orquestrador, 2026-11-30, §10.1), porque o `Code` nem sempre é literal no sítio do `report.Evidence`: `cpu/category.go:173` usa `Code: c.code` (campo de um parâmetro `category`), `mem/patterns.go:429` usa `Code: code` (parâmetro de `heapFinding`), e `growthEvidence`, `allocHint` e `waitersOf` montam `report.Evidence` sem o `Finding` no mesmo literal. A conferência é por `internal/archtest/evidence_list_test.go`, com `go/parser` e `go/ast` da biblioteca padrão, sem `go/types`, em três direções: (i) todo par que os perfis gravados de `make record` emitem, com limiar padrão e com limiar 0, está na lista com a mesma unidade, e um `Threshold` diferente de 0 exige a flag; (ii) toda entrada que nenhum perfil emite traz a linha `// unverified: <motivo>` acima; (iii) todo literal ou constante de `Metric:` em `detector/**` é métrica de alguma entrada. Em 2026-11-29 o código tinha 58 usos de `Metric:` fora de teste: 52 literais, 5 constantes (`valueDelay`, `valueContentions`, `runtimeLockField`) e 1 parâmetro (`metric` de `hotFinding`); o parâmetro é coberto por (i), não por (iii). Cada entrada da lista guarda também se o literal tem a chave `Threshold:` (regra 5). Par fora da lista, código de detector do usuário (RFC-0003 §10.1, BE-F4-002) ou unidade diferente da lista: nada é gravado, e o problema continua no contador e no log. Assim, o número de séries por serviço tem teto: duas por par da lista.
  2. **Um valor por par e sessão.** Com vários problemas do mesmo código e da mesma métrica na sessão, grava a evidência do primeiro deles na ordem do relatório. Essa ordem é a de RFC-0003 §5 R9 (severidade, depois confiança, depois valor da evidência), e assim o ponto gravado é o do problema mais grave. A regra não escolhe "o maior valor" porque há métricas em que o pior caso é o menor (`utilization` de `conc.low_parallelism` dispara abaixo do limiar), e a direção da comparação não está declarada em lugar nenhum: nem em `detector.DeclareThreshold`, nem em `report.Evidence`, nem nos RFC de detector como dado legível. Essa falta fica em §10.
  3. **Contexto.** O da medida de `gopherscope.findings` desse problema (R6, RFC-0017 §5 R5), para que o *gauge* saia com o mesmo exemplar.
  4. **O que não vira atributo.** Função, arquivo, linha, `WindowNS`, `Note` e o identificador da sessão não entram; ficam no log e no relatório.
  5. **Evidência sem limiar.** `report.Evidence.Threshold` é `float64` sem marca de ausência (`report/finding.go`; DER-02 §3 o descreve como "limiar que foi cruzado"), e há evidências de contexto sem limiar, como `idle_share` de `conc.low_parallelism` e `delay` de `conc.mutex_contention`. Por isso o ponto `threshold` só é gravado para o par cuja entrada da lista diz que o literal tem a chave `Threshold:`. Os demais pares gravam só `value`. Um limiar configurado como 0 num par com a chave continua gravado, porque é um limiar de verdade.
  A assinatura `metric.Meter.Float64Gauge(name string, options ...Float64GaugeOption) (Float64Gauge, error)` foi conferida na fonte da API v1.47.0 (`metric/meter.go`) em 2026-11-29.

| Limiar | Padrão | Significado |
|---|---|---|
| `max_exemplars` | 5 | quantos identificadores de trace por problema |
| `min_exemplar_share` | 0,01 | participação mínima de um identificador nas amostras do local para entrar na lista |

## 6. Estados e erros

Não acrescenta estado de sessão. `Observer` não devolve erro: falha de emissão é tratada pelo SDK da aplicação. `gopherscope.New` falha com `WithExemplarLabels` sem chave ou com chave vazia.

## 7. Segurança

- A telemetria segue PRJ-07 §3: nenhum argumento de função, linha de comando ou variável de ambiente; caminho de arquivo relativo ao módulo (RFC-0003 §5 R5).
- O registro de log de um problema carrega nome de função e de arquivo. Quem exporta logs para fora do ambiente decide com `WithoutLogs` ou `WithMinSeverity`.
- `trace_id` e `span_id` no relatório são identificadores opacos; não dão acesso ao trace para quem não tem acesso ao backend.
- O módulo não abre conexão de rede: quem exporta é o SDK da aplicação.

## 8. Observabilidade

Este RFC é a seção de observabilidade por OpenTelemetry dos demais. Os registros `slog` de RFC-0012 §8 não mudam; quem quer só eles no OTel pode usar uma ponte de `slog` para logs do OTel, sem este módulo.

## 9. Plano de teste

Todo `go test` com `-race -timeout 30s`.

- **T1.** Sessão com dois problemas, com provedores em memória: um span `gopherscope.session` com os atributos de §3, spans de passo filhos, `gopherscope.findings` com soma 2 e dois registros de log com o contexto do span da sessão.
- **T2.** `Event.Parent` com span válido: o span da sessão tem um *link* para ele e outro `trace_id`.
- **T3.** Sessão `failed` e sessão cancelada: exatamente um `EventSessionEnd`; span com erro; contador com o estado certo.
- **T4.** Observador que entra em pânico: sessão `done`, relatório íntegro, registro em `slog`.
- **T5.** `NewTracerProvider`: dentro do span raiz, `pprof.Label(ctx, "trace_id")` devolve o identificador; depois do `End`, os rótulos anteriores voltam; span não amostrado não rotula; com `WithAllSpans`, span filho rotula.
- **T6.** Programa-cobaia `hotpath` com duas rotas instrumentadas e carga desigual: o problema `cpu.hot_path` traz em `exemplars` o identificador da rota mais pesada em primeiro lugar. Problema de `mem.leak` na mesma sessão não tem `exemplars` e traz o aviso de R11.
- **T7.** Catálogo: todo nome de span, métrica, evento e atributo emitido nos testes está na tabela de §3.
- **T8.** Arquitetura: o módulo raiz não importa `go.opentelemetry.io`; `integrations/otel` não importa o SDK nem exportador.
- **T9.** Cardinalidade: nenhum atributo de métrica com nome de função, arquivo, linha ou identificador de sessão.
- **T10.** Mapeamento de severidade de R7 e filtro `WithMinSeverity`.
- **T11 (vigente desde o aceite do ADR-0026 em 2026-11-29).** Contexto das medidas de R6: problema com exemplar `trace_id` válido sai com exemplar desse trace; sem exemplar, com o do span da sessão; sem span da sessão e sem exemplar, sem exemplar (RFC-0017 §5 R5).
- **T12 (vigente desde o aceite do ADR-0026 em 2026-11-29).** Atributo `gopherscope.finding.exemplar.trace_id` de R7 presente só com exemplar `trace_id`, e aceito pelo catálogo de T7 (RFC-0017 §5 R6).
- **T13 (vigente desde a decisão do owner de 2026-11-29).** Evidência como métrica (R14): sessão com dois problemas do mesmo código e da mesma métrica de razão, o primeiro do relatório com `Value` 0,4 e o segundo com 0,7, grava `value` 0,4 e o `threshold` do primeiro em `gopherscope.finding.evidence.ratio` (regra 2); par sem a chave `Threshold:` na lista grava só `value` (regra 5); evidência em `nanoseconds` de 1 500 000 000 sai como 1,5 em `.duration`; cada unidade vai para o seu *gauge*.
- **T14 (vigente desde a decisão do owner de 2026-11-29).** Lista fechada (R14 regra 1): código de detector do usuário, par fora da lista e unidade divergente não gravam nada; `evidence_names.go` contém `delay`, `contentions`, `runtime_lock_delay`, `flat_share` e `cum_share`, e `internal/archtest/evidence_list_test.go` (regra 1, (i) a (iii)) falha com par emitido fora da lista ou entrada sem `unverified:`; T9 continua verde com os atributos novos. Os T13 e T14 deste RFC não são os T13 e T14 de RFC-0017: citados de fora, levam o prefixo ("RFC-0014 T13").

## 10. Abertos

- ~~Custo da troca de rótulos por span (R8), a medir na tarefa de custo e registrar em PRJ-09 §2: dono construtor.~~ Fechado em 2026-11-29 (BE-F4-005), ver §10.1.
- Nome final dos atributos `gopherscope.*`: propostos aqui; se as convenções semânticas do OTel ganharem atributos de diagnóstico de perfil, reavaliar. Dono construtor, na tarefa da parte A.
- Exportar o perfil bruto pelo sinal de profiles do OTel: depende do gatilho (a) do ADR-0016. Dono owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).
- Chaves de rótulo aceitas por padrão além de `trace_id` e `span_id` (por exemplo `span_name`): owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).
- Direção do limiar (dispara acima ou abaixo) não está declarada em `detector.DeclareThreshold` nem em `report.Evidence`. R14 regra 2 contorna isso pela ordem do relatório; se um painel precisar da direção, ela entra como campo da declaração do limiar, por revisão de RFC-0003 e ADR-0013. Dono: owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).

### 10.1 Revisões registradas

- **2026-11-25 — Origem do título em R7.** O título em `en-US` vem de `report.RenderText` (RFC-0015 §4.1), não de `report.Lookup`, que passou a devolver o modelo sem preencher. ADR-0016 ganhou nota de revisão com o backend de referência (itens 14 a 16); nada muda nos contratos deste RFC.
- **2026-11-28 — BE-F3-009: observador síncrono e fim da sessão (decisão do orquestrador).** O observador de `WithObserver` roda de forma síncrona na goroutine da sessão, como §4.3 manda; não há goroutine nem timeout por observador (ADR-0006). O godoc de `WithObserver` diz que ele deve retornar rápido. Um observador lento atrasa a sessão, e isso fica como custo conhecido, não como garantia. `EventSessionEnd` é publicado no defer de `Scope.session`, e não em `httpapi/runner.go`: o caminho comum é a API Go (`Scope.Run`, R1), e o runner só repassa `Event.Parent` e publica `EventDenied` pelo `Config.OnDenied`. `Event.Parent` pode estar cancelado quando o observador o lê. Exemplares são preenchidos depois da fusão, em `analyze`, e não em `detector.Run`. Motivo: a fusão é da raiz (`fusion.go`) e um ponto só cobre todos os detectores. Código: `event.go`, `gopherscope.go`, `collector/session.go` (`CollectWith`), `httpapi/auth.go`.
- **2026-11-28 — BE-F3-010: assinaturas do OpenTelemetry conferidas e desvios (versão v1.47.0).** O módulo `integrations/otel` usa a versão estável mais recente que o proxy de módulos entregou com `go doc`: v1.47.0 (PRJ-12 §2 V16; a `v1.47.0-rc.1` ficou de fora). Todos os `go.mod` relevantes declaram `go 1.26.0`, igual à raiz: nenhum exige Go mais novo, e a lacuna de versão de BE-F3-010 não gera desvio. Conferidas com `go doc` na v1.47.0: `trace.TracerProvider`, `trace.Tracer.Start`, `trace.Span` (embute `embedded.Span`, por isso o wrapper embute só `trace.Span`), `trace.WithNewRoot`, `trace.WithTimestamp`, `trace.WithAttributes`, `trace.WithLinks`, `trace.Link`, `trace.ContextWithSpan`, `trace.ContextWithRemoteSpanContext`, `trace.NewSpanContext`, `trace.SpanContextConfig`, `trace.SpanContextFromContext`, `trace.SpanFromContext`, `trace.WithInstrumentationVersion`, `trace.TraceID.String`, `trace.SpanID.String`, `codes.Error`, `attribute.String`, `attribute.Int`, `attribute.StringValue`, `metric.MeterProvider.Meter`, `metric.Meter.Int64Counter`, `metric.Meter.Float64Histogram`, `metric.WithUnit`, `metric.WithDescription`, `metric.WithAttributes`, `metric.WithInstrumentationVersion`, `metric.Int64Counter.Add`, `metric.Float64Histogram.Record`, `log.LoggerProvider.Logger`, `log.Logger.Emit`, `log.Record` (`SetEventName`, `SetTimestamp`, `SetSeverity`, `SetSeverityText`, `SetBody`, `AddAttributes`), `log.Severity` (`SeverityError`, `SeverityWarn`, `SeverityInfo`), `log.WithInstrumentationVersion`, `otel.GetTracerProvider`, `otel.GetMeterProvider`, `otel.GetLoggerProvider`, `runtime/pprof.WithLabels`, `runtime/pprof.Labels`, `runtime/pprof.SetGoroutineLabels`, `runtime/pprof.Label`. Do SDK, só em testes e em `examples/otel`: `sdk/trace.NewTracerProvider`, `sdk/trace.WithSpanProcessor`, `sdk/trace.WithSampler`, `sdk/trace.WithSyncer`, `sdk/trace.NeverSample`, `sdk/trace.AlwaysSample`, `sdk/trace/tracetest.NewSpanRecorder`, `sdk/metric.NewMeterProvider`, `sdk/metric.WithReader`, `sdk/metric.NewManualReader`, `sdk/metric.NewPeriodicReader`, `sdk/metric.WithInterval`, `sdk/metric.ManualReader.Collect`, `sdk/log.NewLoggerProvider`, `sdk/log.WithProcessor`, `sdk/log.NewSimpleProcessor`, `sdk/log.Exporter` (`Export`, `Shutdown`, `ForceFlush`), `sdk/log.Record.Clone`, `exporters/stdout/stdouttrace.New` e `WithWriter`, `exporters/stdout/stdoutmetric.New` e `WithWriter`. O exportador `stdoutlog` tem série própria: a versão v0.23.0 é a que depende de `otel` v1.47.0 e declara `go 1.26.0`; as demais são v1.47.0. Desvios, todos registrados aqui: (1) a lacuna do `otel/log/global` não se aplica: a v1.47.0 tem `otel.GetLoggerProvider`, e os logs usam esse provedor global (R3), sem `log/global`; (2) `gopherscope.detectors.count` não é emitido, porque `StepInfo` não traz a contagem de detectores (§4.1 não a define); pendência para este RFC; (3) a `ScopeVersion` é uma constante, `0.3.0`, fixada no release que traz o módulo (BE-F3-011), porque o módulo não tem fonte de versão em tempo de execução (`shortcut` em `catalog.go`); (4) os rótulos são restaurados a partir do contexto dado a `Start`, e a goroutine que iniciou o span é identificada pelo `runtime.Stack`, porque o runtime não expõe os rótulos atuais nem o id da goroutine (`shortcut` em `labels.go`); (5) o teste T6 chama `Scope.Analyze` sobre uma captura de 2 s, sem sessão `cpu-high`: o observador não recebe evento nesse teste, e os eventos de sessão são cobertos por `observer_test.go`; o programa do T6 é registrado no próprio módulo com `hotpath.RunLabeled` e rótulo `route`, e o `trace_id` vem do span do wrapper; (6) a tarefa cita `trace.WithTimestamp`, `trace.WithNewRoot` e demais assinaturas como conferidas na tarefa; todas constam nesta lista.
- **2026-11-29 — BE-F4-005: custo da troca de rótulos (R8) medido.** `BenchmarkSpanPlain` e `BenchmarkSpanLabeled` (em `integrations/otel`) medem `Start` e `End` de um span raiz amostrado com o provedor SDK, sem processador de span, com e sem `NewTracerProvider`: mediana de 10 execuções, 463 ns e 528 B por span sem rótulos, 15,7 µs e 1 208 B com rótulos (14 alocações contra 2). A diferença, cerca de 15,2 µs por span raiz amostrado, é o custo do R8 neste microbenchmark; o número e o limite do método estão em `docs/overhead.md` §4, e PRJ-09 §2 e §5 foram atualizados. Nenhuma regra de R8 muda; o custo maior que o esperado fica registrado para o owner decidir se a troca por span raiz é aceitável ou se a seleção de span (R9) deve ser mais restrita.
- **2026-11-29 — RFC-0017 e ADR-0026: achado ligado ao trace nos dashboards (vigente desde o aceite do ADR-0026 em 2026-11-29; esta entrada e os trechos de §3, R6, R7, T11 e T12 que a citam estão em vigor).** Os dashboards de RFC-0017 levam do achado ao trace. Para isso, duas mudanças de comportamento, sem símbolo exportado novo.
  - **R6.** A medida de `gopherscope.findings` passa a usar o contexto do trace da requisição (primeiro exemplar `trace_id`) ou do span da sessão. `gopherscope.sessions` e `gopherscope.session.duration` usam o do span da sessão. O motivo: o filtro padrão de exemplares do SDK v1.47.0 é `TraceBasedFilter`, e a medida com o contexto de base (`metrics.go`) nunca saía com exemplar.
  - **R7.** O registro de log ganha `gopherscope.finding.exemplar.trace_id`, que entra na linha do log no catálogo de §3. O atributo é só de log; a invariante de cardinalidade não muda.
  - **Testes.** T11 e T12 entram em §9. A tarefa é a BE-F5-001, e o que ficar `[não verificado]` em RFC-0017 §5 R5 é registrado aqui quando ela concluir.

- **2026-11-29 — Valor da evidência como métrica (decisão do owner, RFC-0017 §10.1).** O owner pediu o valor da evidência de cada problema nos dashboards. Entram em §3 quatro *gauges* `gopherscope.finding.evidence.*`, um por unidade de DER-01 §1 item 3, porque um instrumento do OTel tem uma unidade só; entram os atributos `gopherscope.evidence.metric` e `gopherscope.evidence.role`; a invariante de cardinalidade passa a aceitar os dois, com valor de lista fechada.
  - **R14.** Regra nova, com a lista fechada escrita à mão e conferida contra os detectores (§10.1 de 2026-11-30), um valor por par e sessão e o contexto de R6.
  - **Testes.** T13 e T14 entram em §9. A tarefa é a BE-F5-002. Os nomes que o Prometheus grava ficam em RFC-0017 §4.2, conferidos ao vivo na BE-F5-008.
  - **Por que *gauge*.** O painel mostra o número que disparou a regra em cada sessão, ao lado do limiar. Um histograma daria a distribuição entre sessões, que não foi pedida, e com buckets que variam por métrica.
- **2026-11-29 — Revisão do PR #82 (achados A1, A2, A3, B3).** R14 regra 1 aceita constante do mesmo pacote e parâmetro resolvido pelas chamadas, porque os detectores já usam as duas formas (A1). A regra 2 troca "maior valor" pelo primeiro problema na ordem de RFC-0003 §5 R9, porque a direção do limiar não está declarada (A3, lacuna em §10). A regra 5 é nova: sem a chave `Threshold:` no literal, não há ponto `threshold` (A2). T13 e T14 mudaram junto e ganharam a nota de prefixo (B3).
- **2026-11-29 — BE-F5-001 concluída: exemplar do trace nas métricas e atributo de log (RFC-0017 §5 R5, R6).** Assinaturas conferidas com `go doc` na versão do `integrations/otel/go.mod` (`go.opentelemetry.io/otel/trace` v1.47.0 e `sdk/metric/metricdata` v1.47.0): `trace.TraceIDFromHex(h string) (TraceID, error)`, `trace.NewSpanContext(config SpanContextConfig) SpanContext`, `trace.SpanContextConfig{TraceID, SpanID, TraceFlags, TraceState, Remote}`, `trace.ContextWithRemoteSpanContext(parent context.Context, rsc SpanContext) context.Context` e `metricdata.Exemplar[N]` com `TraceID []byte` e `SpanID []byte`. Na fonte do SDK v1.47.0 conferi o filtro padrão (`exemplar/filter.go`: `TraceBasedFilter` aceita o contexto se `SpanContextFromContext(ctx).IsSampled()`) e o armazenamento (`exemplar/storage.go`: grava `TraceID` quando `HasTraceID()` e `SpanID` só quando `HasSpanID()`; o exemplar sem `span_id` não é descartado).
  - **Implementação.** Nenhum símbolo exportado novo. Entram a função não exportada `measureCtx(s *session, f *report.Finding) context.Context` (`metrics.go`), a constante `attrFindingExemplarTraceID` e a constante `exemplarLabelTraceID` (`catalog.go`). `TraceIDFromHex` rejeita valor de tamanho diferente de 32, não hexadecimal e todo zero; a regra cai então para o span da sessão, sem pânico.
  - **Testes.** `integrations/otel/exemplar_test.go` cobre T11 (`TestFindingExemplarFromRequestTrace`, `TestFindingExemplarFromSession`, `TestFindingNoExemplarWithoutTrace`, `TestFindingBadExemplarFallsBack`) e T12 (`TestLogExemplarTraceID`). T7 aceita `gopherscope.finding.exemplar.trace_id`; T9 segue verde, porque o atributo é só de log.
  - **Ficou para a BE-F5-008.** Se o Prometheus recebe por OTLP o exemplar sem `span_id` (RFC-0017 §5 R5, `[não verificado]`), não foi conferido aqui: o SDK não o descarta, mas a recepção pelo backend só se prova ao vivo. Se o backend recusar, a alternativa de §10 (rótulo `span_id` na leitura de exemplares do núcleo) é decisão do construtor, e não foi tomada.
- **2026-11-30 — BE-F5-002: lista de evidência escrita à mão, sem gerador (decisão do orquestrador, opção (c)).** R14 regra 1 passa de "gerada por `go generate`" para "escrita à mão e conferida por teste". (1) `integrations/otel/evidence_names.go` guarda a lista fechada de (código, métrica, unidade, temLimiar), não exportada. (2) `internal/archtest/evidence_list_test.go`, no módulo raiz, confere a lista nas três direções de R14 regra 1; é só biblioteca padrão, porque o módulo `integrations/otel` não importa `internal/`. Motivo: o código de um par não é literal em todos os sítios (`cpu/category.go:173`, `mem/patterns.go:429`, e os helpers `growthEvidence`, `allocHint` e `waitersOf`); fechá-lo por gerador exigiria fluxo de dados, que a biblioteca padrão sem `go/types` não entrega com segurança. `go/types` não foi usado. Os demais pontos de R14 (regras 2 a 5) valem como estavam. A lista tem 60 entradas; 6 delas trazem `// unverified:`, porque nenhum perfil, dump ou trace gravado as emite, nem com limiar 0. Os casos sintéticos dos testes unitários dos detectores emitem cinco delas (`core_fraction`, `runtime_lock_delay`, `waiter`, `wait_minutes`, `block_delay`); só `inuse_retained` não aparece em teste algum (revisão do PR #87). O teste carrega perfis (cpu, allocs, heap, block, mutex, goroutine e goroutineleak, com os dumps de texto de conc e ioint), traces de rt e tracex (`GOMAXPROCS` 8) e um perfil sintético de threadcreate (o caso de `conc/threads_test.go`, porque `make record` não grava threadcreate). Antes dessa carga eram 28 entradas com `unverified:`. Os testes de R14 estão em `integrations/otel/evidence_test.go` (`TestEvidenceFirstInReport`, `TestEvidenceNoThreshold`, `TestEvidenceThresholdZero`, `TestEvidenceDurationSeconds`, `TestEvidenceUnitRouting`, `TestEvidenceClosedList`, `TestEvidenceCatalogue`) e a conferência da lista em `internal/archtest/evidence_list_test.go` (`TestEvidenceListComplete`, `TestEvidenceMetricsInList`).
- **2026-12-02 — BE-F5-011: itens abertos ficam para depois da v1.0.0 (decisão do owner).** Na conferência de publicação da v1.0.0 (BE-F5-011, Passo 4, item 7), o owner decidiu manter abertos, com ele como dono, os itens de §10 que ainda não tinham decisão: exportar o perfil bruto pelo sinal de profiles do OTel; chaves de rótulo aceitas por padrão além de `trace_id` e `span_id`; direção do limiar na declaração do limiar. Nenhum deles muda a API congelada na BE-F4-008 nem o esquema do relatório; cada um vira tarefa só por decisão do owner.
