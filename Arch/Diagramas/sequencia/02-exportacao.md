# Sequência — exportação do relatório

Mostra que todo formato parte do `Report` guardado, não do HTML. Fontes: RFC-0011 §3, §4.1; RFC-0009 §4.2; ADR-0010.

```mermaid
sequenceDiagram
  autonumber
  actor U as Pessoa
  participant H as httpapi
  participant S as armazenamento de sessoes
  participant E as Exporter do formato
  U->>H: GET /sessions/id/report.pdf
  H->>H: autoriza
  H->>S: busca o Report
  alt sessao nao terminou
    H-->>U: 409 not_ready
  else exportador nao registrado
    H-->>U: 404 exporter_unavailable
  else ok
    H->>E: Export(Report, idioma)
    E-->>H: bytes do arquivo
    H-->>U: 200 com Content-Disposition
  end
```
