# ADR-0019 — Mutation testing com gremlins em `analysis` e `detector/**`, com gate bloqueante só nos detectores

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-25
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** ADR de mesmo tema do projeto de origem (mutation testing com gate nos pacotes críticos), adaptado: lá o pacote crítico é o que calcula dinheiro; aqui é o que decide se um problema existe
- **Referências:** ADR-0004, ADR-0005, ADR-0013, ADR-0017 · PRJ-08 §2, §3 · RFC-0003 · RFC-0004 a RFC-0008 · `AGENTS.md` §2, §3

## Contexto

Cobertura de 98% (PRJ-08 §2) prova que a linha rodou, não que o teste conferiu o resultado. No GopherScope o erro que mais custa é silencioso: um detector que compara com `>` onde a regra diz `>=`, ou um limiar lido com a unidade errada, continua passando nos testes de "dispara" e "não dispara" e só falha no caso do limiar exato. PRJ-08 §3 já exige esse terceiro caso; mutation testing mede se ele e os demais asserts realmente pegam a troca.

O mutador de fronteira de condicional (troca `<` por `<=` e afins) ataca exatamente a forma das regras de RFC-0004 a RFC-0008, todas escritas como "dispara quando X passa de `limiar`".

## Decisão

1. **Ferramenta.** go-gremlins (`github.com/go-gremlins/gremlins`), versão fixada no CI. A versão e os nomes exatos dos mutadores e opções são conferidos na tarefa que liga o job `[não verificado: versão atual, nomes dos mutadores e chaves do .gremlins.yaml]`.
2. **Nunca no `go.mod`.** A ferramenta é instalada pelo CI com `go install <módulo>@<versão>`; não entra como dependência nem como diretiva `tool` em nenhum módulo do repositório (`AGENTS.md` §3: dependência nova no módulo raiz só por ADR, e este ADR não a autoriza).
3. **Escopo da execução.** `analysis/**` (atribuição ao quadro do usuário e diferença entre retratos, ADR-0005) e `detector/**`, configurado em `.gremlins.yaml` na raiz. Excluídos: arquivos de teste, `render/**`, `httpapi/**`, `exporters/**`, `integrations/**` e os adaptadores, onde a maior parte dos mutantes é equivalente.
4. **Gate bloqueante só em `detector/**`.** Eficácia mínima de 80% até MS-03 e 90% a partir de MS-04 (v1.0.0). `analysis/**` gera relatório informativo (eficácia por pacote e sobreviventes), anexado à entrega de cada marco; pode ser promovido a bloqueante por nota de revisão neste ADR.
5. **Mutadores.** Fronteira de condicional, negação de condicional, aritmética básica, incremento e decremento, inversão de negativos.
6. **Execução agendada.** Job diário no CI, por pacote em paralelo, com orçamento de 90 minutos; não roda por PR. Saída em JSON, guardada como artefato do job.
7. **Sobrevivente se trata, não se silencia.** Todo sobrevivente em `detector/**` vira teste novo ou é registrado como mutante equivalente, com o motivo, num comentário no próprio teste do detector.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Só cobertura de linha | Não distingue teste que confere o resultado de teste que só executa o código. |
| Gate em todos os pacotes | Renderização, exportação e HTTP geram muitos mutantes equivalentes; o gate fica caro e ruidoso. |
| Rodar por PR | Custo de CPU alto para cada mudança; o job diário pega a regressão a tempo. |
| Ferramenta como diretiva `tool` no `go.mod` | Põe dependência no módulo raiz, contra `AGENTS.md` §3 e PRJ-05 §3. |

## Consequências

- **Positivas:** os testes de detector passam a provar o limiar exato, não só os extremos; regra mal transcrita do RFC aparece antes do usuário.
- **Negativas / custos:** um job diário a mais no CI; triagem de sobreviventes em cada tarefa de detector.
- **Neutras:** nenhuma mudança em código de produção nem nas dependências dos módulos.
- **Impacto em outros documentos:** PRJ-08 §2 ganha a linha do gate. Não há tarefa na fila que ligue o job: depois do aceite, o owner decide se entra como passo de uma tarefa existente de CI ou como tarefa nova em F4, com o arquivo de `Tarefas/` correspondente.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — é um job de CI, sem efeito no código entregue.
- **Gatilhos:** (a) o job passar do orçamento de 90 minutos por três dias seguidos; (b) o go-gremlins ficar sem manutenção ou sem suporte à versão mínima do Go (ADR-0012).
