# Plano Backend — roadmap

Roadmap de engenharia da trilha única do GopherScope. Diz **o que cada fase entrega, como se sabe
que ela terminou e que versão sai em cada ponto**. A fila de tarefas está em
[`next_steps.md`](next_steps.md) (índice e esqueleto) e em `next_steps/F<n>.md` (blocos completos).
O funcionamento do Plano está em [`../README.md`](../README.md); o roadmap funcional por requisito
está em PRJ-03 §4.

Este arquivo é a **fonte única dos marcos `MS-NN`**: `Arch/Plano/check_order.py` lê os marcos
declarados na tabela de §5.

## 1. Princípios da sequência

1. **Do zero e linear:** a primeira tarefa é o bootstrap do repositório; cada tarefa só depende de tarefas anteriores.
2. **De dentro para fora:** modelo e análise (F0) → coleta e detectores (F1) → HTTP e página (F2) → exportação, trace e CLI (F3) → maturidade (F4) → dashboards e v1.0 (F5). Cada fase é utilizável sozinha.
3. **Detector só com prova:** nenhum detector entra sem programa-cobaia e perfil gravado (PRJ-08 §3).
4. **Valor cedo:** ao fim da F1 a biblioteca já diagnostica pela API Go; ao fim da F2 já há página em todos os frameworks.
5. **O que é incerto fica isolado:** DOCX mínimo, biblioteca de PDF e leitor de trace têm tarefa própria, com a decisão registrada no RFC (PRJ-12 §4).

## 2. Fases

| Fase | Objetivo | Tarefas | pd | Saída |
|---|---|---|---:|---|
| F0 Fundação | repositório, CI, modelo do relatório, leitor de perfis, atribuição ao quadro do usuário, contrato de detector, banco de ensaio, catálogo de textos humanizados | BE-F0-001 … BE-F0-009 | 14,5 | base testável |
| F1 Coleta e detectores | coletor in-process, receitas, 19 detectores de CPU, memória, concorrência e I/O, API de topo, mutation testing, exemplos de biblioteca, de sucesso e um por problema, testes ao vivo com Docker | BE-F1-001 … BE-F1-019 | 37 | **v0.1.0** |
| F2 HTTP e relatório | sessão assíncrona, rotas, segurança, página HTML em três idiomas, adaptadores de gin, echo, fiber e fasthttp, exemplos de servidor | BE-F2-001 … BE-F2-013 | 24 | **v0.2.0** |
| F3 Exportação, trace, CLI e OpenTelemetry | CSV, DOCX, PDF, flame graph, trace com três detectores, CLI de análise, integração com OpenTelemetry | BE-F3-001 … BE-F3-011 | 21,5 | **v0.3.0** |
| F4 Maturidade | comparação, extensão, disparo automático, coleta remota, custo medido, calibração, matriz de versões, API e esquema congelados | BE-F4-001 … BE-F4-008 | 13 | API congelada, sem tag |
| F5 Dashboards e v1.0 | achado ligado ao trace, evidência como métrica, stack local de observabilidade, demonstração dos 22 códigos, dashboards do Grafana com teste estático e ao vivo, investigação do p99 do trace, exemplos dos três códigos de trace, local de `rt.sched_latency` corrigido na raiz, p99 de `rt.sched_latency` só com as esperas do programa, CPU por sessão do resumo do trace reduzida, publicação | BE-F5-001 … BE-F5-015 | 25 | **v1.0.0** |

Total: 75 tarefas, 135 pessoas-dia. As estimativas não têm histórico de execução por trás.

## 3. Épicos por fase

| Épico | Fase | Tarefas | RFCs |
|---|---|---|---|
| E0.1 Repositório e CI | F0 | BE-F0-001, BE-F0-002 | RFC-0001 |
| E0.2 Modelo e análise | F0 | BE-F0-003 … BE-F0-007 | RFC-0003, RFC-0011 |
| E0.3 Banco de ensaio | F0 | BE-F0-008 | RFC-0003 |
| E0.4 Texto humanizado | F0 | BE-F0-009 | RFC-0015 |
| E1.1 Coletor | F1 | BE-F1-001 … BE-F1-004 | RFC-0002 |
| E1.2 Detectores de CPU | F1 | BE-F1-005 … BE-F1-007 | RFC-0004 |
| E1.3 Detectores de memória | F1 | BE-F1-008, BE-F1-009 | RFC-0005 |
| E1.4 Detectores de concorrência | F1 | BE-F1-010 … BE-F1-013 | RFC-0006 |
| E1.5 Detectores de I/O e API de topo | F1 | BE-F1-014, BE-F1-015 | RFC-0007, RFC-0001 |
| E1.6 Mutation testing | F1 | BE-F1-016 | ADR-0019 |
| E1.7 Exemplos de biblioteca, de sucesso e um por problema | F1 | BE-F1-017, BE-F1-018 | ADR-0020, ADR-0021, RFC-0016 |
| E1.8 Testes ao vivo com Docker | F1 | BE-F1-019 | ADR-0022, RFC-0007 §9 |
| E2.1 HTTP e segurança | F2 | BE-F2-001 … BE-F2-003 | RFC-0009, RFC-0012 |
| E2.2 Página HTML | F2 | BE-F2-004, BE-F2-005, BE-F2-008 | RFC-0010 |
| E2.3 Frameworks | F2 | BE-F2-006, BE-F2-007, BE-F2-009, BE-F2-011, BE-F2-012, BE-F2-010 | RFC-0009, RFC-0016 |
| E3.1 Exportadores | F3 | BE-F3-001 … BE-F3-003 | RFC-0011 |
| E3.2 Flame graph e trace | F3 | BE-F3-004 … BE-F3-007 | RFC-0010, RFC-0008 |
| E3.3 CLI | F3 | BE-F3-008 | RFC-0013 |
| E3.4 OpenTelemetry e publicação | F3 | BE-F3-009 … BE-F3-011 | RFC-0014, RFC-0012, RFC-0003 |
| E4.1 Recursos de maturidade | F4 | BE-F4-001 … BE-F4-004 | RFC-0010, RFC-0003, RFC-0012, RFC-0013 |
| E4.2 Medição e calibração | F4 | BE-F4-005 … BE-F4-008 | RFC-0004 a RFC-0008 |
| E5.1 Achado ligado ao trace e evidência como métrica | F5 | BE-F5-001, BE-F5-002 | RFC-0014, RFC-0017 |
| E5.2 Stack local, exemplo OTLP e demonstração | F5 | BE-F5-003 … BE-F5-005 | RFC-0017, RFC-0016 |
| E5.3 Dashboards e testes | F5 | BE-F5-006 … BE-F5-008 | RFC-0017 |
| E5.4 Documentação, p99 do trace, exemplos de trace, local e p99 de `rt.sched_latency`, custo do resumo do trace e publicação | F5 | BE-F5-009, BE-F5-010, BE-F5-012, BE-F5-013, BE-F5-014, BE-F5-015, BE-F5-011 | RFC-0017, PRJ-09, RFC-0008, RFC-0016, PRJ-08 |

## 4. Gates de saída

| Fase | Gate (todos executáveis) |
|---|---|
| F0 | gates de PRJ-08 §2 verdes; `TopFlat` e `TopCum` conferem com o pprof no perfil gravado; `make record` gera perfis nas duas versões do Go; os 22 códigos têm texto nos dois idiomas (RFC-0015 §9) |
| F1 | os 19 problemas de perfil de PRJ-04 §3.1 a §3.4 (todos menos `conc.low_parallelism`, que é de trace, F3) têm cobaia que dispara e versão corrigida que não dispara, e saem com texto humanizado; cobertura ≥ 98%; mutation testing ≥ 80% em `detector/**` (ADR-0019), conferido na BE-F1-016, depois da tag v0.1.0; taxas do runtime restauradas em todos os caminhos |
| F2 | teste ponta a ponta verde nos sete frameworks; sem autorizador, toda rota devolve 403; página sem URL externa |
| F3 | os quatro formatos baixados por HTTP e validados; DOCX aberto nos três leitores (registro manual); módulo raiz sem dependência de PDF nem de OpenTelemetry; telemetria conferida contra o catálogo de RFC-0014 §3 |
| F4 | nenhum "a medir" em PRJ-09 §2; serviço de referência sem problema `high`; suíte verde em todas as versões suportadas do Go; `make apicheck` verde |
| F5 | teste estático dos dashboards verde com os 22 códigos cobertos, M3 incluído; `examples/otel-demo` dispara os 22 códigos; `make live` verde com todo painel recebendo dado, sintético e real (T14), e o exemplar do achado apontando para o trace; *gauges* de evidência só com atributos da lista fechada (RFC-0014 T14); Δ p99 de `uso-trace` ≤ 10% em cinco rodadas com deriva controlada, ou decisão do owner registrada em PRJ-09 §2 (BE-F5-010); os 22 códigos têm `problem-*` com par `-fixed` (RFC-0016 §9 T1, BE-F5-012 e BE-F5-013); `rt.sched_latency` com local na função da carga e `-fixed` sem achado em 10 execuções seguidas (BE-F5-013); a correção antiga do exemplo (2 trabalhadores em 2 P) avaliada e sem `rt.sched_latency` em 30 execuções seguidas, com o p99 só das esperas do programa (BE-F5-014); `tracex.Summarize` com `sec/op` e `allocs/op` menores no `benchstat`, por benchmark, em ao menos metade da parte alvo medida na linha de base, e o `Summary` igual ao golden em todos os traces gravados (BE-F5-015); nenhum `[não verificado]` de RFC-0017 sem resolução em §10.1 |

## 5. Marcos

Um marco é uma versão publicada. A tarefa da coluna "Fechado por" é a única com `Marco:` preenchido. O MS-04 passou da BE-F4-008 para a BE-F5-011 em 2026-11-29 (ADR-0026 item 10): continua sendo a v1.0.0, e assim ADR-0019 item 4 e PRJ-08 não mudam.

| Marco | Versão | Fechado por | O que libera |
|---|---|---|---|
| MS-01 | v0.1.0 | BE-F1-015 | diagnóstico pela API Go (`Run`, `Analyze`) com saída JSON; 19 detectores |
| MS-02 | v0.2.0 | BE-F2-010 | página HTML e API HTTP em `net/http`, chi, gin, echo, fiber v3, fiber v2 e fasthttp |
| MS-03 | v0.3.0 | BE-F3-011 | exportação em CSV, DOCX e PDF; flame graph; trace; CLI de análise; integração com OpenTelemetry |
| MS-04 | v1.0.0 | BE-F5-011 | API e esquema do relatório estáveis (congelados na BE-F4-008); dashboards do Grafana e stack local de referência (ADR-0026) |

## 6. Caminho crítico

BE-F0-004 → BE-F0-005 (atribuição ao quadro do usuário) → BE-F0-008 (banco de ensaio) → detectores da F1 → BE-F1-015. Se a atribuição de linha falhar em casos reais (PRJ-11/R-DET-04), todos os detectores são afetados; por isso ela é provada antes de qualquer detector.

## 7. Riscos do plano

| Risco | Onde aparece | Resposta |
|---|---|---|
| DOCX mínimo não abre bem num leitor | BE-F3-002 | a tarefa pode concluir pela troca de abordagem, registrando novo ADR que substitui o ADR-0010 |
| Leitor de trace instável | BE-F3-005 | degradação já desenhada (RFC-0008 §5 R5); os três detectores de trace podem sair da v0.3.0 sem bloquear o marco |
| Detector com falso positivo persistente | F1, BE-F4-006 | rebaixar a confiança padrão ou tirar da lista padrão; nunca esconder a evidência |
| Cobaia de travamento lento demais para o limite de 30 s | BE-F1-012 | limiar reduzido por opção no teste; caso real só com tag `integration` |
| Demonstração dos 22 códigos passa de 30 s com `-race`, ou um código não dispara junto dos outros | BE-F5-005 | medir na tarefa; acima de 30 s, a demonstração vira exemplo próprio e a decisão volta ao orquestrador; código que não dispara é furo registrado em RFC-0017 §10.1 antes de fechar |
| p99 do trace não cai a 10% e a causa está no runtime (`runtime/trace`), fora do alcance da biblioteca | BE-F5-010 | registrar o perfil e a hipótese em RFC-0008 §10.1 e levar ao owner a decisão em PRJ-09 §2, sem segurar a v1.0.0 por medida que a biblioteca não controla sem decisão dele |
| Exemplo de trace passa de 30 s com `-race` | BE-F5-012, BE-F5-013 | medir o tempo de cada binário de teste; acima de 30 s a tarefa para e volta ao orquestrador |
| O local de `rt.sched_latency` pela pilha das esperas prontas cai fora da função da carga, ou o `-fixed` do `oversub` continua disparando | BE-F5-013 | sondar os quadros das esperas prontas nos traces gravados antes de mover o marcador; 10 execuções seguidas de cada versão; local fora da carga ou `-fixed` com achado param a tarefa e voltam ao orquestrador, sem afrouxar o teste para conferir só o código |
| A correção antiga do `oversub` continua disparando sem as goroutines do runtime, ou cai em `not_evaluated` por falta de amostras do programa | BE-F5-014 | sondar as goroutines das esperas acima de 10 ms e o N de cada execução antes de mudar código; 30 execuções no host e 10 por cota de CPU em Docker; achado ou `not_evaluated` no host param a tarefa e voltam ao orquestrador, sem mudar limiar nem piso de amostras |
| Teste ao vivo da stack passa de 30 s ou um nome de backend difere do previsto | BE-F5-008 | subida no `TestMain`, fora do alarme (ADR-0022 item 7); nome conferido no backend e registrado em RFC-0017 §10.1 antes de mexer no painel |
