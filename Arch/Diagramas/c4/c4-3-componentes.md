# C4 nível 3 — componentes do módulo raiz

Mostra os pacotes do núcleo e o sentido das dependências. Fontes: PRJ-05 §2–§3; ADR-0017; RFC-0001 a RFC-0012; RFC-0015. O exportador de PDF (`exporters/pdf`) é módulo satélite e aparece no nível 2.

```mermaid
flowchart LR
  classDef pkg fill:#1168bd,color:#fff,stroke:#0b4884
  classDef ext fill:#999999,color:#fff,stroke:#6b6b6b
  API["gopherscope<br/>New, Run, Analyze, Handler"]:::pkg
  HTTP["httpapi<br/>rotas e sessoes"]:::pkg
  COL["collector<br/>receitas e coleta"]:::pkg
  ANA["analysis<br/>ProfileView e quadro do usuario"]:::pkg
  TRX["tracex<br/>resumo do trace"]:::pkg
  DET["detector<br/>cpu, mem, conc, ioint, rt"]:::pkg
  REP["report<br/>Report, Finding, Exporter"]:::pkg
  CAT["report: catalog e format<br/>texto humanizado (RFC-0015)"]:::pkg
  RH["render/html"]:::pkg
  RC["render/csv"]:::pkg
  RD["render/docx"]:::pkg
  RT["runtime/pprof e runtime/trace"]:::ext
  PP["google/pprof/profile"]:::ext
  XT["x/exp/trace"]:::ext
  API --> HTTP
  API --> COL
  API --> ANA
  API --> DET
  HTTP --> REP
  HTTP --> RH
  COL --> RT
  ANA --> PP
  TRX --> XT
  DET --> ANA
  DET --> TRX
  DET --> REP
  RH --> REP
  RC --> REP
  RD --> REP
  REP --> CAT
  API --> CAT
```
