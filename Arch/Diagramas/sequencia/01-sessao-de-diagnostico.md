# Sequência — sessão de diagnóstico pela página

Mostra uma sessão completa: criação assíncrona, coleta com janela, análise e leitura do relatório. Fontes: RFC-0002 §5; RFC-0003; RFC-0009 §4.2, §5 R2, R4; RFC-0012 §5.

```mermaid
sequenceDiagram
  autonumber
  actor U as Pessoa
  participant H as httpapi
  participant A as Autorizador do servico
  participant C as collector
  participant R as runtime
  participant N as analysis
  participant D as detectores
  U->>H: POST /sessions (receita, janela)
  H->>A: pode?
  A-->>H: sim
  H->>H: confere limites e ocupacao
  H-->>U: 202 com id
  par coleta em segundo plano
    H->>C: Collect(receita)
    C->>R: liga block e mutex, inicia CPU
    C->>R: retratos iniciais (heap, goroutine)
    Note over C,R: espera a janela
    C->>R: para CPU, retratos finais, restaura taxas
    C->>R: goroutineleak por ultimo
    C-->>H: perfis brutos
    H->>N: Load(perfis)
    N-->>H: Bundle
    H->>D: Detect(Bundle, limiares)
    D-->>H: problemas
    H->>H: monta e guarda o Report
  and consulta
    loop a cada 2 s
      U->>H: GET /sessions/id
      H-->>U: estado
    end
  end
  U->>H: GET /sessions/id/report
  H-->>U: pagina HTML
```
