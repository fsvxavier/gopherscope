# RFC-0017 — Dashboards do Grafana e stack local de referência para a integração OpenTelemetry

- **Status:** rascunho
- **Data:** 2026-11-29
- **Decisões que implementa:** ADR-0026, ADR-0016, ADR-0020, ADR-0022
- **Origem:** pedido do owner em 2026-11-29 (ADR-0026, Origem)
- **Referências:** RFC-0014, RFC-0016, RFC-0015, RFC-0003, RFC-0012, PRJ-04 §3, PRJ-05 §3, PRJ-07, PRJ-08 §2

## 1. Problema

Quem liga `otelscope.Observer` (RFC-0014) recebe spans, métricas e logs, mas não tem painel. Montar um painel exige saber três coisas: como cada backend grava os nomes do catálogo de RFC-0014 §3, que consulta separa cada um dos 22 códigos de PRJ-04 §3 e como ir de um achado ao trace. Este RFC desenha os dashboards, a stack local que os mostra funcionando e os dois testes que provam que cada painel cita nomes reais e recebe dado.

Fatos conferidos em 2026-11-29 (fonte entre parênteses):

- **F1.** As versões estáveis mais recentes eram estas (página de releases do GitHub de cada projeto, tag conferida no Docker Hub com HTTP 200):
  - OpenTelemetry Collector contrib v0.166.0, de 2026-11-24;
  - Prometheus v3.16.0, de 2026-11-05;
  - Loki v3.7.11, de 2026-11-27 (a v4.0.0 ainda está em `rc`);
  - Tempo v3.1.1, de 2026-10-21;
  - Grafana v13.3.2, de 2026-11-24.
- **F2.** O Prometheus v3.16.0 tem a opção `--web.enable-otlp-receiver` (`cmd/prometheus/main.go`) e a *feature flag* `--enable-feature=exemplar-storage` (`docs/feature_flags.md`). A seção `otlp:` aceita `translation_strategy`, com padrão `UnderscoreEscapingWithSuffixes`: troca por sublinhado o caractere que não é letra, dígito ou dois-pontos e acrescenta os sufixos de unidade e `_total` (`docs/configuration/configuration.md`).
- **F3.** A *flag* `created-timestamp-zero-ingestion` do Prometheus v3.16.0 vale só para *scrape* (PrometheusProto e OpenMetrics), não para OTLP. Um contador que nasce com valor 1 por OTLP não tem amostra zero antes, e `increase` sobre a primeira amostra dá 0 (`docs/feature_flags.md`).
- **F4.** O Loki v3.7.11 recebe OTLP nativo em `http://loki:3100/otlp` pelo exportador `otlphttp` do coletor e guarda os atributos do registro de log como *structured metadata* (`docs/sources/send-data/otel/`).
- **F5.** O Tempo v3.1.1 tem exemplo oficial em binário único, com `-target=all` e sem Kafka (`example/docker-compose/single-binary/` na tag v3.1.1).
- **F6.** O conector `spanmetrics` do coletor contrib v0.166.0 gera `traces.span.metrics.calls` e `traces.span.metrics.duration` por `span.name` e pelas dimensões configuradas. A unidade do histograma é configurável, `ms` ou `s` (README do conector na tag v0.166.0).
- **F7.** No SDK de métricas do OTel para Go v1.47.0, o filtro padrão de exemplares é `exemplar.TraceBasedFilter`, que aceita a medida se `trace.SpanContextFromContext(ctx).IsSampled()`. O exemplar leva o `trace_id` quando há, e o `span_id` só quando o contexto o tem (`sdk/metric/config.go`, `exemplar/filter.go`, `exemplar/storage.go`). `trace.TraceIDFromHex`, `trace.NewSpanContext` e `trace.ContextWithRemoteSpanContext` existem em `go.opentelemetry.io/otel/trace` v1.47.0 (`trace.go`, `context.go`).
- **F8.** `integrations/otel/metrics.go` mede com `o.base`, o contexto de base do observador. Por isso hoje nenhuma medida sai com exemplar. Os identificadores de `Finding.exemplars` não saem em atributo nenhum (`logs.go`).
- **F9.** O catálogo de texto tem 22 códigos de problema: as chaves de `report/catalog/en-US.json`, sem as que têm `/` (subtipos) e sem `messages`. São 6 de `cpu`, 5 de `mem`, 6 de `conc`, 3 de `io` e 2 de `rt`.

## 2. Escopo e fora de escopo

- **Escopo:**
  - os dashboards em `examples/dashboards/dashboards/`, o `compose.yaml` e as configurações dos cinco serviços;
  - o provisionamento do Grafana e os três README;
  - o modo OTLP de `examples/otel`;
  - a mudança de `integrations/otel` que liga achado e trace (R5, R6);
  - o valor da evidência como métrica (RFC-0014 §5 R14) e o painel M3 que o mostra (R3);
  - o modo de demonstração `-demo` de `examples/otel`, que dispara os 22 códigos com carga real (R9);
  - o teste estático (`tools/dashboards`) e o teste ao vivo (`tests/live/dashboards`).
- **Fora de escopo:**
  - alertas e regras de gravação do Prometheus; ficam para a aplicação, como o SDK (ADR-0016 item 2);
  - Mimir, Alloy, Helm e Kubernetes;
  - autenticação, TLS e retenção da stack, que é só local (§7);
  - o sinal de profiles do OTel (ADR-0016 item 10);
  - qualquer mudança no módulo raiz.

## 3. Modelo

Fluxo de dados, da aplicação ao painel:

```
aplicação (SDK OTel + otelscope.Observer + otelscope.NewTracerProvider)
   │ OTLP/HTTP :4318 (ou gRPC :4317)
   ▼
otel-collector (contrib) ── traces ──► tempo:4317 (OTLP gRPC)
   │                    └─ traces ──► connector spanmetrics ──► metrics
   ├─ metrics ─────────────────────► prometheus:9090/api/v1/otlp (otlphttp)
   └─ logs ────────────────────────► loki:3100/otlp (otlphttp)
                                        ▼
                     grafana:3000 (provisioning: 3 fontes de dados + 6 dashboards)
```

Dashboards (o `uid` é fixo e o título é em inglês, como os nomes do catálogo):

| Arquivo | `uid` | Conteúdo |
|---|---|---|
| `gopherscope-overview.json` | `gopherscope-overview` | sessões por estado, receita e gatilho; recusas por motivo; duração da sessão; achados por severidade, por área e por código; duração das etapas; etapas puladas; achados recentes; links para os cinco dashboards de área |
| `gopherscope-cpu.json` | `gopherscope-cpu` | uma linha (*row*) por código `cpu.*` |
| `gopherscope-mem.json` | `gopherscope-mem` | uma linha por código `mem.*` |
| `gopherscope-conc.json` | `gopherscope-conc` | uma linha por código `conc.*` |
| `gopherscope-io.json` | `gopherscope-io` | uma linha por código `io.*` |
| `gopherscope-rt.json` | `gopherscope-rt` | uma linha por código `rt.*` |

Variáveis de *template*, iguais em todo dashboard:

- `DS_PROMETHEUS`, `DS_LOKI` e `DS_TEMPO`, do tipo `datasource`, com `query` igual a `prometheus`, `loki` e `tempo`;
- `service`, do tipo `query` sobre `${DS_PROMETHEUS}`, com `label_values(gopherscope_sessions_total, job)`, múltipla e com "All" valendo `.*`.

Invariantes:

- **I1.** Nenhum painel nem consulta tem `datasource.uid` diferente de `${DS_PROMETHEUS}`, `${DS_LOKI}` ou `${DS_TEMPO}`.
- **I2.** Toda consulta cita só nomes da tabela de §4.2.
- **I3.** Cada código de F9 tem, no dashboard da sua área, os painéis M1, M2 e L1 de §5 R3.
- **I4.** A área é o prefixo do código antes do primeiro ponto. Nenhuma consulta depende de atributo de área, que não existe no catálogo (ADR-0026, Alternativas).

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Nenhuma assinatura exportada nova. `integrations/otel` muda só o comportamento e o catálogo não exportado (`catalog.go`), por R5 e R6. O teste estático lê as constantes de `catalog.go` com `go/parser` e `go/ast` (biblioteca padrão) e não exige que elas sejam exportadas, de modo que a superfície congelada na BE-F4-008 não muda.

`examples/otel` ganha uma opção de linha de comando, assim:

```
-otlp <endpoint>   # ex.: 127.0.0.1:4318; liga os exportadores OTLP/HTTP dos três sinais no lugar da saída padrão
-demo              # roda as sessões de demonstração de R9 (os 22 códigos) no lugar da sessão única; combina com -otlp
```

Os exportadores são `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp` v1.47.0, `.../otlpmetric/otlpmetrichttp` v1.47.0 e `.../otlplog/otlploghttp` v0.23.0, listados pelo proxy de módulos em 2026-11-29. As assinaturas são conferidas com `go doc` na tarefa `[não verificado: New, WithEndpoint e WithInsecure de cada um na versão fixada; v0.23.0 do otlploghttp depender de otel v1.47.0]`.

### 4.2 Nomes derivados por backend

O catálogo de RFC-0014 §3 é a fonte. Os nomes abaixo são o que cada backend grava na configuração deste RFC: `translation_strategy: UnderscoreEscapingWithSuffixes` escrita explicitamente no `prometheus.yaml` (F2) e a configuração padrão de OTLP do Loki. A coluna "conferido" diz o que o teste ao vivo (T10) tem de provar antes de a documentação mostrar a consulta (ADR-0016 item 15).

| Origem (RFC-0014 §3) | Backend | Nome gravado | Conferido |
|---|---|---|---|
| contador `gopherscope.sessions` (`{session}`) | Prometheus | `gopherscope_sessions_total` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| histograma `gopherscope.session.duration` (`s`) | Prometheus | `gopherscope_session_duration_seconds_bucket`, `_sum`, `_count` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| contador `gopherscope.findings` (`{finding}`) | Prometheus | `gopherscope_findings_total` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| contador `gopherscope.denied` (`{request}`) | Prometheus | `gopherscope_denied_total` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| *gauges* `gopherscope.finding.evidence.duration` (`s`), `.size` (`By`), `.count` (`{item}`), `.ratio` (`1`) (RFC-0014 R14) | Prometheus | `gopherscope_finding_evidence_duration_seconds`, `gopherscope_finding_evidence_size_bytes`, `gopherscope_finding_evidence_count`, `gopherscope_finding_evidence_ratio`; rótulos `gopherscope_evidence_metric`, `gopherscope_evidence_role` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| atributos de métrica `gopherscope.recipe`, `.session.state`, `.trigger`, `.finding.code`, `.finding.severity`, `.finding.confidence`, `.denied.reason`, `.evidence.metric`, `.evidence.role` | Prometheus | o mesmo nome com `.` trocado por `_` (`gopherscope_finding_code` …) | F2 |
| recurso `service.name` | Prometheus | rótulo `job` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| conector `spanmetrics`, com `histogram.unit: s` e `dimensions: [gopherscope.profile.kind]` | Prometheus | `traces_span_metrics_duration_seconds_bucket`, `traces_span_metrics_calls_total`; rótulos `span_name`, `status_code`, `gopherscope_profile_kind` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| atributos do log `gopherscope.finding` (RFC-0014 §3, mais `gopherscope.finding.exemplar.trace_id` de R6) | Loki | *structured metadata* com `.` trocado por `_` (`gopherscope_finding_code`, `code_function_name`, `code_file_path`, `code_line_number`, `gopherscope_finding_exemplar_trace_id` …); `trace_id` e `span_id` do contexto do registro | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| recurso `service.name` | Loki | rótulo de índice `service_name` | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |
| spans `gopherscope.session`, `.collect` e `.analyze` com os atributos de RFC-0014 §3 | Tempo (TraceQL) | `name = "gopherscope.collect"`, `span.gopherscope.step.skipped` … sem troca de nome | conferido em 2026-12-01 por T9 a T14, com a saída do backend (ver §10.1) |

Nomes permitidos fora do catálogo, porque são do PromQL ou da stack: `le`, `job`, `instance`, `span_name`, `status_code`, `service_name`, `detected_level`, `trace_id`, `span_id`. A lista é fechada e o teste estático (T3) a usa. Ela e os nomes `traces_span_metrics_*` resolvem uma tensão entre duas decisões do owner: a 2 diz que as consultas citam só nomes do catálogo, e a 3 pede a duração das etapas. A duração só existe como span, e o conector `spanmetrics` a transforma em métrica, com nomes que não estão no catálogo de RFC-0014. Por isso os nomes do conector e os rótulos da stack ficam numa lista fechada e explícita, e nenhum outro nome passa.

### 4.3 Eventos

Não acrescenta evento ao núcleo. O teste ao vivo produz os eventos de RFC-0014 §3 chamando a função devolvida por `otelscope.Observer` com eventos sintéticos (§9 T9).

### 4.4 Layout de `examples/dashboards` e versões fixadas

```
examples/dashboards/
├── README.md                     # en-US, a documentação de uso
├── README.pt-BR.md
├── README.es-ES.md               # os três idiomas da documentação de uso (convenção do PR #80)
├── compose.yaml
├── collector/config.yaml
├── prometheus/prometheus.yaml
├── loki/loki.yaml
├── tempo/tempo.yaml
├── grafana/provisioning/datasources/datasources.yaml
├── grafana/provisioning/dashboards/dashboards.yaml
└── dashboards/gopherscope-{overview,cpu,mem,conc,io,rt}.json
```

| Serviço | Imagem | Portas publicadas (só `127.0.0.1`) |
|---|---|---|
| coletor | `otel/opentelemetry-collector-contrib:0.166.0` | 4317, 4318 |
| Prometheus | `prom/prometheus:v3.16.0` | 9090 |
| Loki | `grafana/loki:3.7.11` | 3100 |
| Tempo | `grafana/tempo:3.1.1` | 3200 |
| Grafana | `grafana/grafana:13.3.2` | 3000 |

As tags existem no Docker Hub (F1). O formato de cada arquivo de configuração vem do exemplo oficial da mesma versão e é conferido na tarefa `[não verificado: chaves de loki.yaml e tempo.yaml em modo binário único nas versões fixadas]`. A tag nunca é `latest` nem só a linha principal (`v3`, `13.0`).

## 5. Algoritmos e regras

- **R1 — Fonte de dados por variável.** Todo `datasource` de painel e de alvo é `{"type": "<tipo>", "uid": "${DS_<TIPO>}"}`. O provisionamento da stack cria as fontes com `uid` `prometheus`, `loki` e `tempo`, e a variável escolhe a fonte padrão do tipo. A importação em outro Grafana funciona pela mesma variável, sem `__inputs` `[não verificado: comportamento de variável do tipo datasource no provisionamento do Grafana 13.3.2]`.
- **R2 — Visão geral.** O dashboard `gopherscope-overview` tem estes painéis, nesta ordem, com estas consultas:
  - O1, sessões por estado: `sum by (gopherscope_session_state) (gopherscope_sessions_total{job=~"$service"})`, em *stat*, e `increase(...[$__rate_interval])`, em série temporal;
  - O2, sessões por receita e gatilho: `sum by (gopherscope_recipe, gopherscope_trigger) (gopherscope_sessions_total{job=~"$service"})`;
  - O3, recusas: `sum by (gopherscope_denied_reason) (gopherscope_denied_total{job=~"$service"})`;
  - O4, duração da sessão: `histogram_quantile(0.5 | 0.95, sum by (le, gopherscope_recipe) (rate(gopherscope_session_duration_seconds_bucket{job=~"$service"}[$__rate_interval])))`;
  - O5, achados por severidade: `sum by (gopherscope_finding_severity) (gopherscope_findings_total{job=~"$service"})`;
  - O6, achados por área: `sum by (area) (label_replace(gopherscope_findings_total{job=~"$service"}, "area", "$1", "gopherscope_finding_code", "([a-z]+)\\..*"))`;
  - O7, achados por código: tabela de `sum by (gopherscope_finding_code, gopherscope_finding_severity) (gopherscope_findings_total{job=~"$service"})`, com link de cada linha para o dashboard da área;
  - O8, duração das etapas: `histogram_quantile(0.95, sum by (le, span_name, gopherscope_profile_kind) (rate(traces_span_metrics_duration_seconds_bucket{span_name=~"gopherscope.collect|gopherscope.analyze"}[$__rate_interval])))`;
  - O9, etapas puladas: TraceQL `{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }`, em tabela;
  - O10, achados recentes: LogQL `{service_name=~"$service"} | gopherscope_finding_code != ""`, em tabela com os links de R4.

  O motivo de pulo não vira dimensão do conector, porque é texto livre (`collector/*.go` monta o motivo com `err.Error()`) e explodiria a cardinalidade.
- **R3 — Linha por código.** Em cada dashboard de área há uma *row* por código da área, com título igual ao código. Cada uma tem três painéis com `gopherscope_finding_code="<código>"`:
  - **M1**, série temporal de `sum by (gopherscope_finding_severity) (increase(gopherscope_findings_total{job=~"$service", gopherscope_finding_code="<código>"}[$__rate_interval]))`, com exemplares ligados;
  - **M2**, *stat* de `sum(gopherscope_findings_total{job=~"$service", gopherscope_finding_code="<código>"})`;
  - **M3**, série temporal de `max by (gopherscope_evidence_metric, gopherscope_evidence_role) (<gauge>{job=~"$service", gopherscope_finding_code="<código>"})`, uma consulta por *gauge* que tem par desse código na lista de RFC-0014 R14, com exemplares ligados. A unidade do painel vem do *gauge*: `s` para `.duration`, `bytes` para `.size`, `none` para `.count` e `none` com quatro casas para `.ratio`. A razão não usa `percentunit`, porque DER-01 §1 itens 3 e 5 não lhe dão teto de 1 (`growth_ratio`, por exemplo, passa de 1). A série `threshold` só existe para os pares cuja entrada da lista tem limiar (RFC-0014 R14 regra 5). Código sem par na lista não tem M3;
  - **L1**, tabela de LogQL `{service_name=~"$service"} | gopherscope_finding_code="<código>"`, com colunas de título (corpo), severidade, confiança, função, arquivo, linha e os dois identificadores de trace.

  M2 existe por F3: na primeira sessão de um processo, M1 mostra 0, e M2 já mostra o total. Os cinco dashboards de área são gerados por `go generate ./tools/dashboards/...` a partir do catálogo de F9, da lista de RFC-0014 R14 (lida de `integrations/otel/evidence_names.go` por `go/ast`) e de um modelo único de *row*, nunca escritos à mão. Assim, código novo no catálogo vira *row* nova ao regenerar. A tabela de §5.1 também é gerada por script.
- **R4 — Links do achado.** Na tabela L1 e no painel O10, a coluna `trace_id` do registro leva ao trace da sessão no Tempo, e a coluna `gopherscope_finding_exemplar_trace_id`, quando existe, leva ao trace da requisição (R6). Os dois links abrem o Explore com `${DS_TEMPO}` e o valor da célula `[não verificado: formato da URL do Explore no Grafana 13.3.2]`. O link do log a partir do trace (`tracesToLogsV2`) e o da métrica ao trace (`exemplarTraceIdDestinations`) são configurados nas fontes de dados do provisionamento. Quem importa os JSON em outro Grafana configura os dois na sua fonte, e o README diz como.
- **R5 — Métrica com o contexto do trace (revisão de RFC-0014 R6).** Cada `Add` de `gopherscope.findings` usa um contexto escolhido nesta ordem:
  1. Se o problema tem `Exemplars` e o primeiro tem `Label` igual a `trace_id` e um `Value` que `trace.TraceIDFromHex` aceita, o contexto é `trace.ContextWithRemoteSpanContext` com um `SpanContext` desse `trace_id`, marcado como amostrado e sem `span_id`.
  2. Senão, se o span da sessão existe e está amostrado, é o contexto desse span.
  3. Senão, é o contexto de base.

  `gopherscope.sessions` e `gopherscope.session.duration` usam a mesma regra sem o passo 1. Com o filtro padrão do SDK (F7), o exemplar leva o `trace_id` da requisição ou da sessão. Os atributos de métrica não mudam, e a invariante de cardinalidade de RFC-0014 §3 continua valendo. Se a aplicação configurar outro filtro de exemplares, a métrica sai sem exemplar, e isso é decisão dela `[não verificado: Prometheus guardar exemplar sem span_id recebido por OTLP]`.
- **R6 — Trace da requisição no log (revisão de RFC-0014 R7).** O registro `gopherscope.finding` ganha o atributo `gopherscope.finding.exemplar.trace_id`, com o `Value` do primeiro exemplar, quando o `Label` dele é `trace_id`. Sem exemplar com esse rótulo, o atributo não é emitido. O atributo é só de log, nunca de métrica.
- **R7 — Stack.** `compose.yaml` declara os cinco serviços de §4.4, com `healthcheck` em cada um e com o Grafana dependendo dos outros quatro por `condition: service_healthy` `[não verificado: comando de healthcheck disponível em cada imagem, porque imagens sem shell exigem outra forma]`. O coletor tem três *pipelines* (`traces`, `metrics` e `logs`) e o conector `spanmetrics` de `traces` para `metrics`. O Prometheus roda com `--web.enable-otlp-receiver` e `--enable-feature=exemplar-storage`. O Grafana monta `grafana/provisioning/` e `dashboards/` só para leitura.
- **R8 — Modo OTLP de `examples/otel`.** Com `-otlp`, o exemplo troca os três exportadores de saída padrão pelos OTLP/HTTP, sem TLS, para o endpoint dado. Roda uma sessão e encerra os provedores, o que envia o que estiver pendente. Sem `-otlp`, o comportamento de BE-F3-010 não muda, e `-record` continua sem enviar telemetria (RFC-0016 §5 R5).
- **R9 — Modo de demonstração de `examples/otel` (decisão do owner de 2026-11-29).** Com `-demo`, o exemplo roda uma sessão por receita, em sequência (CPU, heap e allocs, goroutine, block e mutex, trace), cada uma sob um span de requisição, com as cargas da área ligadas durante a janela. As cargas ficam no pacote `main` do próprio exemplo, nos arquivos `examples/otel/demo_<área>.go`, uma função por código, porque o defeito plantado fica no pacote `main` (RFC-0016 §3 I4, ADR-0021 item 4), com a marcação `// gopherscope:expect <código>` na linha que o problema aponta: são cópias da carga dos exemplos `problem-*` (RFC-0016) e, para `conc.low_parallelism`, `rt.gc_latency` e `rt.sched_latency`, que não têm exemplo, da cobaia de `internal/testprog`. Copiar é obrigatório, porque o módulo do exemplo está fora da árvore que pode importar `internal/` e os `problem-*` são `package main`. As consultas de banco usam `pkg/sqltest`, como `problem-io-n-plus-one`; o HTTP usa `httptest` local. Regras:
  1. **Vida das cargas.** Cada carga recebe o `context.Context` da sessão e para quando ele é cancelado, no fim da sessão. O `-demo` só retorna depois de todas pararem (`sync.WaitGroup`). As cargas de vazamento (`conc.goroutine_leak`, `mem.leak`) são soltas depois da sessão: o canal que segura as goroutines é drenado e o mapa é zerado. A carga de `conc.deadlock` deixa as goroutines num `select` entre um canal que ninguém escreve e `ctx.Done()`. RFC-0006 §5 R3 conta `select` e `chan receive` como espera de sincronização, então o problema dispara e a goroutine sai com a sessão. Nenhuma goroutine da demonstração sobrevive à sessão dela, sem exceção.
  2. **Limiares.** Onde a janela curta não alcança o padrão de RFC-0004 a RFC-0008, o exemplo baixa o limiar pela configuração pública (ADR-0013), como os `problem-*` fazem, e o README diz qual limiar mudou. Em `conc.deadlock`, a demonstração usa `conc.stuck_min_minutes = 0`. RFC-0006 §10.1 dizia que só o teste ao vivo usa 0; a revisão registrada ali em 2026-11-29 acrescenta a demonstração, com a mesma ressalva: com 0, o problema prova só a forma.
  3. **Prova.** `examples/otel/demo_test.go` roda cada sessão e confere, para cada código de F9, um problema com o código e a linha marcada. O binário de teste do exemplo, com os testes que já existem, cabe em `-timeout 30s` com `-race` `[não verificado: medir na tarefa; se não couber, a demonstração vira o exemplo próprio examples/otel-demo, decisão a registrar em §10.1 e a devolver ao orquestrador, porque um subpacote quebraria I4]`.
  4. **Sem `-otlp`.** A telemetria vai para a saída padrão, como no modo padrão; `-record` não se combina com `-demo`.

### 5.1 Mapa painel → sinal por código

Gerado por script a partir de F9. M1, M2 e L1 são os de R3. O M3 não entra na tabela: depende da lista de RFC-0014 R14, que nasce na BE-F5-002, e o T4 o confere direto contra essa lista. Na coluna de trace, "sessão" é o `trace_id` do registro de log. "Requisição" é `gopherscope_finding_exemplar_trace_id` (R6), que só existe quando o perfil do achado carrega rótulo (RFC-0014 §5 R11). O teste T4 refaz esta tabela a partir do catálogo e falha se um código não tiver os três painéis.

<!-- gerada por script a partir de report/catalog/en-US.json: 22 códigos -->
| Código | Dashboard (`uid`) | Métrica (Prometheus) | Log (Loki) | Trace (Tempo, R4) |
|---|---|---|---|---|
| `conc.channel_block` | `gopherscope-conc` | M1, M2 com `gopherscope_finding_code="conc.channel_block"` | L1 com `gopherscope_finding_code="conc.channel_block"` | sessão; requisição se R11 de RFC-0014 permitir |
| `conc.deadlock` | `gopherscope-conc` | M1, M2 com `gopherscope_finding_code="conc.deadlock"` | L1 com `gopherscope_finding_code="conc.deadlock"` | sessão; requisição se R11 de RFC-0014 permitir |
| `conc.goroutine_leak` | `gopherscope-conc` | M1, M2 com `gopherscope_finding_code="conc.goroutine_leak"` | L1 com `gopherscope_finding_code="conc.goroutine_leak"` | sessão; requisição se R11 de RFC-0014 permitir |
| `conc.low_parallelism` | `gopherscope-conc` | M1, M2 com `gopherscope_finding_code="conc.low_parallelism"` | L1 com `gopherscope_finding_code="conc.low_parallelism"` | sessão; requisição se R11 de RFC-0014 permitir |
| `conc.mutex_contention` | `gopherscope-conc` | M1, M2 com `gopherscope_finding_code="conc.mutex_contention"` | L1 com `gopherscope_finding_code="conc.mutex_contention"` | sessão; requisição se R11 de RFC-0014 permitir |
| `conc.thread_creation` | `gopherscope-conc` | M1, M2 com `gopherscope_finding_code="conc.thread_creation"` | L1 com `gopherscope_finding_code="conc.thread_creation"` | sessão; requisição se R11 de RFC-0014 permitir |
| `cpu.busy_loop` | `gopherscope-cpu` | M1, M2 com `gopherscope_finding_code="cpu.busy_loop"` | L1 com `gopherscope_finding_code="cpu.busy_loop"` | sessão; requisição se R11 de RFC-0014 permitir |
| `cpu.gc_pressure` | `gopherscope-cpu` | M1, M2 com `gopherscope_finding_code="cpu.gc_pressure"` | L1 com `gopherscope_finding_code="cpu.gc_pressure"` | sessão; requisição se R11 de RFC-0014 permitir |
| `cpu.hot_path` | `gopherscope-cpu` | M1, M2 com `gopherscope_finding_code="cpu.hot_path"` | L1 com `gopherscope_finding_code="cpu.hot_path"` | sessão; requisição se R11 de RFC-0014 permitir |
| `cpu.logging` | `gopherscope-cpu` | M1, M2 com `gopherscope_finding_code="cpu.logging"` | L1 com `gopherscope_finding_code="cpu.logging"` | sessão; requisição se R11 de RFC-0014 permitir |
| `cpu.regex_compile` | `gopherscope-cpu` | M1, M2 com `gopherscope_finding_code="cpu.regex_compile"` | L1 com `gopherscope_finding_code="cpu.regex_compile"` | sessão; requisição se R11 de RFC-0014 permitir |
| `cpu.serialization` | `gopherscope-cpu` | M1, M2 com `gopherscope_finding_code="cpu.serialization"` | L1 com `gopherscope_finding_code="cpu.serialization"` | sessão; requisição se R11 de RFC-0014 permitir |
| `io.conn_pool_starvation` | `gopherscope-io` | M1, M2 com `gopherscope_finding_code="io.conn_pool_starvation"` | L1 com `gopherscope_finding_code="io.conn_pool_starvation"` | sessão; requisição se R11 de RFC-0014 permitir |
| `io.n_plus_one` | `gopherscope-io` | M1, M2 com `gopherscope_finding_code="io.n_plus_one"` | L1 com `gopherscope_finding_code="io.n_plus_one"` | sessão; requisição se R11 de RFC-0014 permitir |
| `io.slow_external_call` | `gopherscope-io` | M1, M2 com `gopherscope_finding_code="io.slow_external_call"` | L1 com `gopherscope_finding_code="io.slow_external_call"` | sessão; requisição se R11 de RFC-0014 permitir |
| `mem.alloc_churn` | `gopherscope-mem` | M1, M2 com `gopherscope_finding_code="mem.alloc_churn"` | L1 com `gopherscope_finding_code="mem.alloc_churn"` | sessão; requisição se R11 de RFC-0014 permitir |
| `mem.heap_escape` | `gopherscope-mem` | M1, M2 com `gopherscope_finding_code="mem.heap_escape"` | L1 com `gopherscope_finding_code="mem.heap_escape"` | sessão; requisição se R11 de RFC-0014 permitir |
| `mem.leak` | `gopherscope-mem` | M1, M2 com `gopherscope_finding_code="mem.leak"` | L1 com `gopherscope_finding_code="mem.leak"` | sessão; requisição se R11 de RFC-0014 permitir |
| `mem.read_all` | `gopherscope-mem` | M1, M2 com `gopherscope_finding_code="mem.read_all"` | L1 com `gopherscope_finding_code="mem.read_all"` | sessão; requisição se R11 de RFC-0014 permitir |
| `mem.string_concat` | `gopherscope-mem` | M1, M2 com `gopherscope_finding_code="mem.string_concat"` | L1 com `gopherscope_finding_code="mem.string_concat"` | sessão; requisição se R11 de RFC-0014 permitir |
| `rt.gc_latency` | `gopherscope-rt` | M1, M2 com `gopherscope_finding_code="rt.gc_latency"` | L1 com `gopherscope_finding_code="rt.gc_latency"` | sessão; requisição se R11 de RFC-0014 permitir |
| `rt.sched_latency` | `gopherscope-rt` | M1, M2 com `gopherscope_finding_code="rt.sched_latency"` | L1 com `gopherscope_finding_code="rt.sched_latency"` | sessão; requisição se R11 de RFC-0014 permitir |

## 6. Estados e erros

Não acrescenta estado. Falha de exportação OTLP é do SDK da aplicação (RFC-0014 §6). No teste ao vivo, a falta de Docker pula com motivo e `LIVE_REQUIRED=1` faz falhar (ADR-0022 item 8). Painel sem dado reprova com o `uid` do dashboard, o título do painel e a consulta.

## 7. Segurança

- A stack é só local:
  - toda porta é publicada em `127.0.0.1`;
  - o Grafana tem `GF_AUTH_ANONYMOUS_ENABLED=true` com papel `Viewer`;
  - nenhum serviço tem TLS nem autenticação.

  O README de cada idioma abre com o aviso de que a configuração não é de produção.
- **Nenhuma credencial no repositório.** Nenhum arquivo de `examples/dashboards` traz senha, token, chave ou URL de serviço real, e o teste estático (T7) procura `password`, `token`, `secret` e `apikey` com valor. O Grafana não recebe senha de administrador pelo repositório; o teste ao vivo usa só o acesso anônimo `[não verificado: papel Viewer basta para POST /api/ds/query no Grafana 13.3.2; se não bastar, a tarefa registra e usa Editor só no teste]`.
- A telemetria segue PRJ-07 §3 e RFC-0014 §7. O identificador de trace da requisição já está no relatório (`Finding.exemplars`) e é opaco. Levá-lo ao log não expõe dado novo além do que o backend de traces já tem.
- Nome de cliente ou de serviço real não aparece em painel, consulta ou dado sintético (`AGENTS.md` §3). O `service.name` do teste é `gopherscope-dashboards-live`.

## 8. Observabilidade

Este RFC é o consumidor da observabilidade de RFC-0014. Não acrescenta span; acrescenta um atributo de log (R6), muda o contexto das medidas (R5) e usa os *gauges* de evidência de RFC-0014 R14.

## 9. Plano de teste

Todo `go test` com `-race -timeout 30s`. Estáticos, em `tools/dashboards` (módulo raiz, só biblioteca padrão):

- **T1.** Todo `dashboards/*.json` é JSON válido, tem `uid` único e igual ao de §3, título e as quatro variáveis de §3.
- **T2.** Toda fonte de dados de painel e de alvo satisfaz I1 e R1.
- **T3.** Cada nome `gopherscope_*` ou `traces_span_metrics_*` de cada expressão PromQL e LogQL está na tabela de §4.2, derivada das constantes de `integrations/otel/catalog.go`, lidas por `go/ast`, ou na lista fechada de §4.2. O mesmo vale para cada `span.gopherscope.*` e cada `name = "…"` de TraceQL. Os nomes entre crases das colunas "Nome" e "Atributos" da tabela de catálogo de RFC-0014 §3 são iguais, como conjunto, aos valores das constantes de `catalog.go`, para que o catálogo do RFC e o do código não divirjam.
- **T4.** Cada código de F9, lido de `report/catalog/en-US.json`, tem M1, M2 e L1 no dashboard da sua área (I3), e M3 quando tem par na lista de RFC-0014 R14. Cada arquivo de área gravado é igual à saída do gerador de R3. Código novo no catálogo sem painel, ou arquivo editado à mão, reprova.
- **T5.** A visão geral tem os painéis O1 a O10 de R2, e O7 tem link para os cinco dashboards de área.
- **T6.** `compose.yaml` tem as cinco imagens de §4.4 com a tag da tabela, sem `latest`, e toda porta publicada começa com `127.0.0.1:`.
- **T7.** Nenhum arquivo de `examples/dashboards` tem `password`, `token`, `secret` ou `apikey` seguido de valor não vazio.
- **T8.** Prova negativa: um JSON de teste com `uid` de fonte de dados fixo, um com métrica `gopherscope_bogus_total` e um catálogo de teste com um código a mais fazem T2, T3 e T4 falharem.

De integração, em `integrations/otel`: RFC-0014 §9 T11 a T14, que provam R5, R6 e a evidência com provedores em memória do SDK. A numeração deles é a de RFC-0014, e os números coincidem com os deste RFC sem ter o mesmo sentido: fora de cada RFC, cite sempre com o prefixo ("RFC-0014 T13", "RFC-0017 T13").

Ao vivo, em `tests/live/dashboards`, com a tag `live`:

- **T9.** `TestMain` sobe `examples/dashboards/compose.yaml` com o módulo `compose` do `testcontainers-go` e espera o `healthcheck` dos cinco serviços. O teste emite, pelo `otelscope.Observer` com exportadores OTLP/HTTP:
  - uma sessão `done` com 22 problemas, um por código de F9;
  - uma sessão `failed`;
  - uma etapa pulada;
  - três recusas, uma por motivo de RFC-0014 §4.1.

  O problema `cpu.hot_path` leva um exemplar com o `trace_id` de um span real `GET /x`.
- **T10.** Os nomes de §4.2 existem nos backends, conferidos pelas APIs de cada um: `/api/v1/label/__name__/values` do Prometheus, `/loki/api/v1/detected_fields` ou uma consulta do Loki, e a busca do Tempo. Cada `[não verificado]` de §4.2 é resolvido aqui e registrado em §10.1.
- **T11.** Para cada dashboard e cada alvo de cada painel, uma chamada `POST /api/ds/query` do Grafana, com `$service` igual a `.*`, devolve pelo menos um *frame* com uma linha. Nos painéis M2, O1, O3 e O5, o valor é maior que zero.
- **T12.** `/api/v1/query_exemplars` do Prometheus devolve, para `gopherscope_findings_total{gopherscope_finding_code="cpu.hot_path"}`, o `trace_id` do span `GET /x`. O registro de log desse problema traz o mesmo valor em `gopherscope_finding_exemplar_trace_id`. `/api/traces/<id>` do Tempo responde 200 para esse trace e para o da sessão.
- **T13.** O comando verificável do README que envia telemetria, `bin/examples/otel -otlp 127.0.0.1:4318`, roda com exit 0 contra a stack (ADR-0020 item 5). O binário é o que `make examples` compila, pré-requisito de `make live`; assim, nenhum `go run` compila dentro do alarme de 30 s. A subida (`docker compose up -d --wait`) é conferida à mão na BE-F5-003, e o teste ao vivo sobe o mesmo `compose.yaml` pelo módulo `compose`, sem a CLI do Docker.
- **T14 (dados reais).** O teste roda `bin/examples/otel -otlp 127.0.0.1:4318 -demo` contra a stack e confere, por `POST /api/ds/query`, que cada código de F9 aparece em M2 com valor maior que zero e que cada M3 tem a série `value`, e também a `threshold` quando o par tem limiar na lista de RFC-0014 R14 (regra 5). Os sintéticos de T9 continuam: provam a sessão `failed`, a etapa pulada e as recusas, que a demonstração não gera. Se a demonstração passar do alarme de 30 s, T14 vai para um pacote próprio (`tests/live/dashboards/demo`).


## 10. Abertos

- ~~Valor da evidência (`Evidence.Value`) como métrica: dono owner.~~ Fechado em 2026-11-29: o owner decidiu que entra na F5 (RFC-0014 R14, R3 M3, BE-F5-002), ver §10.1.
- ~~Gerador de demonstração dos 22 códigos: dono owner.~~ Fechado em 2026-11-29: o owner decidiu que entra na F5 (R9, T14, BE-F5-005), ver §10.1.
- Exemplar sem `span_id` (R5): se o Prometheus ou o Grafana recusarem, a alternativa é gravar também o rótulo `span_id` na leitura de exemplares (RFC-0014 R10), o que muda o núcleo. Dono: construtor, na BE-F5-001 e na BE-F5-008.
- Os itens `[não verificado]` de §4.1, §4.2, §4.4, R1, R4, R5, R7, R9 e §7: dono construtor, cada um na tarefa que usa o item (BE-F5-001 a BE-F5-008). A resolução é registrada em §10.1, e a documentação de uso só mostra o item depois de conferido, porque `TestNoTODOInPublicDocs` da BE-F4-008 recusa `[não verificado]` em `README.md` e `docs/*.md`.
- A regra de idioma da documentação de uso (README em `en-US`, `.pt-BR` e `.es-ES`) vem do PR #80 e não está escrita num ADR nem num RFC. Dono: owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).

### 10.1 Revisões registradas

- **2026-12-01 — BE-F5-008: testes ao vivo dos dashboards, decisões de execução e nomes conferidos (T9 a T14).** Estado: T9 a T14 passam em 5 rodadas seguidas de `make -o examples live-dashboards` e numa rodada completa de `make live-dashboards` (desenho do feed contínuo, abaixo).
  - **Quem sobe a stack.** O `-timeout 30s` do `go test` não cabe na subida (Loki leva de 35 s a 100 s para `/ready`). Por decisão do owner, `make live-dashboards` remove o que sobrou (`cmd/down`), sobe a stack com `tests/live/dashboards/cmd/up` (que envia os comandos), inicia o feed contínuo em segundo plano (`cmd/feed`), espera o arquivo de pronto, roda `go test -race -timeout 30s ./dashboards/...` (que só consulta os backends) e, em qualquer resultado (`trap` da receita), para o feed e derruba com `cmd/down`. `TestMain` não sobe a stack. Sem stack, os testes pulam com `Docker indisponível ou stack fora do ar`; com `LIVE_REQUIRED=1`, falham.
  - **Códigos de saída de `cmd/up`.** 0: stack pronta e comandos enviados. 2: sem Docker e sem `LIVE_REQUIRED` (os testes pulam). 1: falha (o alvo ainda roda `cmd/down`). O make compila `cmd/up`, `cmd/feed` e `cmd/down` antes de usá-los: `go run` devolve 1 para qualquer código de saída do filho (medido: `go run ./dashboards/cmd/up` sem Docker saiu com 1), e o 2 de `cmd/up` nunca chegava ao alvo; o caminho de skip estava quebrado e foi corrigido (teste: `DOCKER_HOST=unix:///nonexistent make -o examples live-dashboards` sai com 0, com SKIP em T9 a T14; com `LIVE_REQUIRED=1`, sai com erro).
  - **Projeto fixo.** `compose.StackIdentifier("gs-f5-008-live")`, para `cmd/down` remover o projeto que `cmd/up` subiu. Não colide com `docker compose -p gs-f5-008`, usado à mão.
  - **Ryuk desligado (`TESTCONTAINERS_RYUK_DISABLED=true`) só em `cmd/up` e `cmd/down`.** Medido: com o Ryuk ligado, o reaper removia os containers do projeto quando `cmd/up` terminava. O `cmd/down` é quem remove.
  - **Interrupção.** O `trap` da receita trata EXIT, SIGINT e SIGTERM: para o feed e roda `cmd/down`. Medido: SIGINT no grupo de processos do make, com a stack e o feed no ar, deixou 0 containers `gs-f5` e nenhum `feed`, com o make saindo com 130. SIGKILL não é tratado; a próxima rodada começa por `cmd/down`, que remove o que sobrou. À mão: `cd tests/live && TESTCONTAINERS_RYUK_DISABLED=true go run ./dashboards/cmd/down`, ou `docker compose -p gs-f5-008-live -f examples/dashboards/compose.yaml down -v`.
  - **Prazos.** Subida e Loki têm 300 s; os dois comandos têm 120 s próprios; o feed espera o pronto por até 240 s (`ReadyTimeout`). Medido: subida de 4m38s numa rodada antiga. Cada consulta dos testes repete até 20 s (`deadline`), abaixo dos 30 s do pacote.
  - **Feed (`dashboards/feed`, revisado em 2026-12-01).** Desenho anterior: três lotes em disparo único, cada um com espera pelo crescimento de `gopherscope_sessions_total`. Desenho atual: `feed.Run` envia uma rodada a cada 5 s (sessão concluída com os 22 códigos, sessão com etapa pulada, sessão falha e as três recusas) até receber SIGINT ou SIGTERM, com os provedores de traces, métricas e logs vivos durante todo o processo (contador cumulativo nunca é recriado) e reader periódico de 5 s. `cmd/feed` cria o arquivo de pronto quando: há sessões e três recusas no Prometheus; o `calls_total` de `gopherscope.collect` tomou dois valores (duas descargas do coletor); e as expressões de O4 e O8 (janela de 4 min) têm pontos. Os testes só leem os backends e repetem a consulta até o prazo: o teste não depende mais de a atividade ter acontecido dentro da janela do rate no instante da consulta, porque o feed continua enviando enquanto ele roda.
  - **Medição do rate (causa de O8).** Com o contador de `gopherscope.collect` medido em `query_range` com passo de 5 s, as duas descargas do coletor caíram 65 s uma da outra (14:54:19 e 14:55:24). Um `rate()` com janela de 1 min nunca tem as duas amostras; O8 ficava sem linha. A espera do feed, e não só o crescimento do contador, resolve isso.
  - **T11: janela e passo.** `intervalMs` de 60 s (janela do `$__rate_interval`, 4 passos), `from = now-10m`, `to = now`. A janela é de 10 min, e não o início exato do feed, porque o processo de teste não conhece esse instante. Não mudei o dashboard.
  - **T11: janela e rates (superado).** A hipótese da época (janela do `increase` sem amostras) vale para o desenho de disparo único: com atividade só em três instantes, a janela de `$__rate_interval` (60 s de passo mais o intervalo de coleta, cerca de 75 s) tinha 0 ou 1 amostra. Com o feed contínuo (amostra a cada 5 s no SDK e a cada 15 s nas span metrics), a janela tem amostras em qualquer instante.
  - **T11: causa de O8 medida e correção (2026-12-01, BE-F5-008, orquestrador).** O `metrics_flush_interval` padrão do conector `spanmetrics` é 60 s (README de `spanmetricsconnector` v0.166.0). Com o `$__rate_interval` do painel, a janela quase nunca tinha duas amostras. Correção: `examples/dashboards/collector/config.yaml` ganhou `metrics_flush_interval: 15s` (igual ao `scrape_interval` de 15 s do Prometheus). Validado com `validate` da imagem `otel/opentelemetry-collector-contrib:0.166.0` (saída 0; com chave inventada a mesma imagem recusa, "has invalid keys"). Medido com a stack no ar às 20:27–20:28 UTC: `traces_span_metrics_calls_total{span_name="gopherscope.collect"}` mudou em 20:27:35, 20:27:53, 20:28:08 e 20:28:25 (espaçamento de 15 a 17 s, antes de 65 s).
  - **T11: rodadas com `make -o examples live-dashboards` (examples já construídos, sem `make examples`).** Rodada 1 (`make live-dashboards`, 19 min): T11 falhou em O1 (refId A, `increase`), O3, O4 (refIds A e B) e O8. Rodada 2: T11 falhou só em O3 (`gopherscope_denied_total`). Rodada 3, com a espera nova do feed (abaixo): o feed falhou no lote 2 ("contador de sessões não cresceu: prazo esgotado"), antes do T11, que não rodou. Nenhuma rodada ficou verde.
  - **O3: causa medida.** `gopherscope_denied_total` (rótulo `gopherscope_denied_reason`) só aparece no fim do feed: `query_range` com passo de 5 s mostrou a primeira amostra às 20:35:56 e a última às 20:36:16, enquanto `gopherscope_sessions_total` já tinha amostras desde 20:35:06. As três recusas são o último envio do feed (rodada 2), e o feed não esperava por elas. Correção aplicada em `tests/live/dashboards/feed/feed.go`: `Send` espera (com `stack.Poll`, prazo) até `sum(gopherscope_denied_total{job=…})` >= 3, depois das consultas de O4 e O8. Essa alteração não estava em `Arquivos:` da tarefa; registrada como diferença.
  - **Falha do lote 2: causa medida em parte (2026-12-01, BE-F5-008).** O poll do lote 2 comparava `sum(gopherscope_sessions_total{job=…})` com o valor visto no lote 1 (`prev`). O baseline é contaminado por dados de uma rodada anterior com o mesmo `job`: com a stack de uma rodada anterior no ar, a primeira consulta devolveu 3 com `target=0` (2 do lote 1 mais 1 da série `failed` velha), isto é, o valor antigo, e não o do processo novo. Se o total antigo for maior ou igual ao novo, o contador do processo novo (cumulativo, recomeça em 0) fica abaixo de `prev` e o poll espera até o prazo de 300 s: "contador de sessões não cresceu: prazo esgotado". Medido com o feed antigo: 1 rodada com stack nova, 6 rodadas sequenciais com `job` novo (`service.name` por variável de ambiente, 35 a 45 s cada) e 4 em paralelo sob carga de CPU passaram; 7 rodadas com o `job` fixo sobre uma stack usada passaram, mas a primeira consulta já devolveu o baseline contaminado. A falha em si (esperar até o prazo) não foi reproduzida. A causa não está provada como a única; o desenho atual a elimina por construção: a receita remove a stack antes de subir (`cmd/down`), e o feed não compara contador com baseline, só espera os gates acima.
  - **T12: flake de 1 em 16, causa medida.** Em 1 de 6 rodadas, `TestExemplarLinksTrace` falhou em "sem exemplar com trace_id 7edb2d8614725a8fcc9877f49f6326a". O id tem 31 dígitos: a busca do Tempo (`/api/search`) corta o zero à esquerda do trace id (o id real começa com 0), e o exemplar do Prometheus e o metadado do Loki guardam os 32 dígitos. Correção em `getTraceIDs` (`feed_live_test.go`): completa com zeros à esquerda até 32 dígitos. A lista "exemplares lidos: []" dessa mensagem era vazia por outro motivo: a leitura rodava depois de o contexto vencer; não é prova de que não havia exemplar.
  - **T11: repetição e o que ainda atrasa.** `TestEveryPanelHasData` repete só os alvos que falharam, a cada 1 s, até 20 s, e registra com `t.Logf` os que estavam vazios na primeira consulta. Em 2 de 12 rodadas com esse registro, O1 (refId A) e O4 (refIds A e B) estavam sem linha na primeira consulta e tiveram dado depois de 2 e de 10 tentativas (1,8 s e 9,9 s no teste). A causa desse atraso não foi medida (hipótese: a janela de `$__rate_interval` em passo de 60 s, no último ponto, ainda sem a segunda amostra do contador de sessões ou do histograma); a repetição o cobre dentro do prazo.
  - **Revisão do PR 101 (2026-12-01, rodada 20-25-34, aprovado com ressalvas): correções.**
    - **A1.** `make live` (CI, `LIVE_REQUIRED=1`) passou a incluir `./dashboards` e `./pkg/stack`, que falhavam sem a stack e dividiam projeto e portas com ela. O alvo agora exclui os dois (`go list -tags=live ./... | grep -v -e /dashboards -e /pkg/stack`). `LIVE_REQUIRED=1 make live` com Docker e sem a stack: verde, 60 s, só os pacotes de ADR-0022. O `TestUpDownComposeFile` (sobe a stack inteira, 25 s de 30 s) foi trocado por `TestUpDeadlineLeavesNothing` (Up com prazo de 4 s tem de falhar sem deixar container do projeto; 8 s), que roda de `make live-dashboards`, antes de `cmd/up`. `.github/workflows/ci.yml` não mudou: o job `live` roda `make live` e não precisa da stack; **nenhum job de CI roda `live-dashboards`** (decisão do owner, se quiser um).
    - **M1.** O `Down` da limpeza de `stack.Up` usava o `ctx` já vencido; agora tem contexto próprio de 60 s. Vermelho antes: com o Up de 4 s, cinco containers `gs-f5-008-live-*` ficaram no host. `cmd/up` devolvia 2 para qualquer erro de `Up`; agora só o erro que embrulha `stack.ErrNoDocker` (`Available` falha, ou a mensagem do compose diz que a API do Docker não é alcançada, medido com `DOCKER_HOST=unix:///nonexistent`, onde o health check do provider ainda acha o socket padrão) dá 2; o resto dá 1. A receita roda `cmd/down` também no código 2 (sem Docker ele avisa "nada a remover" e sai com 0). Provas: sem Docker, `make -o examples live-dashboards` sai com 0 e T9 a T14 dão SKIP; com `LIVE_REQUIRED=1` sai com erro.
    - **M2.** `pollCtx(t)` (e `pollBudget`, com teste de tabela sem Docker) limita o prazo de cada teste ao que resta de `t.Deadline()` menos 3 s de reserva (mínimo 1 s, máximo 20 s). **B1.** `Options.Ready` devolve erro; se o `cmd/feed` não grava o arquivo de pronto, `Run` termina com esse erro (saída 1); o `until` da receita para em 300 s. **B2.** T11 descarta a passada cortada pelo prazo e mostra os motivos da última passada completa, não `context deadline exceeded`. **B4.** T10 confere `code_function_name`, `code_file_path` e `code_line_number` nas linhas do Loki de `otel-demo` (o feed sintético não leva Location) e os valores de `gopherscope_evidence_metric` no Prometheus.
    - **Ressalvas aceitas.** **B3:** a regra do depguard com OpenTelemetry vale para todo o satélite `tests/live`, não só para `dashboards/feed`; o depguard não filtra por diretório com a mesma lista, e o satélite só tem o feed como consumidor. **B5:** `feed.Run` não tem teste sem Docker (precisa dos exportadores OTLP e dos backends; `round` e `findings` têm) e a lista de evidências é cópia de `integrations/otel/evidence_names.go` sem teste de deriva. **B6:** T12 não afirma o trace "da sessão" à parte porque as sessões do feed levam `Parent` e ficam no mesmo trace de `GET /x`; a causa do atraso de O1 e O4 na primeira consulta continua sem medida (repetição cobre, `t.Logf` registra).
    - **Provas:** `make -o examples live-dashboards` duas vezes verde (213 s e 221 s; `pkg/stack` 8,8 s e `dashboards` 2,2 s e 8,1 s); `make lint`, `make doc-check` e `go mod tidy -diff` limpos; `docker ps` sem `gs-f5`.
  - **Estado e provas (2026-12-01).** Cinco rodadas seguidas de `make -o examples live-dashboards`, todas verdes (T9 a T14), com o Makefile final: 194 s, 192 s, 192 s, 201 s e 190 s (da subida ao fim, sem `make examples`; pacote `dashboards` em 2,1 s, 2,1 s, 2,1 s, 11,1 s e 2,0 s). Uma rodada completa `make live-dashboards` (com `make examples`): verde, 455 s. Rodadas anteriores com o mesmo desenho, ainda com `go run` na receita: 5 de 6 verdes antes da correção do T12 (a falha foi o T12 acima), depois 5 de 5 e uma completa verde (457 s). Depois de cada rodada, `docker ps` sem container `gs-f5`. `make examples-record EXAMPLE=otel-demo`: a saída gravada muda a cada regravação (percentual, número de amostras e `trace_id` dos exemplares; os mesmos 3 achados e as mesmas chaves), por isso não foi regravada nem commitada. Os passos de `[x]` da tarefa foram marcados; a linha de status não foi trocada.
  - **Diferenças em relação à tarefa.** `Makefile` (alvo `live-dashboards`), `tests/live/dashboards/cmd/feed/main.go` (novo), `cmd/up`, `cmd/down` (cabeçalho separado do `package`, `make doc-check`), `feed/feed.go`, `feed/feed_test.go`, `panels.go`, `panels_live_test.go`, `demo_live_test.go`, `feed_live_test.go`, `doc.go`, `tests/live/README.md`, `tests/live/.golangci.yml` (OpenTelemetry na lista de imports do satélite: o feed já os usava e o `make lint` falhava com 13 achados desde a entrada anterior), `tests/live/pkg/stack/client.go` (`errcheck` do `Body.Close`) e `examples/dashboards/collector/config.yaml` (`metrics_flush_interval: 15s`, justificado acima). Nenhum dashboard nem limiar mudou.
  - **Nomes de §4.2 conferidos (saída do backend, 2026-12-01).** Prometheus (`/api/v1/label/__name__/values`): `gopherscope_sessions_total`, `gopherscope_session_duration_seconds_{bucket,sum,count}`, `gopherscope_findings_total`, `gopherscope_denied_total` (rótulo `gopherscope_denied_reason`, três valores no feed), `gopherscope_finding_evidence_{duration_seconds,size_bytes,count,ratio}` (rótulos `gopherscope_evidence_metric`, `gopherscope_evidence_role` com `value` e `threshold`), `traces_span_metrics_{duration_seconds_bucket,calls_total}`. `job` vale o `service.name` quando não há `service.namespace` (`otel-demo`, `gopherscope-dashboards-live`, `unknown_service:otel` no exemplo sem `service.name`). Loki: `service_name` é rótulo de índice; `gopherscope_finding_code`, `gopherscope_session_id`, `trace_id`, `span_id` e `gopherscope_finding_exemplar_trace_id` são metadados estruturados (`detected_fields` e stream labels de `query_range`). Tempo: `{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }` acha o span com a etapa pulada; `{ resource.service.name = "..." && name = "GET /x" }` acha o trace do feed. Exemplar: `trace_id` no rótulo do exemplar de `gopherscope_findings_total{gopherscope_finding_code="cpu.hot_path"}`, com o mesmo valor do trace de `GET /x`.
  - **Diferenças em relação a §4.2 e a §9.** `$service` vale `.+` no lugar de `.*`, porque o Loki recusa `.*` (2026-12-01). O exemplar do `cpu.hot_path` é posto por `Finding.Exemplars` (rótulo `trace_id`), como o observer lê; sem isso não há exemplar. `examples/otel` não define `service.name`, e por isso o job dele é `unknown_service:otel`.
  - **Módulos.** `tests/live/go.mod` ganhou o módulo `compose` v0.45.0 e subiu grpc de v1.67.0 para v1.83.2, protobuf, `go.opentelemetry.io/otel/sdk/metric`, `sdk/trace`, `trace` e genproto (`go mod tidy` e `go mod verify`). `examples/otel-demo` passou a declarar `go.opentelemetry.io/otel` como direta (`go mod tidy`).

- **2026-12-01 — Revisão do PR #94 (BE-F5-006).** A variável `service` usa All = `.+`, porque o Loki recusa `{service_name=~".*"}` (matcher compatível com vazio); `examples/otel-demo` não define `service.name` e o painel O8 (`traces_span_metrics_*`, rótulo `service_name`) não filtra por `$service`: os dois ficam para a BE-F5-008, que consome o valor ao vivo.
- **2026-12-01 — BE-F5-006: teste estático dos dashboards e overview conferidos (T1, T2, T3, T5, T8).**
  - **Esquema aceito (R1 e §3).** O overview usa o modelo clássico do Grafana 13.3.2, com `schemaVersion` 42. O valor vem do bundle do frontend da própria imagem `grafana/grafana:13.3.2` (`public/build/18631.*.js`: `schemaVersion:42` no modelo padrão e `schemaVersion=e.schemaVersion??0` na carga). Sem `schemaVersion`, a API `GET /api/dashboards/uid/gopherscope-overview` devolveu o arquivo sem migrar; com 42 devolveu `provisioned: true`, `schemaVersion: 42` e 11 painéis. `[não verificado: migração até a versão final no navegador; 42 foi medido no bundle, não numa migração]`.
  - **Nomes (§4.2, T3).** `tools/dashboards/names.go` deriva o conjunto de `integrations/otel/catalog.go` (constantes, por `go/parser`) e de `metrics.go` (tipo e unidade de cada instrumento). Desvio: o tipo e a unidade vêm de `metrics.go`, não só de `catalog.go`. Os nomes de `traces_span_metrics_*` e os rótulos do conector ficam na lista fechada de `names.go`.
  - **Exceção de T3.** `gopherscope.detectors.count` está na tabela de RFC-0014 §3 e não é emitido (desvio 2 de RFC-0014 §10.1, 2026-11-28). `TestRFCCatalogMatchesCode` aceita a exceção e falha se o nome aparecer no código ou se a revisão sair.
  - **O7 (R2).** Os cinco links de área ficam no painel, não em cada linha: o link por linha exigiria mapear o código para a área dentro da consulta. `[não verificado: link de dados por linha no Grafana 13.3.2]`. T5 pede só os cinco uids.
  - **Conferido na stack (2026-12-01, `examples/otel-demo -otlp 127.0.0.1:4318`, saída 0).** Prometheus: `gopherscope_sessions_total`, `gopherscope_findings_total`, `gopherscope_session_duration_seconds_{bucket,sum,count}`, `gopherscope_finding_evidence_{duration_seconds,size_bytes,count,ratio}`, `traces_span_metrics_{duration_seconds_bucket,calls_total}`; rótulos `gopherscope_finding_{code,severity}`, `gopherscope_{recipe,session_state,trigger,profile_kind,evidence_metric,evidence_role}`, `span_name`, `le`, `job`. Exemplar com `trace_id` em `cpu.hot_path`. Loki: `service_name`, `gopherscope_finding_code`, `gopherscope_session_id`, `gopherscope_finding_exemplar_trace_id` (um fluxo), `trace_id`, `span_id`. Tempo: o span `gopherscope.collect` e o atributo `span.gopherscope.step.skipped` (texto do motivo: `= true` e `= false` não casam, `!= nil` casa).
  - **Achado para o owner.** `job` vale `unknown_service:otel-demo`, porque `examples/otel-demo` não define `service.name`. A variável `service` lista esse valor. Decidir se a demonstração ganha `service.name`.
  - **Não conferido, fica para BE-F5-008.** `gopherscope_denied_total` não apareceu (a demonstração não gera recusa; a sessão sintética de T9 gera). Os painéis O3 e O9 dependem dessas sessões. `[não verificado: T10 e T11 com a API de cada backend]`.
  - Stack `gs-f5-006` derrubada com `down -v`; nenhum container de outro projeto foi tocado.

- **2026-12-01 — BE-F5-005: a falha de `mem.alloc_churn` medida e corrigida na carga (revisão do PR #92, achado A1).** Corrige a "instabilidade conhecida" da entrada abaixo, que fica como estava: a fração retida do site de churn não ficava entre 0 e 0,018. Com `-race`, Go 1.27.4 no WSL2 e limiares abertos só para ler a evidência, ela mediu de 0 a 0,093 em 12 execuções isoladas da sessão heap-churn (4 acima de 0,05), e a revisão mediu 0,1669 em 1 de 8. Com `mem.churn_retained_ratio` 0,05 (regra estrita, `detector/mem/churn.go`), o site era descartado como retenção. Causa: as cargas rodavam durante o GC do segundo retrato do heap (`ForceGC`), e uma fatia alocada durante esse GC conta como em uso no retrato. Correção na carga, não no limiar: as cargas da sessão heap-churn param 1,9 s depois de começar, 100 ms antes do fim da janela de 2 s, e o limiar fica no padrão. Depois disso, a fração retida mediu de 0 a 0,0037 em 12 execuções e a fatia do site de 0,087 a 0,110 contra 0,05. O binário de teste inteiro do otel-demo (`go test -race -timeout 30s -count=1 ./...`, processos separados) passou em 10 de 10 execuções seguidas, de 20,9 s a 22,5 s. O teste de goroutines só reprova quando a contagem depois da sessão passa da de antes (achado B2), e `TestRecordReport` cobre o caminho de `-record` (achado B3); o fluxo de `main` com `-otlp` continua sem teste, porque pede um coletor escutando.
- **2026-12-01 — BE-F5-005: a demonstração vira o exemplo `examples/otel-demo` (decisão do owner, R9 item 3).** O binário de teste do `examples/otel` com a demonstração levou 42,8 s com `-race` (entrada de 2026-11-30), e o owner escolheu o desfecho que R9 item 3 previa.
  - **Onde se lê `examples/otel -demo`** (§1, §4.1, R9, T14), vale `examples/otel-demo`, um módulo próprio, sem opção `-demo` e sem tag de build: `./otel-demo` roda as onze sessões, e `./otel-demo -otlp 127.0.0.1:4318` as envia à stack (T14: `bin/examples/otel-demo -otlp 127.0.0.1:4318`). As cargas (`demo_<área>.go`) e o teste (`demo_test.go`) mudaram de pasta sem mudar de conteúdo, salvo o que vem abaixo. `examples/otel` voltou ao estado da BE-F5-004, com um apontador para o otel-demo nos três README.
  - **`-record` (desvio de R9 item 4).** O layout de exemplo pede `output/report.json` de um `Run` (RFC-0016 §3, §5 R5), e a demonstração tem onze sessões. Com `-record output`, o otel-demo roda só a sessão cpu-hot, sem telemetria, e grava o relatório dela; os 22 códigos são provados pelo `TestDemoCodes`, não pelo arquivo gravado. Decisão a confirmar pelo orquestrador.
  - **Tempo.** Para o binário de teste do otel-demo caber nos 30 s com `-race`, as janelas das sessões cpu-hot, cpu-logging e block foram para 1 s; a sessão alloc ficou com 2 s, porque com 1 s `cpu.gc_pressure` faltou em 1 de 6 execuções. Na sessão alloc, `cpu.gc_share` vai a 0,20: a fatia de GC mediu de 0,264 a 0,311 contra 0,25 em 10 medições com `-race`. `exampletest.RunReadme` deixou de compilar o exemplo quando nenhum bloco verificável roda o binário: o README do otel-demo só lê `output/`, e a compilação custava cerca de 7 s no binário de teste. Medido com Go 1.27.4 no WSL2: o binário de teste do otel-demo (todos os testes) levou 21,1 s, 22,1 s e 22,2 s; `TestDemoCodes` passou em 10 de 10 execuções seguidas, de 20,8 s a 23,1 s; `./otel-demo` sem `-race` levou de 15,9 s a 19,7 s, com saída 0 e os 22 códigos em 3 de 3.
  - **CI.** O otel-demo roda em `make examples` (o laço cobre todo `examples/*/go.mod`) e entrou na matriz de satélites de `.github/workflows/ci.yml`, como o `examples/otel`, para ter lint e `go mod tidy` no CI.
  - **Instabilidade conhecida.** `mem.alloc_churn` faltou em 2 das dezenas de execuções completas feitas desde o limiar de 0,05, sem causa capturada: nas medições, a fatia do site ficou entre 0,069 e 0,112 contra 0,05, e a fração retida entre 0 e 0,018 contra 0,05.

- **2026-11-30 — BE-F5-005: o `-demo` medido (R9).** Desvios do texto de R9, medidos com Go 1.27.4 e `-race`:
  - **Onze sessões, não cinco.** As receitas de R9 viram onze sessões (cpu-hot, cpu-logging, alloc, heap-churn, heap-leak, goroutine-conc, goroutine-leak, goroutine-io, block, trace, trace-sched), porque cargas da mesma área se diluem ou se cruzam na mesma janela, e `rt.sched_latency` e `conc.low_parallelism` pedem cada um o seu GOMAXPROCS.
  - **Códigos de processo.** `conc.thread_creation`, `cpu.gc_pressure` e `rt.gc_latency` não têm linha (RFC-0004 §5 R4; RFC-0016 §9 T3): o `TestDemoCodes` aceita o problema sem arquivo, e a linha marcada não é comparada.
  - **`rt.sched_latency` por função.** O local é a espera bloqueada mais longa do programa com quadro do usuário (atribuição `nearest`, confiança baixa, RFC-0008 §10.1). O teste aceita um quadro `demo*` num arquivo `demo*.go` sem comparar a linha. Sob `-race`, o código faltou em 6 de 6 execuções, mas o p99 disparou em todas (1 s a 10 s contra 10 ms): o que falhou foi o local. Um detector de sonda (`WithDetectors`) leu `Summary.TopWaits` e mostrou que o `select` de `Scope.Run`, com cerca de 2,0 s, empatava com o `wg.Wait` da carga ou passava à frente dele. Duas coisas pesavam: sob `-race`, a espera da carga começava depois; e uma goroutine já bloqueada antes do trace só conta a partir de um ponto dentro da janela (8 esperas assim somaram de 2,7 s a 6,9 s, não 16 s). A carga mantém os 64 trabalhadores em GOMAXPROCS 2 da cobaia `oversub`, divididos em 16 grupos. Cada grupo espera num `select` com um `ticker` de 100 ms na mesma linha, então cada espera recomeça dentro da janela, e a sessão ganhou 200 ms de aquecimento. As esperas dessa linha somam de 5,8 s a 11,4 s contra 2,0 s do `Run`, em 15 execuções completas com `-race`.
  - **Limiares.** `mem.churn_share` vai a 0,05 na sessão heap-churn: o denominador é o `alloc_space` da janela inteira, e as cargas de read_all e string_concat da mesma sessão diluíam a fatia do site de churn para 0,069 a 0,112 (29 medições: 14 da sessão sozinha e 15 da demonstração inteira) contra 0,10 estrito; o código faltou em 5 de 6 execuções. `conc.parallel_min_util` vai a 0,40 na sessão trace: com a carga de GC na mesma sessão, o uso dos processadores mediu de 0,285 a 0,299 sem `-race` (11 medições) e 0,268 com `-race`, contra 0,30 estrito, e o binário sem `-race` não mostrou `conc.low_parallelism` em 3 de 3 execuções com janela de 1 s e em 2 de 2 com janela de 2 s (com 0,40, 7 de 7 mostraram os 22 códigos). Os demais limiares baixados (`mem.readall_min_bytes`, `mem.concat_min_objects`, `mem.leak_min_growth_bytes`, `mem.escape_min_objects`, `conc.stuck_min_minutes`) estão no README do exemplo, com estes dois.
  - **Janela da sessão trace em 1 s.** Sob `-race`, a sessão levou 7,9 s com janela de 2 s e de 4,1 s a 4,4 s com 1 s. `rt.gc_latency` e `conc.low_parallelism` dispararam em 5 de 5 com 1 s, porque as duas regras julgam fração, não duração.
  - **Tempo (item 3).** O binário de teste com todos os testes do exemplo e a tag `demo` levou 42,8 s e não coube nos 30 s; a solução por tag de build desta entrada foi substituída pela entrada de 2026-12-01 (exemplo próprio `examples/otel-demo`).
  - **Observação.** A sessão heap-churn também mostra `mem.leak` nos sites de churn, concat e read_all; a causa não foi investigada. O teste não proíbe problema a mais, e nada foi mudado por isso.

- **2026-11-30 — BE-F5-012 criada (auditoria F0–F4).** Os três códigos de trace (`conc.low_parallelism`, `rt.gc_latency`, `rt.sched_latency`) ganham `examples/problem-*` na BE-F5-012, antes da BE-F5-011. Onde R9 diz que esses códigos "não têm exemplo", a frase vale até a BE-F5-012; o `-demo` continua usando as cobaias de `internal/testprog` (BE-F5-005), sem mudança.
- **2026-11-29 — Decisões do owner sobre os abertos de §10.** O ADR-0026 foi aceito, e os dois abertos do owner entram na F5.
  - **Evidência como métrica.** Os quatro *gauges* e os dois atributos estão em RFC-0014 §3 e R14; aqui entram o escopo (§2), os nomes do Prometheus (§4.2), o painel M3 (R3) e o T4. A implementação é a BE-F5-002, e o M3 nasce na BE-F5-007.
  - **Demonstração.** Entram a opção `-demo` (§4.1), R9 e T14. A implementação é a BE-F5-005, e o T14 é da BE-F5-008.
  - **Plano.** A F5 passa de 8 para 10 tarefas, renumeradas para que o ID siga a ordem de aparição; o owner autorizou a renumeração, que é exceção a `Arch/Plano/README.md` §8, e nenhuma tarefa da F5 tinha começado. O MS-04 passa a ser fechado pela BE-F5-011 (nota de revisão no ADR-0026).
- **2026-11-29 — Revisão do PR #82 (achados A2, M1, M2, B3) e tarefa de p99 do trace.** O M3 usa `none` para razão (M1), e a série `threshold` só sai para par com limiar (A2), o que mudou também T14. A carga de `conc.deadlock` espera em `select` com `ctx.Done()`, e a exceção de goroutine saiu de R9 regra 1. O limiar `conc.stuck_min_minutes = 0` da demonstração está registrado em RFC-0006 §10.1 (M2). Os testes passam a ser citados com o prefixo do RFC (B3). Por decisão do owner, a F5 ganhou a BE-F5-010, que investiga o p99 do trace; a publicação passou a ser a BE-F5-011, que fecha o MS-04.
- **2026-11-30 — BE-F5-003: stack local conferida com as imagens das tags fixadas.** Conferido na imagem de cada tag (`docker pull` e `docker run`), não só na documentação: (a) as cinco imagens de §4.4 existem com a tag exata; entrypoint e usuário: coletor `/otelcol-contrib`, usuário 10001; Prometheus `/bin/prometheus`, usuário nobody; Loki `/usr/bin/loki`, usuário 10001; Tempo `/tempo`, usuário 10001; Grafana `/run.sh`, usuário 472. (b) Configuração validada pelo binário da própria tag: coletor `validate` sai com 0 (contrib 0.166.0); `promtool check config` sem erro (v3.16.0); `loki -verify-config` diz "config is valid" (3.7.11); Tempo `-config.verify=true` sai com 0 (3.1.1). A flag do Prometheus `--web.enable-otlp-receiver` e `--enable-feature=exemplar-storage` aparece em `/api/v1/status/flags` com `true` e `exemplar-storage` ativo. A chave `translation_strategy` foi escrita explicitamente; o valor padrão de v3.16.0 é o mesmo, `UnderscoreEscapingWithSuffixes`. O conector `spanmetrics` de v0.166.0 aceita `histogram.unit: s` e `dimensions[].name`. (c) Chaves das fontes de dados conferidas no bundle JS de `grafana/grafana:13.3.2`: `tracesToLogsV2`, `derivedFields` (com `matcherType` `label` ou `regex` e `matcherRegex`) e `exemplarTraceIdDestinations`; o Grafana mantém as três em `jsonData` após o provisionamento. (d) `healthcheck` (R7, resolvido em parte): Prometheus tem `sh` e `wget`, e o teste `wget -q -O /dev/null http://localhost:9090/-/ready` é o usado; Grafana tem `curl`, e `curl -f http://localhost:3000/api/health` é o usado. Coletor, Loki e Tempo não têm `sh` nem cliente HTTP (`exec /bin/sh: no such file or directory`), nem comando de saúde próprio nas flags que a tag expõe; neles não há `healthcheck`. Em `compose.yaml`, Grafana depende do Prometheus com `service_healthy` e dos outros três com `service_started`, como a BE-F5-003 prevê para o serviço sem meio de conferência. O `docker compose up -d --wait` marca esses três como `Healthy` sem `healthcheck`, o que só quer dizer que estão em execução. (e) Subida conferida à mão com `-p gs-f5-003`: `/-/ready` do Prometheus 200; `/ready` do Loki 503 nos primeiros ~20 s a ~100 s (medido em WSL2 na implementação e na revisão do PR #89) e 200 depois; como o Loki não tem `healthcheck`, `up --wait` não espera por ele, e a BE-F5-008 e o README da BE-F5-009 esperam o `/ready` do Loki em laço antes de conferir a ingestão; `/ready` do Tempo 200; `/api/health` do Grafana 200; `/api/datasources` anônimo lista três fontes (`uid` `prometheus`, `loki`, `tempo`); `POST /api/datasources` anônimo sai com 403 (papel Viewer). A stack foi derrubada com `down -v`. (f) **Não conferido, fica para a BE-F5-008:** o nome do rótulo do exemplar em `exemplarTraceIdDestinations` (`trace_id`, §4.2 e T12); se o `derivedFields` com `matcherType: label` acha o `trace_id` de metadado estruturado do Loki (R4, T12); a URL do Explore (R4); e os nomes de §4.2 nos backends (T10).
- **2026-12-01 — BE-F5-013: carga de `rt.sched_latency` no `examples/otel-demo` sem os 16 grupos.** O truque de 16 grupos esperando na mesma linha do ticker (entrada de 2026-11-30) deixou de ser preciso: a carga do demo passou a ser a da cobaia `oversub` (64 goroutines de CPU em GOMAXPROCS 2), e a regra de R2 põe o local na função de usuário com mais espera pronta (RFC-0008 §5 R2, BE-F5-013). Medição: `TestDemoCodes` 6 de 6 aprovados (1 execução inicial e 5 em processos separados, com a máquina livre e load de 1,8 a 5,2), com `rt.sched_latency` em `main.demoSchedSpin` (`demo_rt.go`), que é função `demo*` de arquivo `demo*.go`, como o teste exige. As três execuções ao vivo do demo mostraram `main.demoSchedSpin` nas saídas; a leitura do local de cada `rt.sched_latency` isolado não foi feita. A linha de referência do teste não muda (o teste não confere a linha de `rt.sched_latency`).
- **2026-12-01 — Exceção de HTTP nos testes ao vivo (revisão do PR #102, M1, B1 e B2).** O wrapper `tests/live/pkg/stack/` é o único HTTP dos testes ao vivo dos dashboards (BE-F5-008), na forma do ADR-0017 §11 e do ADR-0022: o cliente HTTP dos backends da stack fica nesse pacote, e nenhum outro pacote do satélite `tests/live/` usa `net/http` para saída. A regra r6 (`checkHTTPClient`, `internal/archtest/archtest_test.go`) estreitou a exceção de `tests/live/pkg/` para `tests/live/pkg/stack/`, e a mensagem de violação cita os dois wrappers permitidos: `cmd/gopherscope/pkg/httpclient` e `tests/live/pkg/stack`. A fixture `internal/archtest/testdata/r6_live_http` e `TestLiveHTTPWrapper` continuam provando o caso: o cliente de `tests/live/pkg/stack` passa, e o de `tests/live/leak` é reprovado. ADR-0017 e ADR-0022 não mudam.
- **2026-12-02 — BE-F5-011: itens abertos ficam para depois da v1.0.0 (decisão do owner).** Na conferência de publicação da v1.0.0 (BE-F5-011, Passo 4, item 7), o owner decidiu manter abertos, com ele como dono, os itens de §10 que ainda não tinham decisão: regra de idioma da documentação de uso (README em `en-US`, `.pt-BR` e `.es-ES`), que segue sem ADR nem RFC. Nenhum deles muda a API congelada na BE-F4-008 nem o esquema do relatório; cada um vira tarefa só por decisão do owner.
