# Changelog

[English](CHANGELOG.md) · [Português (Brasil)](CHANGELOG.pt-BR.md) · [Español](CHANGELOG.es-ES.md)

Formato: [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/). Versões seguem SemVer.

## [1.0.0] - não publicada

A versão 1.0.0 ainda não foi publicada, e a F5 (dashboards e v1.0) não está concluída. Sem data de release: a tag `v1.0.0` e as tags `<módulo>/v1.0.0` ficam para o owner criar depois, na ordem de release de `docs/api-stability.pt-BR.md` §5 e depois das tarefas abertas de `Arch/Plano/Backend/next_steps.md`. A licença (Apache-2.0) e o caminho do módulo (`github.com/fsvxavier/gopherscope`) foram confirmados pelo owner em 2026-11-29 (`docs/api-stability.pt-BR.md`).

### Adicionado

- Versão 1.0.0 da biblioteca, do CLI e dos satélites, com a superfície exportada congelada em `api/*.txt` e checada por
  `make apicheck` (`tools/apicheck`, só biblioteca padrão).
- Esquema do relatório fixado na versão 1 (`report/testdata/schema_v1.golden.json`), com testes que recusam as outras versões.
- Documentação da estabilidade da API (`docs/api-stability.pt-BR.md`, com traduções), com a ordem de release na seção 5.
- Resumo por fase:
  - F0 (base testável): modelo do relatório e JSON determinístico, leitor de perfis, atribuição ao código do usuário, contrato de
    detector e catálogo de textos humanizados em três idiomas.
  - F1 (coleta e detectores, v0.1.0): coletor in-process, receitas, 19 detectores de CPU, memória, concorrência e I/O, API de topo,
    exemplos de biblioteca e testes ao vivo com Docker.
  - F2 (HTTP e relatório, v0.2.0): sessão assíncrona, rotas, segurança, página HTML em três idiomas e adaptadores de gin, echo, fiber
    e fasthttp.
  - F3 (exportação, trace, CLI e OpenTelemetry, v0.3.0): CSV, DOCX, PDF, flame graph, trace com três detectores, CLI de análise e
    módulo `integrations/otel`.
  - F4 (maturidade): comparação entre perfis, extensão por detectores próprios, disparo automático, coleta remota, custo medido
    (`docs/overhead.pt-BR.md`), calibração dos limiares e matriz de versões do Go (`docs/go-versions.pt-BR.md`).
  - F5 (dashboards e v1.0, em andamento; 14 de 15 tarefas concluídas até 2026-12-02): o trace ligado aos achados nas métricas e nos logs do `integrations/otel`; o valor da evidência como métrica; a stack local em `examples/dashboards` (ADR-0026); exportação OTLP a partir de `examples/otel` (`-otlp`); `examples/otel-demo` com os 22 códigos; a documentação da stack e dos dashboards em três idiomas (`examples/dashboards/README.pt-BR.md`); seis dashboards do Grafana gerados do catálogo, um de visão geral e um por área; a prova ao vivo dos dashboards (`make live-dashboards`); `examples/problem-*` dos três códigos de trace, para que cada um dos 22 códigos tenha exemplo; o local de `rt.sched_latency` pela pilha das esperas prontas; o p99 de `uso-trace` medido com ordem alternada e descarte por deriva, mediana +1,9% (`docs/overhead.pt-BR.md` §7.4); o p99 de `rt.sched_latency` só com as esperas prontas do programa, sem as do runtime e da coleta do trace (RFC-0008 §10.1); o custo de CPU do resumo do trace reduzido, com a saída igual (`docs/overhead.pt-BR.md` §7.5).
  - F5 ainda aberta: a publicação da v1.0.0 (BE-F5-011).

### Mudanças incompatíveis desde a v0.3.0

- A comparação com a superfície da v0.3.0 não foi feita: a v0.3.0 não tem tag no repositório. A lista de mudanças incompatíveis
  depende dessa comparação e fica para o owner conferir antes da tag.

## [0.3.0] - não publicada

Sem data de release: a tag `v0.3.0` e as tags dos módulos (`exporters/pdf`, `integrations/otel`, `cmd/gopherscope` e os adaptadores) ficam
para o owner criar depois da integração (BE-F3-011, passo 7).

### Adicionado

- Exportação do relatório em CSV (18 colunas, DER-02 §5, com BOM e proteção contra fórmulas), DOCX (só biblioteca padrão) e PDF (módulo
  `exporters/pdf`, registrado com `WithExporter(pdf.New())`), pela página e pela rota `report.{csv,docx,pdf}`.
- Tabela do perfil em CSV (`?table=top&profile=`).
- Flame graph do perfil de CPU na página (`div.gs-flame`).
- Trace de execução do runtime nas receitas `gc-latency` e `full`, e o gravador de voo (`WithFlightRecorder`).
- CLI `gopherscope analyze`, com JSON, HTML, CSV, DOCX e PDF, e códigos de saída para pipeline (`--fail-on`).
- Módulo `integrations/otel` (pacote `otelscope`): observador com spans, métricas e logs do catálogo de RFC-0014, e rótulos de pprof com
  `trace_id` e `span_id`.
- Documentação: `docs/export.pt-BR.md`, `docs/cli.pt-BR.md`, `docs/opentelemetry.pt-BR.md`, e as seções de exportação e trace em `docs/integration.pt-BR.md`.

### Alterado

- Os oito exemplos de framework registram o exportador do PDF.
- `make examples` também constrói `bin/gopherscope`; `make e2e` constrói `bin/pdfref`.

[0.3.0]: https://github.com/fsvxavier/gopherscope/compare/v0.2.0...v0.3.0
