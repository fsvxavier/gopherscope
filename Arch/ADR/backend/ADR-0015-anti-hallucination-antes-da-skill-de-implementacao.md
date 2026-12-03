# ADR-0015 — Skill `anti-hallucination` antes de escolher a skill de implementação

- **Status:** ✅ Aceito (owner, 2026-11-25; complementa `AGENTS.md` §5; não altera ADR anterior)
- **Data:** 2026-11-23
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** ADR de mesmo tema do projeto de origem, enviado pelo owner como exemplo em 2026-11-23
- **Referências:** ADR-0014 · `AGENTS.md` §1, §3 e §5 · `Arch/Plano/README.md` §9 · `.claude/skills/` · PRJ-12
- **Nota de revisão (2026-11-25, escopo ampliado):** a versão mais nova do ADR de origem amplia a regra: a skill de verificação vale do início à entrega, não só antes da escolha da skill. Este ADR, ainda proposto, foi ajustado no mesmo sentido (itens 1, 6 e 7). O título continua o mesmo para não quebrar citações.
- **Nota de revisão (2026-12-02, estado):** "ainda proposto", na nota anterior, descreve o ADR no momento do ajuste, antes da aceitação pelo owner no mesmo dia. O estado vigente é o do campo Status: aceito. Esta nota só esclarece o texto; a decisão não muda (ressalva B1 da revisão do PR #110).

## Contexto

`AGENTS.md` §5 manda todo subagente procurar a skill necessária em `.claude/skills/**/*` antes de agir. Escolher a skill de memória, sem conferir o que existe na pasta, é fonte de alucinação: skill inexistente, nome errado, regra inventada.

Neste projeto o risco é maior que a média: o produto depende de assinaturas exatas do runtime do Go, de `runtime/pprof`, de `golang.org/x/exp/trace`, dos conversores de cada framework e da API do OpenTelemetry, e várias mudaram entre versões recentes (PRJ-12 §2). O owner pediu o uso das skills `brainstorming`, `find-skills`, `anti-hallucination` e `engenheiro-senior-golang`.

## Decisão

1. Todo agente (orquestrador e subagentes) invoca a skill `/anti-hallucination` no início de qualquer trabalho, antes de qualquer outra ação, inclusive antes de definir qual skill usar, e a mantém em vigor até a entrega. Não há tarefa pequena demais para dispensá-la.
2. Só depois pesquisa `.claude/skills/**/*` do repositório, lê o `SKILL.md` aplicável e **define a skill no momento de implementar** a tarefa, não antes. Nenhuma skill é presumida: a escolha cita o caminho do `SKILL.md` lido.
3. O orquestrador, ao delegar, manda o subagente cumprir os itens 1 e 2; citar a skill esperada no pedido continua permitido, mas o subagente a confirma na pasta.
4. A mesma disciplina vale para API: assinatura de função do Go ou de biblioteca só entra no código depois de conferida com `go doc` na versão fixada no `go.mod` (`AGENTS.md` §3). O que o acervo marca como `[não verificado]` é conferido na tarefa e registrado em §10.1 do RFC.
5. Na entrega, o agente informa a skill `anti-hallucination` invocada e a skill de implementação escolhida (caminho), ou que nenhuma se aplicou, e o que ficou sem conferência.
6. **Conferir antes de afirmar, não só antes de codar.** Conteúdo de arquivo e estrutura do repositório são conferidos lendo o arquivo; comportamento do código, lendo e rastreando ou executando; versões, números e fatos externos, na fonte oficial ou por busca, com a fonte citada em PRJ-12. O que não pôde ser conferido sai marcado `[não verificado: <o quê>]`, nunca como fato.
7. **Texto do relatório também.** Todo número ou afirmação nos guias de `Arch/Runbooks/Backend/` e no catálogo de textos (RFC-0015) sobre o comportamento do runtime do Go tem fonte em PRJ-12 ou vem marcado `[não verificado]`.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Exigir a skill só antes da escolha da skill de implementação (primeira versão deste ADR) | Cobre um único momento; código, fatos e descrições do repositório continuam sujeitos a erro de memória. |
| Deixar a conferência a critério do agente | O agente não sabe de antemão onde vai errar; a regra sem exceção elimina a decisão de "quando conferir". |
| Conferir só na revisão | O erro já foi escrito e às vezes já orientou outras decisões; corrigir na revisão custa mais que conferir antes. |

## Consequências

- **Positivas:** a escolha de skill e de API passa a ter evidência (caminho lido, saída de `go doc`) em toda entrega.
- **Negativas / custos:** uma chamada a mais por agente no início do trabalho.
- **Impacto em outros documentos:** `AGENTS.md` §5 e o cabeçalho "Para agentes executores" de cada arquivo de `Tarefas/` passam a citar esta decisão.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — é regra de processo.
- **Gatilhos:** a skill `anti-hallucination` deixar de existir em `.claude/skills/` ou mudar de nome.
