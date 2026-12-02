# dashboards

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Esta pasta sobe uma stack local (OpenTelemetry Collector, Prometheus, Loki, Tempo e Grafana) que recebe a telemetria dos exemplos e a
mostra em seis dashboards. A stack também liga um achado ao seu trace e ao seu registro de log (RFC-0017).

## Uso somente local

Esta stack é de uso somente local. Todas as portas estão vinculadas a `127.0.0.1`, não há credencial, e o Grafana deixa usuários anônimos
verem os dashboards. Não publique estas portas, e não use este arquivo como está em um servidor compartilhado.

## Subir a stack

Rode estes comandos a partir da raiz do repositório. Eles precisam do Docker com o plugin Compose.

```sh
docker compose -f examples/dashboards/compose.yaml up -d --wait
until curl -fsS http://127.0.0.1:3100/ready >/dev/null 2>&1; do sleep 2; done
```

`--wait` não espera pelo Loki, porque o Loki não tem `healthcheck`. No WSL2, o Loki responde `/ready` só depois de 20 a 100 segundos
(medido na BE-F5-003), então o laço espera por ele antes de você enviar a telemetria. Use Ctrl-C para parar o laço.

O Grafana fica em http://127.0.0.1:3000, e os dashboards estão na pasta GopherScope.

Para parar a stack e remover os volumes:

```sh
docker compose -f examples/dashboards/compose.yaml down -v
```

## Enviar telemetria

Compile os binários dos exemplos a partir da raiz do repositório. Eles vão para `bin/examples/`:

```sh
make examples
```

Envie a demonstração de `examples/otel-demo`, que roda os 22 códigos de achado, para o coletor:

<!-- verify expect="" -->
```sh
bin/examples/otel-demo -otlp 127.0.0.1:4318
```

O exemplo `examples/otel` envia uma sessão única de CPU com a mesma flag `-otlp`. Os dois comandos rodam contra a stack acima.

## Teste ao vivo (para quem mantém)

Esta seção é do teste ao vivo do repositório, não para usar a stack. `make live-dashboards` compila os programas de teste, sobe uma stack
separada com o projeto Compose `gs-f5-008-live`, mantém um feed sintético rodando, roda os testes
contra os backends e remove a stack. Precisa do Docker e de `make examples`. Sem Docker, os testes pulam com o motivo; com
`LIVE_REQUIRED=1`, o alvo falha.

A stack do teste publica as mesmas portas fixas da stack que você subiu à mão, então pare essa stack antes, com o comando `docker compose -f examples/dashboards/compose.yaml down -v` de *Subir a stack*. Se ela ainda estiver de pé, o alvo falha com `Bind for 127.0.0.1:9090 failed: port is already allocated`.

<!-- verify expect="" -->
```sh
make live-dashboards
```

Ctrl-C e SIGTERM passam pelo trap do alvo do `make`, que para o feed e remove a stack. Só um kill -9 deixa a stack no host. Nesse caso, remova-a
com:

```sh
docker compose -p gs-f5-008-live -f examples/dashboards/compose.yaml down -v
```

## Importar em outro Grafana

1. Importe os seis arquivos JSON da pasta `dashboards/` pela tela de importação do seu Grafana.
2. Cada dashboard lê três fontes de dados pelas variáveis `DS_PROMETHEUS`, `DS_LOKI` e `DS_TEMPO`. Depois da importação, escolha nessas
   variáveis as suas fontes Prometheus, Loki e Tempo.
3. Configure a ligação entre os sinais nas fontes de dados. Ela não está no JSON do dashboard, então a importação não a leva. O bloco
   abaixo mostra as chaves do provisionamento desta stack (`grafana/provisioning/datasources/datasources.yaml`). Troque os UIDs pelos
   UIDs das suas fontes. No arquivo de provisionamento, o valor de `url` está escrito `$${__value.raw}`, porque `$$` é o escape do `$`
   nesses arquivos.

```yaml
datasources:
  - name: Prometheus
    type: prometheus
    jsonData:
      exemplarTraceIdDestinations:
        - datasourceUid: tempo
          name: trace_id
  - name: Loki
    type: loki
    jsonData:
      derivedFields:
        - datasourceUid: tempo
          matcherType: label
          matcherRegex: trace_id
          name: trace_id
          url: '$${__value.raw}'
  - name: Tempo
    type: tempo
    jsonData:
      tracesToLogsV2:
        datasourceUid: loki
        filterByTraceID: true
        filterBySpanID: false
```

## Do achado ao trace

- Prometheus: o contador `gopherscope_findings_total` carrega um exemplar com o `trace_id` da requisição que produziu o achado. A chave
  `exemplarTraceIdDestinations` da fonte Prometheus transforma esse valor em um link para o Tempo.
- Loki: o registro de log do achado carrega `gopherscope_finding_exemplar_trace_id` e `trace_id` como metadados estruturados. A chave
  `derivedFields` da fonte Loki casa o rótulo `trace_id` e o liga ao Tempo.
- Tempo: a chave `tracesToLogsV2` da fonte Tempo liga um trace aos logs com o mesmo ID de trace.

O teste ao vivo da BE-F5-008 confere os nomes da tabela abaixo, mas não confirma a correspondência por rótulo do `derivedFields`. Antes de
contar com o salto do registro de log para o trace no seu Grafana, abra um achado e confirme que o link abre o trace.

## Nomes por backend

São os nomes que os backends mostram. Foram conferidos contra a saída deles pelos testes ao vivo T9 a T14 em 2026-12-01 (RFC-0017 §4.2 e
§10.1).

| Backend | Nome | O que é |
|---|---|---|
| Prometheus | `gopherscope_sessions_total` | contador de sessões |
| Prometheus | `gopherscope_session_duration_seconds_bucket`, `_sum`, `_count` | histograma da duração da sessão |
| Prometheus | `gopherscope_findings_total` | contador de achados, com o rótulo `gopherscope_finding_code` |
| Prometheus | `gopherscope_denied_total` | contador de requisições recusadas, com o rótulo `gopherscope_denied_reason` |
| Prometheus | `gopherscope_finding_evidence_duration_seconds`, `_size_bytes`, `_count`, `_ratio` | evidência de cada achado, com os rótulos `gopherscope_evidence_metric` e `gopherscope_evidence_role` |
| Prometheus | `traces_span_metrics_duration_seconds_bucket`, `traces_span_metrics_calls_total` | métricas de span do coletor, com o rótulo `span_name` |
| Prometheus | `job` | o `service.name` do recurso; `unknown_service:otel` para `examples/otel` e `otel-demo` para a demonstração |
| Loki | `service_name` | rótulo de índice com o nome do serviço |
| Loki | `gopherscope_finding_code`, `gopherscope_session_id`, `trace_id`, `span_id`, `gopherscope_finding_exemplar_trace_id` | metadados estruturados dos registros de log |
| Tempo | `{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }` | consulta TraceQL do span de coleta com uma etapa pulada |

## Limites

- A stack é local. As portas são fixas (3000, 3100, 3200, 4317, 4318 e 9090), então duas stacks no mesmo host colidem, e `make live-dashboards` colide com a stack que você subiu à mão.
- No WSL2, o Loki leva de 20 a 100 segundos para ficar pronto, e `up --wait` não espera por ele.
- O coletor exporta as métricas de span a cada 15 segundos, e não a cada 60 (o padrão do conector). Os painéis de taxa precisam de duas
  amostras na janela, e com exportação de 60 segundos a janela quase nunca tinha duas.
- As métricas de span vêm do coletor, e não da aplicação.
- A stack não tem TLS nem autenticação.
- Os títulos dos painéis ficam em inglês nos três README.
