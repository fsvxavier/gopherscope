# ADR-0016 — Integração com OpenTelemetry opcional, em módulo separado, só pela API do OTel; o SDK da aplicação decide o destino

- **Status:** ✅ Aceito (owner, 2026-11-25)
- **Data:** 2026-11-23
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** pedido do owner em 2026-11-23 ("deve poder integrar com opentelemetry")
- **Referências:** ADR-0001, ADR-0002, ADR-0004, ADR-0011, ADR-0012, ADR-0017 · RFC de integração com OpenTelemetry (RFC-0014) · RFC de segurança e operação (RFC-0012) · RFC de análise (RFC-0003) · RFC de texto humanizado (RFC-0015) · DER do relatório (DER-02) · PRJ-03, PRJ-07, PRJ-09, PRJ-12
- **Nota de revisão (2026-11-25, backend de referência):** comparado com o ADR de observabilidade do projeto de origem (coletor Alloy, backends Mimir, Tempo e Loki, Grafana, k6). Daquele ADR entram aqui só as partes que cabem numa biblioteca: saída só pela API do OTel (já era o item 2), a stack aberta da Grafana como **backend de referência** para exemplo e documentação, sem acoplamento (itens 14 e 15), redação no coletor como segunda camada (item 16) e o corpo do log no texto humanizado (item 6). Coletor, backends, dashboards como código, Helm e k6 continuam decisões da aplicação que embute a biblioteca (`Arch/ADR/README.md` §3). A decisão original não muda.
- **Nota de revisão (2026-11-29, ADR-0026, vigente desde o aceite do ADR-0026 em 2026-11-29):** o ADR-0026 substitui duas frases: a desta nota sobre dashboards como código serem decisão da aplicação, e a de ADR-0016 item 14 sobre o exemplo "sem subir contêiner". A substituição vale só para `examples/dashboards`. Passam a valer dashboards do Grafana no repositório e uma stack local de referência (RFC-0017). O modo padrão de `examples/otel`, a regra de nenhum pacote Go da Grafana em módulo algum e os demais itens não mudam.

## Contexto

O owner pediu que o GopherScope possa integrar com OpenTelemetry. Quem opera um serviço Go com OTel quer três coisas: ver no seu backend de observabilidade que um diagnóstico rodou e o que ele achou; receber alerta quando aparece um problema grave; e sair de um problema do relatório para o trace da requisição que o causou.

O estado do OTel para Go foi conferido em 2026-11-23 (PRJ-12 §2 V16 a V19). O módulo `go.opentelemetry.io/otel` v1.47.0 declara traces, métricas e logs como estáveis. O sinal de **profiles** está em Alpha na especificação, o pacote Go do protocolo ainda se chama `profiles/v1development`, e o módulo v1.47.0 não tem API de profiles. Rótulos de pprof (`pprof.Do`, `pprof.SetGoroutineLabels`) aparecem nas amostras do perfil de CPU e nos perfis `goroutine` e `goroutineleak`; `heap`, `allocs`, `block`, `mutex` e `threadcreate` não carregam rótulo. A correlação entre perfil e trace já praticada em Go (`github.com/grafana/otel-profiling-go` v0.7.0) embrulha o `TracerProvider` e grava o rótulo `span_id` na goroutine.

O módulo raiz só admite a biblioteca padrão e duas dependências (PRJ-05 §3 regra 1). Importar o OTel no núcleo traria o grafo de dependências dele para todo usuário, inclusive quem não usa OTel. E o código do GopherScope não pode conhecer o backend final: quem decide o destino (Collector, Alloy, fornecedor) é o SDK que a aplicação já configurou.

## Decisão

1. **Módulo separado.** A integração vive em `integrations/otel` (pacote `otelscope`), com `go.mod` próprio. O módulo raiz não importa nenhum pacote `go.opentelemetry.io`; o teste de arquitetura falha se importar.
2. **Só a API do OTel.** `otelscope` importa `go.opentelemetry.io/otel`, `.../otel/trace`, `.../otel/metric`, `.../otel/log` e o pacote de convenções semânticas. Nunca importa o SDK nem exportador OTLP. A aplicação entrega os seus provedores por `WithTracerProvider`, `WithMeterProvider` e `WithLoggerProvider`; sem a opção, valem os provedores globais. A troca de backend é configuração do SDK e do coletor da aplicação, nunca do GopherScope.
3. **Ligação pelo gancho do núcleo.** `otelscope.Observer(opts...)` devolve a função que o núcleo recebe em `gopherscope.WithObserver` (RFC-0012 §8). O núcleo publica os eventos de sessão e o `Report` pronto; quem os traduz em telemetria é o módulo de integração (RFC-0014 §3).
4. **Traces.** Um span `gopherscope.session` por sessão, com um span filho por passo de coleta e um para a análise. Quando a sessão nasce de uma requisição com contexto de trace, o span da sessão leva um *link* para ele, porque a sessão roda fora do contexto da requisição (RFC-0009 §5 R2). Atributos: `gopherscope.session.id`, `gopherscope.recipe`, `gopherscope.trigger`, `gopherscope.findings.count`, `gopherscope.max_severity`.
5. **Métricas.** `gopherscope.sessions` (contador; atributos `gopherscope.recipe`, `gopherscope.session.state`, `gopherscope.trigger`), `gopherscope.session.duration` (histograma, em segundos) e `gopherscope.findings` (contador; atributos `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence`). Função, arquivo, linha e identificador de sessão **nunca** são atributo de métrica, para a cardinalidade ficar limitada ao catálogo de PRJ-04.
6. **Logs.** Um registro de log do OTel por problema, com nome de evento `gopherscope.finding`, severidade mapeada da severidade do problema, e os atributos `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence`, `gopherscope.session.id`, `code.function.name`, `code.file.path` e `code.line.number`. O registro é emitido com o contexto do span da sessão, e assim chega correlacionado ao trace. O corpo do registro é o título humanizado do problema em `en-US`, gerado pelo catálogo determinístico (RFC-0015 §4.1, RFC-0014 §5 R7), para quem lê o log entender o problema sem abrir o relatório.
7. **Correlação entre perfil e trace por rótulos de pprof.** `otelscope.NewTracerProvider(tp, opts...)` embrulha o `TracerProvider` da aplicação e, no início de cada span selecionado, grava na goroutine os rótulos `trace_id` e `span_id`, restaurando os anteriores no fim. O padrão rotula só o span raiz local de cada requisição. É opcional e separado do item 3: quem não chama, não paga.
8. **O núcleo lê os rótulos sem conhecer o OTel.** A análise aceita uma lista de chaves de rótulo de correlação (`WithExemplarLabels`, padrão `trace_id` e `span_id`). Para cada problema de CPU ou de goroutine, o relatório lista os identificadores que mais contribuíram, em `Finding.exemplars` (DER-02 §3). Como o rótulo é só texto no perfil, a correlação também funciona com outra biblioteca que grave as mesmas chaves, e no CLI.
9. **Limite dito no relatório.** Problemas vindos de `heap`, `allocs`, `block`, `mutex` e `threadcreate` não têm exemplares, porque esses perfis não carregam rótulo. O relatório diz isso em vez de mostrar lista vazia.
10. **Sinal de profiles do OTel não é adotado agora.** O perfil bruto continua no formato pprof, para download. Exportar perfis por OTLP fica para quando o sinal for estável e houver API no módulo Go do OTel (gatilho abaixo).
11. **Privacidade.** A telemetria segue as regras do relatório (PRJ-07 §3): nenhum argumento de função, linha de comando ou variável de ambiente; valor de rótulo sensível mascarado (RFC-0012 §5 R5); caminho de arquivo relativo ao módulo.
12. **Telemetria nunca derruba a sessão.** Erro ou pânico ao emitir é recuperado e registrado no `slog` do `Scope`; a sessão e o relatório seguem. O observador roda fora da janela de coleta, para não entrar no perfil.
13. **Catálogo fechado.** Nomes de span, de métrica, de evento e de atributo ficam no catálogo de RFC-0014 §3, e um teste falha se o módulo emitir algo fora dele.
14. **Backend de referência, sem acoplamento.** O exemplo `examples/otel/` e a documentação de uso mostram o caminho até a stack aberta da Grafana, porque é a que reúne os três sinais e o salto entre eles: SDK da aplicação → OTLP → coletor (Grafana Alloy ou OpenTelemetry Collector) → Tempo (spans da sessão), Mimir ou Prometheus (métricas `gopherscope.*`) e Loki (registros `gopherscope.finding`, com `trace_id` como metadado), consultados no Grafana. Nenhum pacote Go da Grafana entra em módulo algum do repositório, e qualquer backend que receba OTLP serve; o exemplo do repositório continua usando exportador de saída padrão (BE-F3-010), sem subir contêiner.
15. **Versões do backend de referência não são fixadas aqui.** Quem montar a stack confere a versão na fonte oficial de cada componente e registra a escolha e a data; nenhuma imagem com a tag `latest` em exemplo do repositório. O nome com que cada backend grava as métricas (pontos trocados por sublinhado, sufixo `_total` nos contadores) depende do backend e da versão `[não verificado: conversão de nomes OTLP → Prometheus no Mimir na versão adotada]`; a documentação mostra a consulta só depois de conferida.
16. **Redação no coletor é segunda camada, não a primeira.** A biblioteca já não emite argumento, linha de comando, variável de ambiente nem rótulo sensível sem máscara (item 11). Recomendar ao usuário um processador de redação no coletor é defesa adicional; o GopherScope nunca conta com ele para cumprir PRJ-07.

## Estrutura de pastas

O módulo de integração (§1, §2) e os pontos do núcleo que ele usa (§3, §8):

```
gopherscope/
├── go.mod                         # módulo raiz: nenhum pacote go.opentelemetry.io (§1)
├── options.go                     # WithObserver (§3), WithExemplarLabels (§8)
├── analysis/                      # lê os rótulos trace_id e span_id das amostras (§8)
├── report/                        # Finding.exemplars (DER-02 §3)
└── integrations/
    └── otel/                      # pacote otelscope, módulo Go separado
        ├── go.mod                 # só a API do OTel, sem SDK e sem exportador (§2)
        ├── observer.go            # Observer(opts ...Option) func(gopherscope.Event) (§3)
        ├── traces.go              # span da sessão e dos passos (§4)
        ├── metrics.go             # contadores e histograma (§5)
        ├── logs.go                # um registro por problema (§6)
        ├── labels.go              # NewTracerProvider: rótulos trace_id e span_id (§7)
        ├── catalog.go             # nomes permitidos (§13)
        └── otelscopetest/         # provedores em memória para os testes do usuário
```

A configuração do coletor e do backend não vive neste repositório: é da aplicação que importa a biblioteca.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| OpenTelemetry dentro do módulo raiz | Traz o grafo de dependências do OTel para todo usuário, inclusive quem não usa; quebra a regra 1 de PRJ-05 §3. |
| Exportador OTLP próprio, importando o SDK | Duplica a configuração de destino que a aplicação já tem e amarra a biblioteca a uma versão do SDK. |
| Cliente Prometheus direto para métricas | Deixa métricas presas a um fornecedor e não entrega spans nem logs; o owner pediu OpenTelemetry. |
| Só `slog` com a ponte `otelslog` | Entrega os registros de log, mas não as métricas nem os spans; continua possível para quem só quer isso, porque o núcleo já registra por `slog`. |
| Exportar os perfis pelo sinal de profiles do OTel já | Sinal em Alpha, protocolo `v1development`, sem API no módulo Go; mudaria de forma incompatível antes de estabilizar. |
| Acoplar a integração à stack da Grafana (Alloy, Mimir, Tempo, Loki) | A biblioteca não escolhe o backend da aplicação; o que se aproveita é a stack como referência de documentação (item 14). |
| Entregar dashboards e regras de alerta do Grafana como código, no repositório | Arquivos de um backend específico para versionar e testar a cada versão dele; fica em `Arch/Plano/extras.md` até o owner pedir. |
| Teste de carga com k6 para medir o custo da integração | O custo é medido por benchmark e pelo teste de custo de PRJ-09 §2, dentro do `go test`, sem serviço externo. |
| Depender de `github.com/grafana/otel-profiling-go` para os rótulos | Traz a semântica de um fornecedor (atributo `pyroscope.profile.id`); o que se aproveita é a técnica, e a chave `span_id` é compatível. |

## Consequências

- **Positivas:** os achados chegam ao backend que a aplicação já usa, correlacionados ao trace da sessão; alerta por métrica com cardinalidade limitada; do problema de CPU a pessoa chega ao trace da requisição; o núcleo continua sem dependência nova; a troca de backend não toca o GopherScope.
- **Negativas / custos:** mais um módulo para versionar e testar; a correlação por rótulo custa uma troca de rótulos por span selecionado, a medir (PRJ-09 §2); só CPU e goroutines ganham exemplares; a versão da API do OTel do módulo precisa acompanhar a da aplicação.
- **Neutras:** quem não usa OTel não vê diferença; quem usa Pyroscope ou outro profiler contínuo que grave `span_id` ganha a correlação sem usar `otelscope.NewTracerProvider`; quem já opera a stack da Grafana ou outra stack OTLP não muda nada nela para receber os sinais (item 14).
- **Impacto em outros documentos:** RFC-0014 publica o contrato, o catálogo e os testes; RFC-0012 §8 passa a definir o tipo `Event`; RFC-0003 ganha a leitura de rótulos de correlação; DER-02 §3 ganha `exemplars`; PRJ-03 ganha os requisitos FR-080 a FR-084; PRJ-05 §3 ganha `integrations/otel` e a regra de dependência; a F3 do Plano ganha duas tarefas.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — o módulo é o único ponto de contato com o OTel; removê-lo não toca o núcleo.
- **Gatilhos:** (a) o sinal de profiles do OTel ficar estável e ganhar API no módulo Go: novo ADR para exportar perfis por OTLP; (b) mudança incompatível na API de logs do OTel para Go; (c) custo medido da correlação por rótulo acima do orçamento de PRJ-09.
