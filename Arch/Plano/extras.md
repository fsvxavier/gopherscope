# Extras — fora da trilha

Ideias que apareceram na pesquisa e **não** fazem parte do Plano. Nenhuma tarefa depende delas. Cada uma vira ADR e tarefas só por decisão do owner.

| Extra | O que é | Por que está fora | Decisão que exigiria |
|---|---|---|---|
| Explicação assistida por IA | um texto em linguagem natural gerado a partir do `Report`, fora do caminho de decisão | ADR-0004 mantém a detecção determinística; envolve mandar dado interno para fora | ADR a propor (explicação assistida) |
| Persistência em disco | guardar sessões entre reinícios | não-objetivo de histórico (PRJ-01 §5) | ADR a propor (armazenamento de sessões) |
| Envio a plataforma de profiling contínuo | exportar os perfis coletados para Pyroscope ou Parca | integração com produto de terceiro; pede pesquisa própria (CMP-02, CMP-06) | ADR a propor (integração com profiling contínuo) |
| Perfil de tempo de parede | juntar tempo em CPU e fora dela, à maneira do `fgprof` | biblioteca não lida nesta pesquisa (PRJ-12 §3.6) | ADR a propor (perfil de tempo de parede) |
| Adaptadores para hertz, beego, go-zero, kratos, GoFrame | mais frameworks | sem pedido; integração não verificada (PRJ-06 §4) | nenhuma: basta tarefa nova por framework |
| Análise estática complementar | cruzar o perfil com análise de escape e com `go vet` | outra natureza de ferramenta | ADR a propor (análise estática) |
| Servidor MCP | expor o `Report` a assistentes de código | visto em CMP-04; fora do pedido | ADR a propor (interface para assistentes) |
| Dashboards e alertas como código | painéis e regras de alerta do Grafana para as métricas e logs `gopherscope.*` | arquivos de um backend específico; a biblioteca só emite pela API do OTel (ADR-0016 itens 14 e 15) | nenhuma: tarefa nova, depois de conferidos os nomes das métricas no backend |
