# ADR-0014 — A documentação segue o modelo de acervo do projeto de origem

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0015 · `Arch/README.md` · `AGENTS.md` · `Arch/Plano/README.md` · PRJ-00
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.
- **Nota de revisão (2026-11-25, nome):** a pedido do owner, o acervo não cita o nome do projeto de origem; o arquivo foi renomeado para `ADR-0014-acervo-no-modelo-de-referencia.md`. A decisão não muda.
- **Nota de revisão (2026-11-23, tarefas):** a pedido do owner, o Plano passa a trazer um arquivo por tarefa em `Plano/Backend/Tarefas/F<n>/<ID>.md` desde a linha de base, com o validador `check_tarefas.py` (item 4). Antes, esses arquivos seriam escritos quando cada fase abrisse.

## Contexto

O owner determinou que os arquivos Markdown sigam exclusivamente a estrutura do projeto de origem: acervo em `Arch/`, um fato por documento, IDs estáveis, regra de autoridade, validadores e Plano em fila ordenada, executável por agentes que leem um documento por vez.

O projeto de origem é um SaaS com banco de dados, frontend em outro repositório e implantação por região. O GopherScope é uma biblioteca. Parte da árvore não tem o que guardar aqui, e isso precisa ficar decidido para ninguém criar pasta vazia nem inventar conteúdo.

## Decisão

1. **Mesma árvore.** `Arch/` com `Projeto/`, `ADR/`, `RFC/`, `DER/`, `Diagramas/`, `Concorrentes/`, `Plano/`, `Runbooks/`, `_meta/` e `_tools/`; na raiz, `README.md`, `AGENTS.md`, `CLAUDE.md`, `PRD.md`, `Architecture.md` e `PLANO_STATUS.md`.
2. **Mesmos modelos.** ADR no formato dos exemplos do owner (cabeçalho com Status, Data, Decisores, Origem e Referências, notas de revisão, Contexto, Decisão numerada, Estrutura de pastas quando cabe, Alternativas em tabela, Consequências e Reversibilidade); RFC com dez seções fixas e `10.1 Revisões registradas`; tarefa no modelo de `AGENTS.md` §4; guia de diagnóstico em nove seções.
3. **Mesma autoridade.** Em conflito vale `ADR > RFC > DER > Projeto > Plano`. Todo ID fica em `Arch/_meta/ids.tsv`.
4. **Mesmos validadores.** `check_ids.py`, `check_order.py` e `check_tarefas.py`, copiados do projeto de origem e adaptados só nos padrões de ID. Rodam no CI (`make acervo-check`).
5. **Uma trilha só.** `Plano/Backend/`, com tarefas `BE-Fx-NNN`, fila em `next_steps.md` e `next_steps/F<n>.md`, e um arquivo por tarefa em `Tarefas/F<n>/<ID>.md`. Não há trilha de frontend: a página é gerada pela biblioteca (ADR-0009).
6. **`DER/` descreve o modelo do relatório,** não tabelas SQL. Não há `infrastructure/` nem validadores de SQL.
7. **Dossiês `CMP-NN`,** sem país, em `Concorrentes/`.
8. **`Runbooks/Backend/` traz um guia por problema do catálogo,** em vez de um por alerta.
9. **Marcos `MS-NN` são versões publicadas,** não contratos com frontend.
10. **Idioma.** Documentos e interação em pt-BR; identificadores, códigos de problema, campos e rotas em inglês.

## Estrutura de pastas

A árvore do acervo (§1, §5 a §8):

```
gopherscope/
├── README.md  AGENTS.md  CLAUDE.md  PRD.md  Architecture.md  PLANO_STATUS.md
└── Arch/
    ├── README.md                  # estrutura, autoridade e IDs
    ├── _meta/ids.tsv              # registro de IDs (§3)
    ├── _tools/check_ids.py        # (§4)
    ├── Projeto/                   # PRJ-00 … PRJ-12
    ├── ADR/
    │   ├── README.md  TEMPLATE.md
    │   └── backend/ADR-NNNN-<slug>.md
    ├── RFC/                       # RFC-NNNN-<slug>.md, README.md, TEMPLATE.md
    ├── DER/                       # modelo de dados do relatório (§6)
    ├── Diagramas/{c4,sequencia,estados,er}/
    ├── Concorrentes/              # 00_MATRIZ, CMP-NN, 99_IMPLICACOES (§7)
    ├── Plano/
    │   ├── README.md  extras.md  check_order.py  check_tarefas.py
    │   └── Backend/
    │       ├── roadmap.md         # fases, épicos, gates e marcos (§9)
    │       ├── next_steps.md      # índice e esqueleto da fila
    │       ├── next_steps/F<n>.md # bloco completo de cada tarefa
    │       └── Tarefas/F<n>/<ID>.md   # execução passo a passo (§5)
    └── Runbooks/
        ├── README.md
        └── Backend/<problema>.md  # um guia por problema do catálogo (§8)
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Estrutura enxuta (`docs/` com poucos arquivos) | Contraria a instrução do owner e perde IDs, autoridade e validadores. |
| Copiar também `infrastructure/` e a trilha de frontend | Não há o que pôr nelas; pasta vazia vira convite a inventar conteúdo. |
| Escrever os arquivos de `Tarefas/` só quando cada fase abrir | Era a proposta inicial; o owner pediu as tarefas separadas desde a linha de base. |

## Consequências

- **Positivas:** mesma forma de trabalhar nos dois projetos; agentes já conhecem o modelo; toda tarefa nomeia arquivos e seções exatas.
- **Negativas / custos:** acervo extenso para um projeto que começa; os arquivos de tarefa das fases distantes vão precisar de revisão quando os RFCs forem revisados.
- **Neutras:** as convenções de ambiente do projeto de origem que não se aplicam (proxy de contexto, Atlas) não foram trazidas (`AGENTS.md` §6).
- **Impacto em outros documentos:** `Arch/README.md`; `AGENTS.md`; `Arch/Plano/README.md` §9; `Arch/ADR/TEMPLATE.md`.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta.
- **Gatilhos:** (a) o projeto ganhar interface própria com etapa de build, o que reabre a trilha de frontend; (b) o projeto ganhar armazenamento persistente, o que reabre `infrastructure/`.
