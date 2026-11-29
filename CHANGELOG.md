# Changelog

Formato: [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/). Versões seguem SemVer.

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
- Documentação: `docs/export.md`, `docs/cli.md`, `docs/opentelemetry.md`, e as seções de exportação e trace em `docs/integration.md`.

### Alterado

- Os oito exemplos de framework registram o exportador do PDF.
- `make examples` também constrói `bin/gopherscope`; `make e2e` constrói `bin/pdfref`.

[0.3.0]: https://github.com/fsvxavier/gopherscope/compare/v0.2.0...v0.3.0
