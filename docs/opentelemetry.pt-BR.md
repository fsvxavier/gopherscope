# Integração com OpenTelemetry

[English](opentelemetry.md) · [Português (Brasil)](opentelemetry.pt-BR.md) · [Español](opentelemetry.es-ES.md)

O módulo `integrations/otel` (pacote `otelscope`) liga o GopherScope ao OpenTelemetry em duas partes (ADR-0016, RFC-0014):

- **Observador (parte A):** `otelscope.Observer` recebe os eventos de cada sessão e os traduz em um span da sessão, um span por passo
  (coleta e análise), os contadores e histogramas do catálogo, e um registro de log por problema.
- **Rótulos de pprof (parte B):** `otelscope.NewTracerProvider` escreve `trace_id` e `span_id` de um span de requisição como rótulos
  de pprof nas goroutines que rodam sob ele. A análise lê esses rótulos e aponta, em cada problema, o trace da requisição que o causou
  (exemplares).

O módulo usa só a API do OpenTelemetry. O SDK e os exportadores ficam na aplicação, não no módulo: o exemplo
[`examples/otel`](../examples/otel/README.pt-BR.md) é quem os monta.

## Instalação

```bash
go get github.com/fsvxavier/gopherscope/integrations/otel
```

O módulo tem `go.mod` próprio. A versão do escopo de instrumentação é `otelscope.ScopeVersion` (`1.0.0` na linha v1.0.0), e o nome do escopo
é `github.com/fsvxavier/gopherscope/integrations/otel`.

## Montagem em três passos

1. Crie os provedores do SDK (traces, métricas e logs) com os seus exportadores.
2. Envolva o provedor de traces com `otelscope.NewTracerProvider`, para que os spans de requisição rotulem as goroutines.
3. Passe o observador ao `Scope` com `gopherscope.WithObserver`.

O trecho abaixo é o de `examples/otel/main.go` (`TestDocsMatchExamples` confere que ele continua no arquivo):

<!-- example: otel -->
```go
	s, err := gopherscope.New(
		gopherscope.WithLang(lang),
		gopherscope.WithObserver(otelscope.Observer(
			otelscope.WithTracerProvider(tel.tp), otelscope.WithMeterProvider(tel.mp), otelscope.WithLoggerProvider(tel.lp))),
	)
	ctx, span := otelscope.NewTracerProvider(tel.tp).Tracer("example").Start(context.Background(), "GET /spin")
```

Rodar o exemplo, na raiz do repositório:

```bash
make examples
bin/examples/otel
```

A saída mostra o relatório e a telemetria que o SDK exporta para a saída padrão (`-lang` escolhe o idioma do texto, `en-US` por padrão).

## Opções

Todas conferidas com `go doc` do pacote `otelscope`. Sem opção nenhuma, `otelscope.Observer()` usa os provedores globais da API do
OpenTelemetry (os que `otel.SetTracerProvider` e os irmãos definem).

| Opção | Vale para | O que faz |
|---|---|---|
| `WithTracerProvider(tp)`, `WithMeterProvider(mp)`, `WithLoggerProvider(lp)` | `Observer` | usa o provedor dado no lugar do global |
| `WithoutTraces()`, `WithoutMetrics()`, `WithoutLogs()` | `Observer` | desliga o sinal; os outros continuam ligados |
| `WithMinSeverity(s)` | `Observer` | menor severidade que vira registro de log (padrão `info`, todos); não muda os contadores |
| `WithAllSpans()` | `NewTracerProvider` | rotula todo span amostrado, e não só a raiz local do trace |

## Catálogo de nomes

Os nomes que o módulo emite estão fixos em `integrations/otel/catalog.go`. A rubrica T7 de RFC-0014 §9 confere que todo nome emitido está na
tabela de §3, que esta seção copia:

| Sinal | Nome | Unidade | Atributos |
|---|---|---|---|
| span | `gopherscope.session` | interno | `gopherscope.session.id`, `gopherscope.recipe`, `gopherscope.trigger`, `gopherscope.session.state`, `gopherscope.findings.count`, `gopherscope.max_severity` |
| span | `gopherscope.collect` | interno | `gopherscope.profile.kind`, `gopherscope.step.skipped` |
| span | `gopherscope.analyze` | interno | `gopherscope.step.skipped`, quando o passo é pulado |
| contador | `gopherscope.sessions` | `{session}` | `gopherscope.recipe`, `gopherscope.session.state`, `gopherscope.trigger` |
| histograma | `gopherscope.session.duration` | `s` | `gopherscope.recipe`, `gopherscope.session.state` |
| contador | `gopherscope.findings` | `{finding}` | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence` |
| contador | `gopherscope.denied` | `{request}` | `gopherscope.denied.reason` |
| medidor | `gopherscope.finding.evidence.duration` | `s` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| medidor | `gopherscope.finding.evidence.size` | `By` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| medidor | `gopherscope.finding.evidence.count` | `{item}` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| medidor | `gopherscope.finding.evidence.ratio` | `1` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| log | `gopherscope.finding` | evento | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence`, `gopherscope.session.id`, `gopherscope.finding.profile`, `gopherscope.finding.attribution`, `code.function.name`, `code.file.path`, `code.line.number`, `gopherscope.finding.exemplar.trace_id` (só quando o primeiro exemplar é `trace_id`) |

A linha de log também tem `gopherscope.finding.exemplar.trace_id`, que a RFC-0017 §5 R6 acrescenta: é escrito só quando o primeiro exemplar do problema tem rótulo `trace_id`, e nunca é atributo de métrica.

Os quatro medidores de evidência (`gopherscope.finding.evidence.*`, um por unidade de DER-01 §1 item 3) registram, no fim da sessão, o valor da evidência de cada problema e, quando o detector o define, o seu limiar. Cada ponto leva `gopherscope.finding.code`, `gopherscope.evidence.metric` e `gopherscope.evidence.role` (`value` ou `threshold`). Os pares (código, métrica) são uma lista fechada em `integrations/otel/evidence_names.go`, escrita à mão e conferida por teste em `internal/archtest` contra os detectores; par fora da lista não grava nada, e o mesmo vale para unidade diferente da lista. Cada par dá um valor por sessão, do primeiro problema na ordem do relatório. Duração sai em segundos: nanossegundos divididos por 10⁹, sem arredondar.

RFC-0014 §3 lista `gopherscope.detectors.count` no span de análise, mas o módulo não o emite: o evento não traz a contagem de detectores
(RFC-0014 §4.1), e o módulo não a inventa (`integrations/otel/traces.go`). Esta é uma diferença registrada, não um nome faltando no catálogo.

Os atributos `code.*` seguem as convenções semânticas do OpenTelemetry (versão 1.47.0 do módulo de semântica, PRJ-12 V20). O módulo
escreve as chaves como texto, sem importar o pacote de semântica.

## Quando cada sinal dispara

- Abertura da sessão: abre o span `gopherscope.session`.
- Fim de cada passo: um span filho `gopherscope.collect` ou `gopherscope.analyze`, com início e fim.
- Fim da sessão: fecha o span, soma `gopherscope.sessions` e registra `gopherscope.session.duration`; soma `gopherscope.findings` um por
- Fim da sessão com relatório: registra os medidores de evidência, um ponto por par da lista fechada (ver acima).
  problema e emite um `gopherscope.finding` por problema.
- Requisição negada pela autorização: soma `gopherscope.denied` com o motivo.

## Ligação do achado ao trace

O contador `gopherscope.findings` aponta cada problema para um trace quando há um trace para apontar. O módulo escolhe o contexto de cada soma nesta ordem (RFC-0017 §5 R5):

1. o trace da requisição, quando o primeiro exemplar do problema tem rótulo `trace_id` e o valor é um identificador de trace válido (32 dígitos hexadecimais, não todos zero); um valor que não se lê passa para a regra seguinte, sem erro;
2. o span da sessão, quando está amostrado;
3. o contexto de base, sem exemplar.

O contador de sessões e a duração da sessão usam só as regras 2 e 3. O SDK guarda exemplar só de contexto amostrado, que é o filtro padrão de exemplares. O exemplar leva o `trace_id` e não leva `span_id`, porque o módulo não tem o span da requisição. A aplicação pode configurar outro filtro de exemplares no SDK; o módulo não o altera.

Os dashboards que leem essas ligações, e a stack local que os roda, estão em [`examples/dashboards`](../examples/dashboards/README.pt-BR.md).

## O que não é feito

- Exportação de perfis pelo sinal de profiles do OpenTelemetry. O sinal está em alfa (PRJ-12 V16) e depende do gatilho do ADR-0016; os
  perfis continuam saindo pela rota `profiles/{kind}`.
- Configuração do SDK, exportador, coletor e backend: são da aplicação.
- Propagação de contexto de trace nas requisições da aplicação: a integração só rotula as goroutines do span que a aplicação abriu.
- Os registros `slog` do núcleo (RFC-0012 §8) continuam como estão.
