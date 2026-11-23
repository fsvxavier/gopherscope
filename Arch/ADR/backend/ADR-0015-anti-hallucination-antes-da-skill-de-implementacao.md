# ADR-0015 — Skill `anti-hallucination` antes de escolher a skill de implementação

- **Status:** 🟡 Proposto (complementa `AGENTS.md` §5; não altera ADR anterior)
- **Data:** 2026-11-23
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** ADR de mesmo tema do projeto de origem, enviado pelo owner como exemplo em 2026-11-23
- **Referências:** ADR-0014 · `AGENTS.md` §1, §3 e §5 · `Arch/Plano/README.md` §9 · `.claude/skills/` · PRJ-12

## Contexto

`AGENTS.md` §5 manda todo subagente procurar a skill necessária em `.claude/skills/**/*` antes de agir. Escolher a skill de memória, sem conferir o que existe na pasta, é fonte de alucinação: skill inexistente, nome errado, regra inventada.

Neste projeto o risco é maior que a média: o produto depende de assinaturas exatas do runtime do Go, de `runtime/pprof`, de `golang.org/x/exp/trace`, dos conversores de cada framework e da API do OpenTelemetry, e várias mudaram entre versões recentes (PRJ-12 §2). O owner pediu o uso das skills `brainstorming`, `find-skills`, `anti-hallucination` e `engenheiro-senior-golang`.

## Decisão

1. Todo agente (orquestrador e subagentes), antes de definir qual skill usar, invoca a skill `/anti-hallucination`.
2. Só depois pesquisa `.claude/skills/**/*` do repositório, lê o `SKILL.md` aplicável e **define a skill no momento de implementar** a tarefa, não antes. Nenhuma skill é presumida: a escolha cita o caminho do `SKILL.md` lido.
3. O orquestrador, ao delegar, manda o subagente cumprir os itens 1 e 2; citar a skill esperada no pedido continua permitido, mas o subagente a confirma na pasta.
4. A mesma disciplina vale para API: assinatura de função do Go ou de biblioteca só entra no código depois de conferida com `go doc` na versão fixada no `go.mod` (`AGENTS.md` §3). O que o acervo marca como `[não verificado]` é conferido na tarefa e registrado em §10.1 do RFC.
5. Na entrega, o agente informa a skill `anti-hallucination` invocada e a skill de implementação escolhida (caminho), ou que nenhuma se aplicou.

## Consequências

- **Positivas:** a escolha de skill e de API passa a ter evidência (caminho lido, saída de `go doc`) em toda entrega.
- **Negativas / custos:** uma chamada a mais por agente no início do trabalho.
- **Impacto em outros documentos:** `AGENTS.md` §5 e o cabeçalho "Para agentes executores" de cada arquivo de `Tarefas/` passam a citar esta decisão.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — é regra de processo.
- **Gatilhos:** a skill `anti-hallucination` deixar de existir em `.claude/skills/` ou mudar de nome.
