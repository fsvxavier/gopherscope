# Arch — acervo de documentação do GopherScope

Esta pasta (`Arch/`) é o **acervo** do GopherScope: a fonte única de decisões, desenhos técnicos,
modelo de dados e plano de implementação. Ele é escrito para ser **consumido por agentes de IA**
que vão construir a biblioteca, e por humanos que revisam o trabalho. Todo texto é em pt-BR;
identificadores de código, códigos de problema, campos e rotas ficam em inglês.

Cada fato vive num único documento. Os demais apontam para ele pelo **ID**.

A estrutura segue o modelo de acervo do projeto de origem, com as adaptações registradas no ADR-0014.

## Estado

**Linha de base v0.1, proposta em 2026-11-22.** Todos os ADRs estão como `proposto` e todos os RFCs
como `rascunho`: registram a recomendação depois da pesquisa (PRJ-12) e esperam a confirmação do
owner. Nenhuma linha de código foi escrita.

## Ordem de leitura

0. `README.md` da raiz — resumo do projeto e por onde começar.
1. `Arch/README.md` (este arquivo) — estrutura, autoridade, IDs, validadores.
2. `AGENTS.md` (raiz) — regras para quem executa o Plano.
3. `Arch/Projeto/` — o quê e o porquê (`PRJ-NN`). Comece por PRJ-04, o catálogo de problemas.
4. `Arch/ADR/` — decisões (`ADR-NNNN`).
5. `Arch/RFC/` — desenho implementável de cada subsistema (`RFC-NNNN`).
6. `Arch/DER/` — modelo de dados do relatório (`DER-NN`).
7. `Arch/Plano/` — roadmap e tarefas ordenadas.
8. `Arch/Runbooks/` — guias de diagnóstico, um por problema do catálogo.

`Arch/Diagramas/` e `Arch/Concorrentes/` são apoio: consulte quando um documento acima os citar.

## Regra de autoridade

```
ADR > RFC > DER > Projeto > Plano
```

Como cada fato vive num único lugar, a regra só vale para **conflito acidental**, e conflito é bug
do acervo: corrija o documento de menor autoridade e registre a correção. Nunca "interprete" um
conflito em silêncio.

## Estrutura

<!-- check-ids:off -->
```
gopherscope/
├── README.md, AGENTS.md, CLAUDE.md   # entrada: resumo do projeto e regras dos agentes
├── PRD*.md, Architecture*.md         # sínteses do acervo (en, pt-BR, es-ES)
├── PLANO_STATUS.md                   # tarefas concluídas e marcos fechados
└── Arch/
    ├── README.md                     # este arquivo
    ├── _meta/ids.tsv                 # ID \t caminho (relativo a Arch/) \t título
    ├── _tools/check_ids.py           # IDs citados existem; arquivos registrados existem
    ├── Projeto/       PRJ-00_INDEX.md, PRJ-01..12
    ├── ADR/           README.md, TEMPLATE.md, backend/ADR-NNNN-*.md
    ├── RFC/           README.md, TEMPLATE.md, RFC-NNNN-*.md
    ├── DER/           DER-01, DER-02
    ├── Diagramas/     README.md, c4/, sequencia/, estados/, er/
    ├── Concorrentes/  CMP-01..07, 00_MATRIZ.md, 99_IMPLICACOES.md
    ├── Plano/         README.md, check_order.py, check_tarefas.py, extras.md,
    │                  Backend/{roadmap.md, next_steps.md, next_steps/F0..F4.md, Tarefas/F0..F4/}
    └── Runbooks/      README.md (índice e modelo), Backend/<slug>.md
```
<!-- check-ids:on -->

**Caminhos.** Caminho entre crases (`Arch/Plano/...`) é relativo à raiz do repositório, e os
validadores rodam dessa raiz. Link Markdown é relativo ao arquivo que o contém. Os caminhos de
`Arch/_meta/ids.tsv` são relativos a `Arch/`.

## Convenções de ID

IDs são estáveis e citáveis em tarefa, PR e commit. Todo ID citado em qualquer `.md` precisa existir.

<!-- check-ids:off -->
| Prefixo | Exemplo | Onde |
|---|---|---|
| `ADR-NNNN` | `ADR-0005` | ADR |
| `RFC-NNNN` | `RFC-0006` | RFC |
| `DER-NN` | `DER-02` | DER |
| `PRJ-NN` | `PRJ-04` | Projeto |
| `BE-Fx-NNN` | `BE-F1-011` | Tarefa do plano |
| `MS-NN` | `MS-02` | Marco (versão publicada) |
| `CMP-NN` | `CMP-03` | Dossiê de ferramenta relacionada |
<!-- check-ids:on -->

IDs compostos, declarados dentro de um documento e não validados por máquina: requisito
`PRJ-03/FR-NNN`, problema `PRJ-04/P-<área>-NN`, risco `PRJ-11/R-<área>-NN`, verificação
`PRJ-12 §2 Vn`, regra `RFC-NNNN §5 Rn` e teste `RFC-NNNN §9 Tn`.

Registro: `Arch/_meta/ids.tsv`, uma linha por ID (`ID<TAB>caminho<TAB>título`). ADR, RFC, DER, PRJ
e CMP **precisam** estar no registro. Tarefas e marcos se autodeclaram pelo cabeçalho
(`### BE-Fx-NNN — …`) ou por linha de tabela iniciada por `| MS-NN` no roadmap.

Decisão futura sem documento aparece como "ADR a propor (<tema>)". Trechos que **exemplificam** a
convenção ficam entre `<!-- check-ids:off -->` e `<!-- check-ids:on -->`. Blocos de código cercados
são ignorados pelos validadores.

## Validadores

Três scripts, só com Python 3 (biblioteca padrão), copiados do acervo de origem com o ajuste de
prefixos. Devem estar verdes antes de qualquer commit no acervo.

```bash
python3 Arch/_tools/check_ids.py Arch
python3 Arch/Plano/check_order.py Arch/Plano/Backend
python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend
```

O acervo de origem tem também validadores de SQL e de DER contra o banco, que não se aplicam aqui
(não há banco). O validador de roteiros por tarefa confere os arquivos de `Plano/Backend/Tarefas/`
(`Arch/Plano/README.md` §9).

## Restrições globais

- pt-BR em todo texto; identificadores de código em inglês.
- Nenhum nome de cliente ou de serviço real em lugar algum do acervo.
- Nada de código de aplicação no acervo. Interfaces aparecem como assinatura dentro de RFC. A exceção são os exemplos curtos de antes e depois nos guias de `Runbooks/` (`Arch/Runbooks/README.md` §1).
- Afirmação sobre API do Go ou de biblioteca aponta para a verificação em PRJ-12 §2, ou traz `[não verificado]`.
- Afirmação sobre outra ferramenta sempre com URL e data de consulta, ou `[não verificado]`.
- Todo limiar de detector tem valor padrão documentado no RFC e é configurável (ADR-0013).
- Diagramas em Mermaid, um por arquivo `.md`.
