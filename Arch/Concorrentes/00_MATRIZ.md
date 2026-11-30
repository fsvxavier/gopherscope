# 00 — Matriz de ferramentas relacionadas

**Projeto GopherScope** · v0.1 · 2026-11-22 · Apoio (sem ID próprio). Consolida os dossiês CMP-01 a CMP-07 e registra as ferramentas vistas na pesquisa que não ganharam dossiê. Toda célula vem do dossiê indicado; o que não foi verificado está marcado lá.

## 1 Triagem

| ID / nome | Categoria | Relação com o GopherScope | Dossiê | Confiança |
|---|---|---|---|---|
| CMP-01 go tool pprof | visualizador | complementar; é o piso | sim | Alta |
| CMP-02 Grafana Pyroscope | profiling contínuo, aberto | complementar (histórico) | sim | Média |
| CMP-03 Uber LeakProf | detector de goroutine leak | referência de técnica | sim | Alta |
| CMP-04 pprof-analyzer-mcp | analisador para IA | mais próximo em intenção | sim | Alta |
| CMP-05 Datadog Continuous Profiler | profiling contínuo, comercial | concorrente indireto | sim | Alta |
| CMP-06 Parca | profiling contínuo por eBPF | complementar | sim | Média |
| CMP-07 mosn/holmes | coleta por limiar | referência de técnica | sim | Baixa |
| Elastic Universal Profiling | profiling contínuo por eBPF | complementar | não | Média |
| Google Cloud Profiler | profiling gerenciado (CPU, heap, threads, contenção) | complementar | não | Média |
| AWS CodeGuru Profiler | recomendações por ML, Java e Python | fora (sem Go no comparativo lido) | não | Média |
| `go.uber.org/goleak` | goroutine leak em teste | complementar (teste, não produção) | não | Alta |
| `github.com/felixge/fgprof` | perfil de tempo de parede | possível fonte futura | não | Baixa |
| `github.com/arl/statsviz` | gráficos de métricas do runtime ao vivo | complementar | não | Baixa |

Linhas sem dossiê vêm do comparativo da Better Stack (https://betterstack.com/community/comparisons/parca-alternatives/, 2026-11-22) ou do proxy de módulos do Go (PRJ-12 §3.6); o que cada biblioteca faz além do nome é `[não verificado]`.

## 2 Comparativo

| Capacidade | CMP-01 | CMP-02 | CMP-03 | CMP-04 | CMP-05 | CMP-06 | GopherScope (proposto) |
|---|---|---|---|---|---|---|---|
| Mostra perfis | sim | sim | não | sim | sim | sim | sim |
| Diagnóstico automático | não | `[não verificado]` | só goroutine leak | só vazamento de heap | sim, fechado | `[não verificado]` | sim, 22 problemas (PRJ-04 §3) |
| Aponta função e linha do usuário | a pessoa procura | a pessoa procura | local do channel | local de alocação | `[não verificado]` | a pessoa procura | sim (ADR-0005) |
| `block` e `mutex` | sim | `[não verificado]` | não | não | `[não verificado]` | `[não verificado]` | sim |
| Execution trace | não (é `go tool trace`) | não | não | não | `[não verificado]` | não | sim (RFC-0008) |
| Sem infraestrutura | sim | não | não | sim | não | não | sim (ADR-0001) |
| Embutido no serviço, com página | não | não | não | não | não | não | sim |
| Exporta CSV, DOCX, PDF | `[não verificado]` | `[não verificado]` | não consta | texto, Markdown, JSON | não consta | `[não verificado]` | sim (RFC-0011) |
| Histórico | não | sim | sim | não | sim | sim | não (PRJ-01 §5) |

## 3 Leitura

Nenhuma ferramenta vista junta as quatro coisas que o owner pediu: diagnóstico com função e linha, todos os perfis, integração aos frameworks e relatório exportável. As implicações estão em `99_IMPLICACOES.md`.
