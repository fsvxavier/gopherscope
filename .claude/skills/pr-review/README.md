# Skill `/pr-review`

Gera um **relatório de code review detalhado** a partir do link de uma pull request do
GitHub. Roda a skill `/code-review` sobre o diff da PR, enriquece cada achado e produz
três arquivos por execução: **Markdown**, **HTML** (layout _board + sheet_, estilo Azure
DevOps Boards) e o **JSON** dos findings.

Os achados são organizados por **severidade** (Crítico / Alto / Médio / Baixo) e
**prioridade** (P0–P3). Cada achado traz: descrição, impacto, como reproduzir, exemplo de
correção, testes de regressão e validação.

> **Princípio inegociável:** a skill **nunca infere**. Se faltar um dado essencial (ex.:
> a branch base da PR), ela **para com erro claro** em vez de adivinhar.

---

## Uso

```
/pr-review <link-da-PR> [--base <branch>] [--effort <low|medium|high|max>] [--comment]
```

- `<link-da-PR>` — **obrigatório**. Ex.: `https://github.com/dock-tech/docknito/pull/253`.
- `--base <branch>` — opcional; sobrescreve a branch base. **Obrigatório** apenas no
  fallback (ver _Pré-requisitos_).
- `--effort` — opcional; nível de esforço repassado ao `/code-review`. Default: `high`.
- `--comment` — opcional; **posta o `report.md` como comentário na PR** (requer `gh`
  autenticado). Ver _Postagem na PR_.

Exemplo:

```
/pr-review https://github.com/dock-tech/docknito/pull/253
/pr-review https://github.com/dock-tech/docknito/pull/253 --base develop --effort max
/pr-review https://github.com/dock-tech/docknito/pull/253 --comment
```

---

## Pré-requisitos

| Requisito                                   | Por quê                                                                                       | Obrigatório?                              |
| ------------------------------------------- | --------------------------------------------------------------------------------------------- | ----------------------------------------- |
| **git** com acesso ao `origin` do repo      | Baixar o diff da PR via `git fetch origin pull/<N>/head` — funciona **sem token** de API      | Sim                                       |
| Estar **dentro do repositório git** da PR   | O fetch usa o `origin` local                                                                  | Sim                                       |
| **Python 3.12** (stdlib, inclui `zoneinfo`) | Rodar o `build_report.py` que monta os relatórios                                             | Sim                                       |
| Skill **`/code-review`** disponível         | É o motor de análise reusado pela `/pr-review`                                                | Sim                                       |
| **`gh` (GitHub CLI) autenticado**           | Descobrir a **branch base**/título automaticamente; **obrigatório** para postar (`--comment`) | Recomendado (obrigatório com `--comment`) |

### Sobre a branch base (sem inferência)

1. A skill tenta `gh pr view <N> --json baseRefName,title,url`.
2. Se o `gh` responder → usa a `baseRefName` retornada.
3. Se o `gh` **falhar** (não autenticado/erro) **e** você **não** passar `--base` → a skill
   **aborta** pedindo `--base <branch>`. Ela nunca assume `master`/`develop`.
4. `--base`, quando informado, sempre tem prioridade.

> Não é necessário `gh` autenticado para o diff — só o `git` resolve isso. O `gh` serve
> apenas para descobrir a base/título automaticamente.

---

## O que a skill faz (pipeline)

1. **Parse** do link → `owner/repo/número`.
2. **Resolve a branch base** (`gh` → senão exige `--base`).
3. **Fetch + diff** da PR via git puro:
   `git fetch origin pull/<N>/head:pr-<N>` e `git diff <BASE>...pr-<N>` (três pontos =
   diff desde o _merge-base_, sem poluir com commits que entraram na base depois).
4. **Roda `/code-review`** (effort configurável) sobre esse diff.
5. **Enriquece** cada achado confirmado no schema padronizado; refutados viram apêndice de
   descartados.
6. **Monta** um `findings.json` (fonte única de MD + HTML).
7. **Gera os relatórios** via `build_report.py`.
8. **Posta na PR** (somente se `--comment`) via `post_comment.py`.
9. **Limpa** a branch temporária e reporta os caminhos.

---

## Saída

O report é **sempre** gravado no repositório base aberto (o que está aberto na sessão/IDE,
ex.: o spine), ancorado em `$BASE_REPO = git rev-parse --show-toplevel` capturado antes de
qualquer `cd`/worktree — nunca dentro de um subprojeto ou worktree usado só para pegar o
diff. Cada execução cria uma **pasta autocontida** por timestamp (hora local
America/Sao_Paulo):

```
$BASE_REPO/docs/pr-review/
└── <repo>/                           # nome do repositório (de pr.url)
    └── <N>/                          # número da PR
        └── AAAA-MM-DD_HH-MM-SS/       # timestamp da execução
            ├── report.md
            ├── report.html
            └── findings.json         # findings daquela rodada
```

Execuções diferentes **não se sobrescrevem** — cada uma é uma pasta nova.

---

## Postagem na PR (`--comment`)

Com `--comment`, a skill posta o `report.md` gerado como **um comentário de conversa** na
PR (via `post_comment.py`, que usa `gh pr comment`).

- **Requer `gh` autenticado.** Se `--comment` for passado e o `gh` não estiver
  disponível/autenticado, a skill **falha com erro claro** — não silencia nem tenta outro
  caminho.
- Se o markdown exceder o limite do GitHub (~65.536 caracteres), é **dividido
  automaticamente** em partes sequenciais (`parte i/N`), cada uma dentro do limite.
- Sem `--comment`, nada é postado.

Uso standalone do postador (útil para `--dry-run`):

```bash
python3 .claude/skills/pr-review/scripts/post_comment.py \
  --repo dock-tech/docknito --pr 253 \
  --body-file docs/pr-review/docknito/253/<timestamp>/report.md \
  [--limit 65000] [--dry-run]
```

---

## Schema de cada achado (fonte única MD + HTML)

```json
{
  "id": "C1",
  "titulo": "frase curta do defeito",
  "severidade": "Crítico | Alto | Médio | Baixo",
  "prioridade": "P0 | P1 | P2 | P3",
  "estado": "Confirmado | Latente",
  "origem": "ângulo/agente que sinalizou",
  "area": "arquivo:linha",
  "descricao": "detalhamento técnico do problema",
  "impacto": "o que quebra, para quem, em qual ambiente/config",
  "como_reproduzir": "passos ou entrada/estado que dispara o defeito",
  "exemplo_correcao": "trecho de código corrigindo (texto puro)",
  "testes_regressao": "testes que garantem que o defeito não volta",
  "validacao": "evidência de que é real (repro, contexto de deploy, leitura de código)"
}
```

- **Severidade** (impacto técnico): Crítico → falha/segurança/produção; Alto → bug de
  correção alcançável; Médio → resiliência/eficiência sob falha; Baixo → latente/robustez.
- **Prioridade** (urgência) — default por severidade (Crítico→P0 · Alto→P1 · Médio→P2 ·
  Baixo→P3), ajustável quando a urgência real divergir.

---

## Estrutura da skill

```
.claude/skills/pr-review/
├── SKILL.md                    # orquestração (passos 1–8)
├── README.md                   # este arquivo
├── assets/
│   ├── report-template.html    # template board + sheet (data-driven)
│   └── report-template.md      # template markdown
└── scripts/
    ├── build_report.py         # injeta o JSON nos templates → report.md/html + findings.json
    ├── post_comment.py         # posta o report.md na PR via gh (com split por tamanho)
    ├── test_build_report.py    # testes do build (rodam sem pytest)
    ├── test_post_comment.py    # testes do split de postagem
    └── example_findings.json   # fixture/exemplo do schema
```

### `build_report.py` (uso standalone)

```bash
python3 .claude/skills/pr-review/scripts/build_report.py \
  --findings <findings.json> \
  --template-html .claude/skills/pr-review/assets/report-template.html \
  --template-md   .claude/skills/pr-review/assets/report-template.md \
  --out-dir docs/pr-review \
  --effort high \
  [--now 2026-07-02T15:30:00]     # override do timestamp (determinístico, p/ testes)
```

Falha explicitamente se sobrar qualquer placeholder ou se uma severidade for inválida.

### Testes

```bash
python3 .claude/skills/pr-review/scripts/test_build_report.py
python3 .claude/skills/pr-review/scripts/test_post_comment.py
```

Cobrem: substituição de placeholders, contagens, injeção segura do JSON no HTML,
severidade/campo inválidos (devem levantar), a estrutura de saída
`<repo>/<N>/<timestamp>/{report.md,report.html,findings.json}` e o split de postagem (preserva o
conteúdo e respeita o limite do GitHub).

---

## Fora de escopo

- Comentários inline por linha (a postagem é um único comentário de conversa com o report).
- Provedores além do GitHub (GitLab/Bitbucket).
- Disparo automático por CI — a invocação é manual.
