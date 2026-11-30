# C4 nível 2 — módulos e binários

Mostra os módulos Go do repositório e como se ligam. Fontes: PRJ-05 §3; ADR-0002; ADR-0010; ADR-0016; ADR-0017; RFC-0001 §3.1; RFC-0014.

```mermaid
flowchart TB
  classDef mod fill:#1168bd,color:#fff,stroke:#0b4884
  classDef ext fill:#999999,color:#fff,stroke:#6b6b6b
  ROOT["Modulo raiz gopherscope<br/>nucleo, http.Handler, HTML, CSV, DOCX, JSON"]:::mod
  AG["adapters/gin"]:::mod
  AE["adapters/echo"]:::mod
  AF["adapters/fiber e adapters/fiberv2"]:::mod
  AH["adapters/fasthttp"]:::mod
  PDF["exporters/pdf"]:::mod
  CLI["cmd/gopherscope<br/>binario CLI"]:::mod
  OTEL["integrations/otel<br/>pacote otelscope"]:::mod
  OTELAPI["API do OpenTelemetry<br/>(sem SDK)"]:::ext
  PP["github.com/google/pprof/profile"]:::ext
  XT["golang.org/x/exp/trace"]:::ext
  GIN["gin"]:::ext
  ECHO["echo"]:::ext
  FIBER["fiber"]:::ext
  FH["fasthttp"]:::ext
  GOPDF["biblioteca de PDF"]:::ext
  ROOT --> PP
  ROOT --> XT
  AG --> ROOT
  AG --> GIN
  AE --> ROOT
  AE --> ECHO
  AF --> ROOT
  AF --> FIBER
  AH --> ROOT
  AH --> FH
  PDF --> ROOT
  PDF --> GOPDF
  CLI --> ROOT
  CLI --> PDF
  OTEL --> ROOT
  OTEL --> OTELAPI
```
