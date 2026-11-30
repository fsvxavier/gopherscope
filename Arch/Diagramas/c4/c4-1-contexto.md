# C4 nível 1 — contexto

Mostra o GopherScope dentro do serviço que ele analisa, quem o usa e o que fica fora. Fontes: PRJ-01; PRJ-02 §1; PRJ-05 §1; ADR-0001; ADR-0016; RFC-0014.

```mermaid
flowchart LR
  classDef person fill:#08427b,color:#fff,stroke:#052e56
  classDef system fill:#1168bd,color:#fff,stroke:#0b4884
  classDef ext fill:#999999,color:#fff,stroke:#6b6b6b
  DEV["Dev de servico<br/>[Pessoa]"]:::person
  SRE["SRE de plantao<br/>[Pessoa]"]:::person
  TL["Tech lead<br/>[Pessoa]"]:::person
  subgraph SVC["Servico Go do usuario [Processo]"]
    APP["Aplicacao<br/>handlers e regras de negocio"]:::ext
    GS["GopherScope<br/>[Biblioteca]<br/>coleta, detecta, relata"]:::system
    RT["Runtime do Go<br/>runtime/pprof e runtime/trace"]:::ext
  end
  CLI["gopherscope CLI<br/>[Binario]<br/>analise offline"]:::system
  FILES["Arquivos .pprof e trace.out<br/>[Arquivos]"]:::ext
  AUTH["Autenticacao do servico<br/>[Sistema existente]"]:::ext
  OBS["Backend de observabilidade<br/>[Sistema existente, opcional]<br/>via SDK OTel da aplicacao"]:::ext
  DEV -- "abre a pagina (HTTPS)" --> GS
  SRE -- "dispara receita e exporta PDF, DOCX, CSV" --> GS
  TL -- "analisa perfis de producao" --> CLI
  GS -- "le perfis" --> RT
  APP -- "monta o handler" --> GS
  GS -- "pergunta se pode" --> AUTH
  CLI -- "le" --> FILES
  GS -. "achados como spans, metricas e logs (integrations/otel)" .-> OBS
```
