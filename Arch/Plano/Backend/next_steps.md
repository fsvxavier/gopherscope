# Plano Backend — `next_steps` (índice e esqueleto ordenado)

Fila única da trilha (repositório `gopherscope`). Este arquivo é o **índice** e o **esqueleto
contratual** de todas as tarefas `BE-F0-001` … `BE-F5-015` (75 tarefas; a `BE-F5-012`, a `BE-F5-013`, a `BE-F5-014` e a `BE-F5-015` vêm antes da `BE-F5-011`): ID, título, dependências,
marco, referências e estimativa. O bloco completo de cada tarefa, no modelo de `AGENTS.md` §4, vive
em `next_steps/F<n>.md`, na mesma ordem e com os mesmos dados. Se um arquivo de fase divergir desta
tabela, a divergência é bug do acervo e se corrige aqui primeiro (`Arch/Plano/README.md` §6).

Os dois são gerados da mesma lista, o que mantém a consistência nesta linha de base.

Como ler: a próxima tarefa é a primeira não concluída de cima para baixo (`AGENTS.md` §1).
Fases, épicos, gates e marcos estão em [`roadmap.md`](roadmap.md).

| Fase | Arquivo de detalhe | Tarefas | Soma (pd) | Saída |
|---|---|---:|---:|---|
| F0 Fundação | [`next_steps/F0.md`](next_steps/F0.md) | 9 | 14,5 | base testável, sem coleta |
| F1 Coleta e detectores | [`next_steps/F1.md`](next_steps/F1.md) | 19 | 37 | **v0.1.0**: diagnóstico pela API Go, saída JSON |
| F2 HTTP e relatório | [`next_steps/F2.md`](next_steps/F2.md) | 13 | 24 | **v0.2.0**: página em todos os frameworks |
| F3 Exportação, trace, CLI e OpenTelemetry | [`next_steps/F3.md`](next_steps/F3.md) | 11 | 21,5 | **v0.3.0**: escopo pedido pelo owner completo |
| F4 Maturidade | [`next_steps/F4.md`](next_steps/F4.md) | 8 | 13 | API e esquema do relatório congelados, sem tag |
| F5 Dashboards e v1.0 | [`next_steps/F5.md`](next_steps/F5.md) | 15 | 25 | **v1.0.0**: dashboards do Grafana, stack local, achado ligado ao trace, evidência como métrica, demonstração, p99 do trace investigado, exemplos dos três códigos de trace, local de `rt.sched_latency` corrigido na raiz, p99 de `rt.sched_latency` só com as esperas do programa e CPU por sessão do resumo do trace reduzida |
| **Total** | | **75** | **135** | |

Colunas do esqueleto:

- **Depende de** — só IDs anteriores desta trilha. A primeira tarefa de cada fase depende da última da fase anterior.
- **Marco** — preenchido só na tarefa que **fecha** o marco `MS-NN`; o conteúdo do marco está em `roadmap.md` §5.
- **Referências** — ID e seção; o bloco da tarefa pode refinar a seção, nunca citar algo de tarefa posterior.
- **pd** — pessoa-dia, entre 0,5 e 3. Estimativas são do construtor do acervo, sem histórico de execução.

## F0 — Fundação

| ID | Título | Depende de | Marco | Referências | pd |
|---|---|---|---|---|---:|
| BE-F0-001 | Criar o repositório `gopherscope` com a árvore de referência | — | — | RFC-0001 §3; PRJ-05 §3; ADR-0012 | 1 |
| BE-F0-002 | Configurar o CI com lint, `-race`, cobertura, teste de arquitetura e validadores do acervo | BE-F0-001 | — | PRJ-08 §2; PRJ-05 §3; RFC-0001 §9 T4, T5; ADR-0018 | 1,5 |
| BE-F0-003 | Implementar o pacote `report` com o modelo do relatório e JSON determinístico | BE-F0-002 | — | DER-01; DER-02; RFC-0011 §4.1, §5 R1; RFC-0002 §10.1 | 1,5 |
| BE-F0-004 | Implementar a leitura de perfis e o `ProfileView` com próprio e acumulado | BE-F0-003 | — | RFC-0003 §3, §4.1, §5 R1, §9 T4, T5; ADR-0003; PRJ-12 §2 V9, V15 | 2 |
| BE-F0-005 | Implementar a origem dos quadros e a atribuição ao quadro do usuário | BE-F0-004 | — | ADR-0005; RFC-0003 §5 R2, R3, R4, R5, §9 T1, T2, T3 | 2 |
| BE-F0-006 | Implementar o `Bundle`, a diferença entre retratos e a marca de aquecimento | BE-F0-005 | — | RFC-0003 §3, §5 R8, R11, §9 T6; RFC-0002 §5 R5 | 1 |
| BE-F0-007 | Implementar o contrato de detector, limiares, catálogo de símbolos, fusão e ordenação | BE-F0-006 | — | ADR-0004; ADR-0013; RFC-0003 §4.1, §5 R6, R9, R10, §9 T7 | 1,5 |
| BE-F0-008 | Criar o banco de ensaio: programas-cobaia, marcação de linha esperada e gravação de perfis | BE-F0-007 | — | PRJ-08 §3, §6; RFC-0003 §5 R6 | 2 |
| BE-F0-009 | Implementar o catálogo de textos humanizados e a formatação de números por idioma | BE-F0-008 | — | ADR-0004; RFC-0015 §3, §4, §5, §6, §9; DER-01 §1.3; DER-02 §3; PRJ-04 §2, §3; PRJ-10 | 2 |

## F1 — Coleta e detectores

| ID | Título | Depende de | Marco | Referências | pd |
|---|---|---|---|---|---:|
| BE-F1-001 | Implementar a coleta de retratos (`heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate`) | BE-F0-009 | — | RFC-0002 §3, §4.1, §5 R2, R3, §9 T1, T6; ADR-0008; PRJ-12 §2 V3, V4 | 1,5 |
| BE-F1-002 | Implementar a coleta de CPU por janela, a sessão única e o cancelamento | BE-F1-001 | — | RFC-0002 §5 R1, R8, §6, §9 T4, T5, T7; ADR-0006; PRJ-12 §2 V1 | 1,5 |
| BE-F1-003 | Implementar a coleta de `block` e `mutex` com restauração das taxas | BE-F1-002 | — | RFC-0002 §5 R4, §9 T2, T3, §10; ADR-0006; PRJ-12 §2 V5 | 1,5 |
| BE-F1-004 | Implementar as receitas nomeadas, o par de retratos e a ordem dos passos | BE-F1-003 | — | RFC-0002 §4.1, §5 R5, R6, R7, §9 T8; PRJ-04 §4 | 1 |
| BE-F1-005 | Implementar os detectores `cpu.hot_path` e `cpu.busy_loop` | BE-F1-004 | — | RFC-0004 §3, §5 R1, R6, R7, §9 T1, T6, T8; PRJ-04 §3.1 | 2 |
| BE-F1-006 | Implementar os detectores `cpu.serialization`, `cpu.regex_compile` e `cpu.logging` | BE-F1-005 | — | RFC-0004 §5 R2, R3, R5, R7, §9 T2, T3, T5, T7, §10; PRJ-04 §3.1 | 2 |
| BE-F1-007 | Implementar o detector `cpu.gc_pressure` | BE-F1-006 | — | RFC-0004 §5 R4, §9 T4, T9; PRJ-04 §3.1; PRJ-12 §2 V9 | 1,5 |
| BE-F1-008 | Implementar o detector `mem.leak` | BE-F1-007 | — | RFC-0005 §3, §5 R1, §9 T1, T2, T8; PRJ-04 §3.2, §6 | 2 |
| BE-F1-009 | Implementar os detectores `mem.alloc_churn`, `mem.string_concat`, `mem.read_all` e `mem.heap_escape` | BE-F1-008 | — | RFC-0005 §5 R2, R3, R4, R5, R6, §9 T3, T4, T5, T6, T7; PRJ-04 §3.2 | 2,5 |
| BE-F1-010 | Implementar o analisador do dump de goroutines | BE-F1-009 | — | RFC-0006 §3, §4.1, §9 T7, §10; PRJ-12 §2 V12 | 1,5 |
| BE-F1-011 | Implementar o detector `conc.goroutine_leak` com as duas fontes | BE-F1-010 | — | ADR-0008; RFC-0006 §5 R1, R2, §9 T1, T2, T3, T8; PRJ-04 §3.3; CMP-03 | 2,5 |
| BE-F1-012 | Implementar os detectores `conc.deadlock` e `conc.thread_creation` | BE-F1-011 | — | RFC-0006 §5 R3, R6, §9 T4; PRJ-04 §3.3 | 2 |
| BE-F1-013 | Implementar os detectores `conc.mutex_contention` e `conc.channel_block` | BE-F1-012 | — | RFC-0006 §5 R4, R5, §9 T5, T6; PRJ-04 §3.3; PRJ-12 §2 V5, V15 | 2 |
| BE-F1-014 | Implementar os detectores de I/O e integração | BE-F1-013 | — | RFC-0007 §3, §5 R1, R2, R3, §9 T1, T2, T3, T4, T5, §10; PRJ-04 §3.4; PRJ-12 §2 V9 | 2,5 |
| BE-F1-015 | Implementar a API de topo (`New`, `Run`, `Analyze`), as opções e a autoexclusão | BE-F1-014 | MS-01 | RFC-0001 §4.1, §5, §9 T1, T2, T3; RFC-0003 §5 R7, §9 T8; PRJ-03 §4; RFC-0015 §4.1 | 2 |
| BE-F1-016 | Ligar o mutation testing diário com gate nos detectores | BE-F1-015 | — | ADR-0019; PRJ-08 §2, §3; RFC-0004 §5; RFC-0005 §5; RFC-0006 §5; RFC-0007 §5 | 1 |
| BE-F1-017 | Criar a infraestrutura de exemplos e os exemplos de biblioteca, de sucesso e dos problemas de CPU e memória | BE-F1-016 | — | ADR-0020; ADR-0021; RFC-0016 §3, §5 R1, R2, R4, R5, R6, R7, R8, §9 T1, T2, T3, T4, T6, T7; RFC-0001 §4.1; RFC-0004; RFC-0005; PRJ-04 §3.1, §3.2; PRJ-08 §3 | 3 |
| BE-F1-018 | Criar os exemplos dos problemas de concorrência e de I/O | BE-F1-017 | — | ADR-0021; RFC-0016 §3, §5 R1, R2, R4, R5, R6, §9 T1, T3, T4; RFC-0006; RFC-0007; PRJ-04 §3.3, §3.4; PRJ-08 §3 | 2 |
| BE-F1-019 | Rodar os testes ao vivo de servidor com Docker e testcontainers-go | BE-F1-018 | — | ADR-0022; RFC-0007 §3, §5 R1, R2, R3, §9 T1, T2, T3, T4, T5, §10.1; ADR-0017 §9, §11; PRJ-08 §2, §3 | 3 |

## F2 — HTTP e relatório

| ID | Título | Depende de | Marco | Referências | pd |
|---|---|---|---|---|---:|
| BE-F2-001 | Implementar o armazenamento de sessões e a sessão assíncrona | BE-F1-018 | — | RFC-0009 §3, §5 R2; RFC-0012 §5 R6, §9 T6; DER-02 §2 | 1,5 |
| BE-F2-002 | Implementar as rotas HTTP, os erros, os cabeçalhos e a verificação de origem | BE-F2-001 | — | RFC-0009 §4.2, §5 R1, R4, R6, R7, §6, §9 T1, T2, T3, T5; PRJ-03 §3.3 | 2 |
| BE-F2-003 | Implementar a autorização, os limites, a máscara de rótulos, a recuperação de pânico e o log de auditoria | BE-F2-002 | — | ADR-0011; RFC-0012 §4.1, §5 R1, R2, R3, R4, R5, R7, R9, §8, §9 T1, T2, T3, T4, T5, T7; PRJ-07 | 2 |
| BE-F2-004 | Implementar a página HTML: cabeçalho, resumo, cartões de problema e idiomas | BE-F2-003 | — | ADR-0009; RFC-0010 §3, §4.1, §5 R1, R2, R3, R6, §9 T1, T2, T3, T5; RFC-0015 §3.1, §5 R2, R3; PRJ-02 §3 | 2,5 |
| BE-F2-005 | Completar a página: tabelas de topo, limites, apêndice, página inicial e impressão | BE-F2-004 | — | RFC-0010 §3, §5 R5, R7, R9, §6; PRJ-04 §5; PRJ-03 §3.4 | 2 |
| BE-F2-006 | Implementar o tratamento de prefixo e montar em `net/http` e chi | BE-F2-005 | — | RFC-0009 §4.1, §5 R3, §9 T4; PRJ-06 §2, §3 | 1,5 |
| BE-F2-007 | Implementar os adaptadores de gin e de echo | BE-F2-006 | — | ADR-0002; RFC-0009 §4.1, §5 R5, §9 T6, T7, §10; PRJ-06 §2, §3, §4; PRJ-12 §2 V10 | 1,5 |
| BE-F2-008 | Ligar o catálogo de textos aos guias de diagnóstico e compilar os exemplos dos guias | BE-F2-007 | — | PRJ-04 §3; DER-02 §3; RFC-0010 §3; RFC-0015 §4.1, §9; PRJ-10 | 1,5 |
| BE-F2-009 | Implementar os adaptadores de fiber v3, fiber v2 e fasthttp | BE-F2-008 | — | ADR-0002; RFC-0009 §4.1, §5 R5, §9 T6, T7; PRJ-06 §2, §3; PRJ-12 §2 V10 | 2,5 |
| BE-F2-011 | Criar o exemplo de autorização por token e montagem com prefixo atrás de proxy | BE-F2-009 | — | ADR-0020; ADR-0011; RFC-0016 §5 R2, R3, R4, R6, §7, §9 T3, T4, T5; RFC-0009 §5 R3; RFC-0012 §5 R1 | 1,5 |
| BE-F2-012 | Criar os exemplos de worker e de gRPC e as seções de integração e de leitura do relatório nos READMEs | BE-F2-011 | — | ADR-0024; ADR-0020; ADR-0011; RFC-0016 §5 R2, R3, R4, §9 T1, T2, T4, §10.1 (2026-11-27, ADR-0024); RFC-0001 §4.1 | 2 |
| BE-F2-013 | Acrescentar o idioma es-ES à página, aos textos dos problemas e às opções de idioma | BE-F2-012 | — | ADR-0025; RFC-0010 §5 R6, §10.1; RFC-0015 §6, §5 R3, §10.1; RFC-0001 §10.1; RFC-0009 §10.1 | 2 |
| BE-F2-010 | Publicar a v0.2.0 com documentação de uso e teste ponta a ponta por framework | BE-F2-013 | MS-02 | PRJ-03 §4; PRJ-06; PRJ-07 §2; RFC-0009 §9 T7 | 1,5 |

## F3 — Exportação, trace, CLI e OpenTelemetry

| ID | Título | Depende de | Marco | Referências | pd |
|---|---|---|---|---|---:|
| BE-F3-001 | Implementar o exportador CSV | BE-F2-010 | — | ADR-0010; RFC-0011 §4.1, §5 R2, R3, R7, R8, §9 T1, T2, T6; DER-02 §5; PRJ-07 §4 | 1 |
| BE-F3-002 | Implementar o exportador DOCX | BE-F3-001 | — | ADR-0010; RFC-0011 §3, §5 R4, R6, R7, §9 T3, T4, T6, T7; RFC-0015 §3.1; PRJ-12 §3.5, §4 | 2,5 |
| BE-F3-003 | Implementar o exportador PDF em módulo separado | BE-F3-002 | — | ADR-0010; RFC-0011 §3, §5 R5, R6, §9 T5, T6, T7, §10; RFC-0015 §3.1; PRJ-12 §3.5, §4; PRJ-11 | 2,5 |
| BE-F3-004 | Implementar o flame graph em SVG | BE-F3-003 | — | RFC-0010 §5 R4, R9, §7, §9 T3, T4; ADR-0009 | 2 |
| BE-F3-005 | Implementar o resumo de trace em `tracex` | BE-F3-004 | — | ADR-0007; RFC-0008 §3, §4.1, §5 R4, R5, §9 T1, T2, T7, §10; PRJ-12 §2 V7; PRJ-11 | 3 |
| BE-F3-006 | Implementar a coleta de trace por janela e o gravador de voo | BE-F3-005 | — | ADR-0007; RFC-0008 §3, §5 R6, §6, §9 T6; RFC-0002 §4.1; PRJ-12 §2 V6 | 1,5 |
| BE-F3-007 | Implementar os detectores `rt.gc_latency`, `rt.sched_latency` e `conc.low_parallelism` | BE-F3-006 | — | RFC-0008 §5 R1, R2, R3, §9 T3, T4, T5; PRJ-04 §3.3, §3.5 | 2,5 |
| BE-F3-008 | Implementar o CLI `gopherscope analyze` | BE-F3-007 | — | ADR-0001; RFC-0013 §3, §4, §5 R1, R2, R5, §9 T1, T2, T3, T4, T6; RFC-0015 §3.1 | 2 |
| BE-F3-009 | Publicar eventos de sessão pelo observador e ler rótulos de correlação nos perfis | BE-F3-008 | — | ADR-0016; RFC-0014 §4.1, §5 R1, R2, R10, R11, R12, R13, §9 T4, T6; RFC-0012 §8, §10.1; RFC-0003 §10.1; DER-02 §3 | 1,5 |
| BE-F3-010 | Implementar o módulo `integrations/otel` com spans, métricas, logs e rótulos de trace | BE-F3-009 | — | ADR-0016; ADR-0002; ADR-0017; RFC-0014 §3, §4.1, §5 R3, R4, R5, R6, R7, R8, R9, §7, §9 T1, T2, T3, T5, T6, T7, T8, T9, T10; PRJ-12 §2 V16, V18, V20; RFC-0015 §4.1 | 2 |
| BE-F3-011 | Publicar a v0.3.0 com exportação em todos os formatos pela página | BE-F3-010 | MS-03 | PRJ-03 §4; RFC-0009 §4.2; RFC-0011 §9 T6 | 1 |

## F4 — Maturidade e v1.0

| ID | Título | Depende de | Marco | Referências | pd |
|---|---|---|---|---|---:|
| BE-F4-001 | Implementar a comparação entre duas sessões | BE-F3-011 | — | RFC-0010 §4.1, §5 R8, §9 T6; PRJ-03 §3.4 | 1,5 |
| BE-F4-002 | Permitir detectores do usuário e silenciamento de problemas | BE-F4-001 | — | RFC-0003 §4.1, §5 R9; RFC-0001 §4.1; PRJ-03 §3.2 | 1,5 |
| BE-F4-003 | Implementar o disparo automático por limiar | BE-F4-002 | — | RFC-0012 §4.1, §5 R8, §9 T8, §10; PRJ-09 §4; PRJ-12 §2 V13; CMP-07 | 2 |
| BE-F4-004 | Implementar o CLI `gopherscope collect` | BE-F4-003 | — | RFC-0013 §4, §5 R3, R4, §7, §9 T5; PRJ-06 §5; PRJ-12 §2 V8 | 1,5 |
| BE-F4-005 | Medir o custo de coleta e de análise e preencher a tabela de custo | BE-F4-004 | — | PRJ-09 §2, §3; PRJ-08 §5; PRJ-12 §4; PRJ-11 | 2 |
| BE-F4-006 | Calibrar os limiares padrão | BE-F4-005 | — | ADR-0013; RFC-0004 §5; RFC-0005 §5; RFC-0006 §5; RFC-0007 §5; RFC-0008 §5; PRJ-11 | 2 |
| BE-F4-007 | Fechar a matriz de versões do Go e o catálogo de símbolos | BE-F4-006 | — | ADR-0012; RFC-0003 §5 R6; PRJ-08 §3; PRJ-11; PRJ-12 §2 V9 | 1,5 |
| BE-F4-008 | Congelar a API pública e o esquema do relatório | BE-F4-007 | — | PRJ-01 §6; PRJ-03 §4; PRJ-08 §2; ADR-0019; ADR-0026 item 10 | 1 |

## F5 — Dashboards e v1.0

| ID | Título | Depende de | Marco | Referências | pd |
|---|---|---|---|---|---:|
| BE-F5-001 | Ligar o achado ao trace nas métricas e nos logs do `integrations/otel` | BE-F4-008 | — | ADR-0026 item 5; RFC-0017 §5 R5, R6; RFC-0014 §3, §5 R6, R7, §10.1 | 1,5 |
| BE-F5-002 | Gravar o valor da evidência como métrica no `integrations/otel` | BE-F5-001 | — | RFC-0014 §3, §5 R14, §9 T13, T14, §10.1; DER-01 §1; DER-02 §3 | 1,5 |
| BE-F5-003 | Montar a stack local de observabilidade em `examples/dashboards` | BE-F5-002 | — | ADR-0026 itens 3, 4, 6, 9; RFC-0017 §4.4, §5 R7, §7, §9 T6, T7 | 1,5 |
| BE-F5-004 | Enviar a telemetria do `examples/otel` por OTLP | BE-F5-003 | — | ADR-0026 item 3; RFC-0017 §4.1, §5 R8; RFC-0016 §5 R5 | 1 |
| BE-F5-005 | Disparar os 22 códigos com o exemplo `examples/otel-demo` | BE-F5-004 | — | RFC-0017 §4.1, §5 R9; RFC-0016 §3 I4; ADR-0021 itens 4, 5; ADR-0006 | 2 |
| BE-F5-006 | Criar o teste estático dos dashboards e o dashboard de visão geral | BE-F5-005 | — | ADR-0026 itens 1, 2, 7; RFC-0017 §4.2, §5 R1, R2, R4, §9 T1, T2, T3, T5, T8 | 1,5 |
| BE-F5-007 | Gerar os dashboards de área com um painel por código de problema | BE-F5-006 | — | ADR-0026 item 1; RFC-0017 §5 R3, R4, §5.1, §9 T4; RFC-0014 §5 R14; PRJ-04 §3 | 2 |
| BE-F5-008 | Provar ao vivo que cada painel recebe dados | BE-F5-007 | — | ADR-0026 item 8; ADR-0022; RFC-0017 §5 R9, §9 T9 a T14 | 2 |
| BE-F5-009 | Documentar os dashboards e a stack em três idiomas | BE-F5-008 | — | ADR-0026 itens 2, 3, 9; RFC-0017 §5 R4, §7, §9 T13 | 1 |
| BE-F5-010 | Investigar e reduzir o p99 do trace | BE-F5-009 | — | PRJ-09 §2; RFC-0008 §5 R4, R6; ADR-0006 | 2 |
| BE-F5-012 | Criar os exemplos dos problemas de trace `conc.low_parallelism` e `rt.gc_latency` | BE-F5-010 | — | ADR-0021 itens 2, 3, 4; RFC-0016 §3, §5 R4, R5, R6, §9 T1, T3, T4, §10; RFC-0008 §5 R1, R3, §10.1; PRJ-08 §3 | 1 |
| BE-F5-013 | Corrigir o local de `rt.sched_latency` na raiz e criar o `examples/problem-rt-sched-latency` | BE-F5-012 | — | RFC-0008 §4.1, §5 R2, §9 T5, §10.1; ADR-0007; ADR-0003; ADR-0005; ADR-0013; ADR-0019; ADR-0021 itens 2, 4; PRJ-04 §6; PRJ-08 §3; RFC-0016 §9 T1; RFC-0017 §10.1 | 3 |
| BE-F5-014 | Tirar do p99 de `rt.sched_latency` as esperas prontas das goroutines do runtime e da coleta | BE-F5-013 | — | RFC-0008 §3, §4.1, §5 R2, §9 T5, §10.1; ADR-0007; ADR-0013; ADR-0019; PRJ-04 §3.5, §6; PRJ-08 §3; RFC-0016 §9 T1 | 2,5 |
| BE-F5-015 | Reduzir a CPU por sessão do resumo do trace sem mudar o resumo | BE-F5-014 | — | RFC-0008 §3, §4.1, §5 R2 a R4, §9 T1, T7, §10.1; PRJ-09 §2; PRJ-08 §2, §5; ADR-0007; ADR-0013 §4 | 1,5 |
| BE-F5-011 | Publicar a v1.0.0 | BE-F5-015 | MS-04 | PRJ-01 §6; PRJ-03 §4; PRJ-08 §2; ADR-0019 item 4; ADR-0026 item 10 | 1 |

## Pendências fora da fila

Trazidas do antigo `NEXT_STEPS.md` da raiz (removido em 2026-12-01; os próximos passos ficam só no acervo). Não são tarefas da fila:
viram tarefa só por decisão do owner.

### Dívida técnica conhecida

- Os textos do catálogo são gerados por um modelo por código de problema. A redação varia por idioma e ainda pode precisar de revisão
  por falante nativo de cada idioma (RFC-0015).
- O pacote `tracex` depende de `golang.org/x/exp/trace`, que é experimental (ADR-0007). A promessa de `docs/api-stability.pt-BR.md`
  o exclui enquanto isso valer.
- O leitor do JSON recusa toda versão de esquema diferente de 1, sem caminho de migração. Um caminho de migração só é necessário quando
  existir o esquema 2.
- Os gates de release dependem de marcadores de texto em `docs/` (`internal/archtest.TestNoTODOInPublicDocs`). Eles pegam itens
  abertos nos documentos, mas não checam a qualidade do texto.
- O gate de mutação de `detector/rt` depende do `--timeout-coefficient` de `tools/mutation/run.sh`. Com o padrão do gremlins, mutantes
  que alongavam um laço eram contados como timeout e saíam da eficácia (BE-F4-008).
- A meta "tempo até o diagnóstico < 2 min" (PRJ-01 §6) não foi medida: depende de uma pessoa lendo o relatório. A v1.0.0 sai
  sem essa medição, por decisão do owner de 2026-12-02 (BE-F5-011).

### Planejado, fora da v1

Vêm de `Arch/Projeto/PRJ-06_INTEGRACOES_COM_FRAMEWORKS.md` §4, e não fazem parte da v1.0.0:

- Adaptadores para hertz, beego, go-zero, kratos e GoFrame. Eles existem e estão ativos (PRJ-12 §3.4), mas cada um é um módulo novo
  em `adapters/` e entra por pedido.
- Suporte ao sinal de profiles do OpenTelemetry. Hoje a integração usa só traces, métricas e logs (ADR-0016).
- Persistência de sessões e relatórios em disco. Hoje o armazenamento oferecido pela API pública é em memória (`httpapi.NewMemStore`).

Já decidido ou mantido na v1, por isso fora desta lista: adaptadores para echo v4 e echo v5 (decisão do owner de 2026-11-27, PRJ-06
§4), e o adaptador de fiber v2, mantido junto ao de fiber v3 (proposta em PRJ-06 §4).

### Melhorias a considerar depois da v1

- Rodar o gate de mutação também em `analysis/**`, e não só em `detector/**` (ADR-0019 fixa o gate em `detector/**`).
- Medir o custo da página e da exportação em um serviço de referência real, e publicar os números em `docs/overhead.pt-BR.md` com o
  comando que os gerou.
- Montar uma conferência de compatibilidade do JSON do relatório contra a versão menor anterior, para que a promessa de
  `docs/api-stability.pt-BR.md` §2 seja conferida por ferramenta, e não só pelo arquivo dourado congelado.
