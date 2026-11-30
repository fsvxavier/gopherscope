# ADR-0026 — Dashboards do Grafana importáveis e uma stack local de referência em `examples/dashboards`, provados por teste estático e ao vivo

- **Status:** ✅ Aceito (owner, 2026-11-29)
- **Data:** 2026-11-29
- **Nota de revisão (2026-11-29, decisão do owner no aceite):** dois pontos que este ADR deixava para o owner entram na F5, por decisão dele no mesmo dia do aceite. O valor da evidência vira métrica, com quatro *gauges* e lista fechada de nomes (RFC-0014 §5 R14). Na tabela de "Alternativas", a linha "Valor da evidência como métrica" deixa de valer. O `examples/otel` ganha o modo `-demo`, que dispara os 22 códigos com carga real (RFC-0017 §5 R9). A F5 passa a ter onze tarefas (BE-F5-001 a BE-F5-011), com a BE-F5-010 de investigação do p99 do trace pedida pelo owner na revisão do PR #82, renumeradas para seguir a ordem de aparição. Onde este ADR diz "BE-F5-001 a BE-F5-008" e "a BE-F5-008 fecha o MS-04", leia "BE-F5-001 a BE-F5-011" e "a BE-F5-011 fecha o MS-04". O MS-04 continua sendo a v1.0.0 (item 10), e os demais itens não mudam.
- **Decisores:** Owner (Fabricio) · papel de análise (construtor do acervo)
- **Origem:** pedido do owner em 2026-11-29: dashboards do Grafana importáveis em `examples/dashboards`, para usar com a integração OpenTelemetry, cobrindo todos os problemas analisados, com stack local, teste ao vivo e teste estático, numa fase F5 antes da v1.0.0
- **Referências:** ADR-0016, ADR-0020, ADR-0022, ADR-0019, ADR-0002, ADR-0017 · RFC de dashboards e stack local (RFC-0017) · RFC de integração com OpenTelemetry (RFC-0014) · RFC de exemplos de uso (RFC-0016) · RFC de texto humanizado (RFC-0015) · PRJ-04, PRJ-07, PRJ-08

## Contexto

O módulo `integrations/otel` já emite um span por sessão, quatro métricas e um registro de log por problema (RFC-0014 §3). Quem adota a integração ainda precisa montar os painéis sozinho: descobrir como o backend grava os nomes (pontos viram sublinhado, contadores ganham `_total`), que consulta separa os 22 códigos de PRJ-04 §3 e como sair de um problema para o trace. O owner pediu que o repositório entregue esses painéis prontos e uma stack local para vê-los funcionando.

Três ADRs aceitos dizem o contrário em pontos precisos:

- ADR-0016, nota de revisão de 2026-11-25 e item 14: dashboards como código são decisão da aplicação, e o exemplo `examples/otel` usa exportador de saída padrão, "sem subir contêiner".
- ADR-0020, itens 2 a 4: todo `examples/<nome>/` é módulo Go, com `main.go`, `example_test.go` e `output/` gerado.
- ADR-0022, item 1: container em teste ao vivo só para banco SQL e servidor HTTP lento. Item 6: as bibliotecas são `testcontainers-go` e o módulo `postgres`.

Fatos conferidos em 2026-11-29 que limitam o desenho (RFC-0017 §1):

- No SDK de métricas do OTel para Go v1.47.0, o filtro padrão de exemplares é `exemplar.TraceBasedFilter`, que só guarda a medida feita com contexto de span amostrado (`sdk/metric/config.go`, `exemplar/filter.go`).
- O `integrations/otel` mede com o contexto de base (`metrics.go`, `countSessionEnd`). Por isso nenhuma métrica `gopherscope.*` sai com exemplar hoje.
- Os identificadores de `Finding.exemplars` (RFC-0014 §5 R10) não saem em sinal nenhum.

## Decisão

1. **Dashboards como código, no repositório.** O repositório entrega dashboards do Grafana em `examples/dashboards/dashboards/*.json`. São um painel de visão geral e um por área de PRJ-04 §3: `cpu`, `mem`, `conc`, `io` e `rt`. Cada área tem um painel de métrica e um de log por código de problema, e cada achado tem link para o log no Loki e para o trace no Tempo (RFC-0017 §3, §5 R1 a R4). **Substitui** a frase "dashboards como código continuam decisões da aplicação" da nota de revisão de ADR-0016. A aplicação continua livre para não usar os dashboards.
2. **Importáveis em qualquer Grafana.** Toda fonte de dados de painel e de consulta é uma variável de *template* do tipo fonte de dados: `${DS_PROMETHEUS}`, `${DS_LOKI}` ou `${DS_TEMPO}`. Nenhum JSON fixa o `uid` de uma fonte de dados. O mesmo arquivo serve ao provisionamento da stack local e à importação manual (RFC-0017 §5 R1).
3. **Stack local de referência.** `examples/dashboards/compose.yaml` sobe cinco serviços: o OpenTelemetry Collector (distribuição contrib), o Prometheus (receptor OTLP e armazenamento de exemplares), o Loki (OTLP nativo), o Tempo (binário único) e o Grafana. O Grafana provisiona automaticamente as três fontes de dados e os dashboards. O exemplo `examples/otel` ganha um modo que envia OTLP a essa stack. **Substitui** a frase "sem subir contêiner" de ADR-0016 item 14, só para `examples/dashboards`. O modo padrão de `examples/otel` continua com o exportador de saída padrão, e nenhum pacote Go da Grafana entra em módulo algum (ADR-0016 item 14, mantido).
4. **Versões fixadas, nunca `latest`.** Cada imagem tem tag de versão exata, conferida na fonte oficial com data (ADR-0016 item 15). A tabela é a de RFC-0017 §4.4, e o teste estático falha com tag `latest` ou sem tag.
5. **Correlação do achado com o trace pela integração.** O `integrations/otel` passa a medir `gopherscope.findings` com um contexto que carrega o trace. Quando o problema tem exemplar `trace_id` de rótulo de pprof, é o trace da requisição; quando não tem, é o span da sessão. O registro de log do problema ganha o atributo `gopherscope.finding.exemplar.trace_id`. A mudança é de comportamento e de catálogo, sem símbolo exportado novo, e entra por revisão registrada em RFC-0014 §10.1 (RFC-0017 §5 R5, R6). A cardinalidade de métrica não muda: o identificador do trace vai no exemplar e no log, nunca em atributo de métrica (ADR-0016 item 5).
6. **`examples/dashboards` não é módulo Go.** A pasta é exemplo de configuração: JSON, YAML e três README (`README.md`, `README.pt-BR.md`, `README.es-ES.md`). Não tem `go.mod`, `main.go`, `example_test.go` nem `output/`. **Substitui** ADR-0020 itens 2, 3 e 4 só para esta pasta; o item 1 (pasta e nome) e o item 5 (comandos do README executados) continuam valendo. Quem executa os comandos é o teste ao vivo. O teste de layout de `tools/examples` só olha pastas com `go.mod`, então não muda.
7. **Teste estático no módulo raiz.** `tools/dashboards` (só biblioteca padrão) confere cada JSON contra o catálogo:
   - todo nome de métrica, rótulo e atributo citado existe em `integrations/otel/catalog.go`, lido por `go/ast`, ou na tabela de nomes derivados de RFC-0017 §4.2;
   - os códigos de `report/catalog/en-US.json` estão todos cobertos;
   - as fontes de dados são só as três variáveis.

   O teste falha se o catálogo ganhar um código sem painel (RFC-0017 §9 T1 a T8).
8. **Teste ao vivo da stack.** Com a tag `live`, no satélite `tests/live`, um teste sobe `examples/dashboards/compose.yaml` com o módulo `compose` do `testcontainers-go`. Ele emite telemetria de sessões sintéticas com os 22 códigos pelo `otelscope.Observer` real e exportadores OTLP do SDK, e consulta cada alvo de cada painel pela API do Grafana. Painel sem dado reprova (RFC-0017 §9 T9 a T13). **Amplia** ADR-0022: o item 1 ganha a stack de observabilidade no escopo do container, e o item 6 ganha `github.com/testcontainers/testcontainers-go/modules/compose` na mesma versão do `testcontainers-go`. Os demais itens de ADR-0022 valem: o pulo sem Docker com motivo, `LIVE_REQUIRED` e `-timeout 30s` contado a partir de `m.Run`.
9. **Só local, sem credencial real.** Toda porta publicada escuta em `127.0.0.1`. O Grafana roda com acesso anônimo de papel `Viewer` só nesta stack. Nenhum arquivo traz senha, token ou chave; a stack não exige nenhum. O README diz que a configuração não serve para produção (RFC-0017 §7).
10. **v1.0.0 depois da F5.** A F5 entra antes da v1.0.0. O marco MS-04 continua sendo a v1.0.0, e quem o fecha passa a ser a última tarefa da F5. A BE-F4-008 deixa de publicar e só congela a API (`Arch/Plano/Backend/roadmap.md` §5). Com isso, o texto de ADR-0019 item 4 ("a partir de MS-04 (v1.0.0)") continua verdadeiro e não precisa de ADR novo.

## Estrutura de pastas

A árvore mostra os itens 1, 3, 6, 7 e 8.

```
gopherscope/
├── examples/dashboards/                 # exemplo de configuração, sem go.mod (§6)
│   ├── README.md · README.pt-BR.md · README.es-ES.md
│   ├── compose.yaml                     # collector, prometheus, loki, tempo, grafana (§3)
│   ├── collector/config.yaml            # OTLP → Prometheus, Loki, Tempo; spanmetrics
│   ├── prometheus/prometheus.yaml       # otlp.translation_strategy explícita
│   ├── loki/loki.yaml
│   ├── tempo/tempo.yaml
│   ├── grafana/provisioning/datasources/datasources.yaml
│   ├── grafana/provisioning/dashboards/dashboards.yaml
│   └── dashboards/                      # gopherscope-overview.json e um por área (§1)
├── tools/dashboards/                    # teste estático, módulo raiz, só biblioteca padrão (§7)
├── tests/live/dashboards/               # teste ao vivo, tag live (§8)
├── integrations/otel/                   # exemplar e atributo de log novos (§5)
└── examples/otel/                       # modo OTLP para a stack (§3)
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Só documentar as consultas, sem JSON, como ADR-0016 previa | O owner pediu dashboards importáveis; consulta em texto não prova que o painel recebe dado e envelhece sem teste. |
| Grafana Alloy como coletor | O pedido do owner fixou o OpenTelemetry Collector. Alloy segue como opção da aplicação (ADR-0016 item 14). |
| Mimir no lugar do Prometheus | Exige armazenamento de objeto e mais serviços; o Prometheus recebe OTLP e guarda exemplares num binário só, que basta para uma stack de exemplo. |
| JSON exportado com `__inputs` e `${DS_*}` só para importação | O provisionamento do Grafana não resolve `__inputs`; um arquivo para importar e outro para provisionar divergiriam. A variável do tipo fonte de dados serve aos dois. |
| Atributo de área (`gopherscope.finding.area`) nas métricas | A área é o prefixo do código (PRJ-04 §3), e a consulta a deriva com `label_replace` ou expressão regular. Atributo novo duplicaria informação do catálogo. |
| Valor da evidência como métrica | Muda o catálogo e a cardinalidade, e não foi pedido. Fica em RFC-0017 §10 para o owner decidir. |
| Teste ao vivo com containers soltos (`testcontainers.Run` por serviço) | Duplicaria a configuração do `compose.yaml`, e o teste deixaria de provar o arquivo que o usuário roda. |
| MS-04 deixar de ser v1.0.0 e um marco novo ser a v1.0.0 | Tornaria falso o texto de ADR-0019 item 4 e de PRJ-08 ("a partir de MS-04 (v1.0.0)"), o que exigiria um ADR substituto só por renumeração. |

## Consequências

- **Positivas:** quem adota a integração tem painéis prontos para os 22 códigos e um caminho testado do achado ao log e ao trace. Nomes de métrica e consultas ficam conferidos contra o catálogo, e o catálogo ganhar código sem painel reprova o CI.
- **Negativas / custos:**
  - cinco imagens de terceiros para acompanhar a cada versão;
  - o satélite `tests/live` ganha a árvore de dependências do módulo `compose`;
  - o teste ao vivo pesa mais que os de ADR-0022;
  - a v1.0.0 sai uma fase depois.
- **Neutras:** o módulo raiz não ganha dependência (PRJ-05 §3); `integrations/otel` continua só com a API do OTel (ADR-0016 item 2); o modo padrão de `examples/otel` não muda.
- **Impacto em outros documentos:**
  - **RFC.** RFC-0017 (novo). RFC-0014 ganha revisão em §10.1, com o catálogo de §3 e as regras R6 e R7.
  - **ADRs.** ADR-0016, ADR-0020 e ADR-0022 ganham nota de revisão apontando para este ADR.
  - **Índice de ADRs.** `Arch/ADR/README.md` §3 tem duas linhas que dizem "sem stack local" e "dashboards da aplicação", e as duas são atualizadas.
  - **Plano.** Nasce a fase F5 (BE-F5-001 a BE-F5-008). A BE-F4-008 passa a "Congelar a API pública e o esquema do relatório", sem marco, e a BE-F5-008 fecha o MS-04.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta. A pasta, o teste estático e o teste ao vivo podem sair sem tocar a biblioteca; só os itens 5 e 10 têm efeito fora deles.
- **Gatilhos:**
  - (a) mudança incompatível no formato de dashboard do Grafana na versão fixada, por exemplo o esquema v2 virar o único aceito no provisionamento;
  - (b) o Prometheus deixar de aceitar OTLP ou exemplares sem *feature flag* nova;
  - (c) o teste ao vivo passar de 30 s por pacote com a janela mínima;
  - (d) as convenções semânticas do OTel ganharem atributos de diagnóstico de perfil (RFC-0014 §10).
