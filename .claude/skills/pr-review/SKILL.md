---
name: pr-review
description: "Use quando o usuário fornecer o LINK de uma pull request do GitHub e quiser um relatório de code review detalhado. Roda a skill /code-review sobre o diff da PR e gera três arquivos (Markdown + HTML no layout board+sheet + JSON dos findings) em docs/pr-review/<repo>/<N>/<timestamp>/, com os achados organizados por severidade e prioridade, cada um com descrição, impacto, reprodução, exemplo de correção, testes de regressão e validação. Opcionalmente, com --comment, posta o report.md como comentário na PR (requer gh autenticado). Não infere nada: se faltar dado inequívoco (ex.: branch base), falha com erro claro."
---

# /pr-review — Relatório de code review de uma PR

Gera relatórios detalhados (MD + HTML) a partir do link de uma PR, reusando o command/prompt
`/code-review` e enriquecendo cada achado confirmado.

**Invocação:** `/pr-review <link-da-PR> [--base <branch>] [--effort <low|medium|high|max>] [--comment]`

- `--comment` — se passado, posta o `report.md` gerado como comentário na PR (ver Passo 8).

Arquivos desta skill (relativos à raiz do repo):

- Template HTML: `.claude/skills/pr-review/assets/report-template.html`
- Template MD: `.claude/skills/pr-review/assets/report-template.md`
- Script de build: `.claude/skills/pr-review/scripts/build_report.py`
- Script de postagem: `.claude/skills/pr-review/scripts/post_comment.py`

**Princípio inegociável: nunca inferir.** Se qualquer dado essencial estiver ambíguo
(branch base, número da PR, acesso ao remoto), pare e peça ao usuário — não adivinhe.

Crie um todo para cada passo abaixo e execute em ordem.

## Passo 0 — Ancorar o repositório base (onde o report é gravado)

O relatório é **sempre** gravado no repositório base aberto — aquele que está aberto na
sessão/IDE quando a skill é invocada — **nunca** dentro de um subprojeto ou worktree que
venha a ser usado para pegar o diff.

Capture a raiz do repo base **antes de qualquer `cd`/worktree**, como caminho absoluto:

```bash
BASE_REPO="$(git rev-parse --show-toplevel)"   # ex.: /Users/.../{Org}}/{spineRepo} (o spine)
```

- Se `git rev-parse --show-toplevel` falhar (não é um repo git) → **pare** e peça ao
  usuário para abrir/rodar a skill de dentro do repositório base.
- Todos os comandos seguintes usam `$BASE_REPO` como âncora: os scripts em
  `$BASE_REPO/.claude/skills/pr-review/...` e a saída em `$BASE_REPO/docs/pr-review/...`.
  Assim, mesmo que os Passos 3–5 rodem dentro de um subprojeto/worktree, o report cai no
  repo base.

## Passo 1 — Parse do link

Extraia `owner`, `repo` e `<N>` (número) da URL
`https://github.com/<owner>/<repo>/pull/<N>`. Se a URL não casar com esse padrão,
**pare** e peça um link válido.

## Passo 2 — Resolver as branches (sem inferência)

1. Tente: `gh pr view <N> --repo <owner>/<repo> --json baseRefName,headRefName,title,url`.
2. Se o `gh` retornar com sucesso → use `baseRefName` como **base** (destino do merge) e
   `headRefName` como **head** (a branch requisitada para merge); guarde `title` e `url`.
3. Se o `gh` falhar (sem auth/erro) **e** o usuário **não** passou `--base` → **pare**
   com a mensagem:
   `"Não consegui obter a branch base via gh (não autenticado?). Rode novamente com --base <branch>."`
   Não assuma `master`/`develop`.
4. Se `--base` foi passado, ele **sempre** tem prioridade sobre o `gh`.
5. Sem `gh`, o `title`/`url`/`headRefName` da PR podem não estar disponíveis: use o `<N>` e a
   própria URL informada; peça o título ao usuário apenas se ele quiser um título específico
   (caso contrário use `"PR #<N>"`). A branch **head** fica `não informado` quando o `gh`
   não a fornece — **não a infira** a partir do ref local `pr-<N>`.

## Passo 3 — Fetch da PR e diff (git puro, não depende de gh autenticado)

```bash
git fetch origin pull/<N>/head:pr-<N>
git diff <BASE>...pr-<N>          # três pontos = diff desde o merge-base(BASE, PR)
```

- Salve o diff num arquivo temporário (ex.: no scratchpad da sessão) — é o escopo do review.
- Se o `git fetch` falhar (PR inexistente / sem acesso ao remoto) → **pare** e reporte.

## Passo 4 — Rodar o `/code-review`

Invoque o command/prompt `/code-review` com o `--effort` escolhido (default `high`) sobre o diff
do Passo 3. Colete o resultado das fases de finders + verificação:

- Achados **CONFIRMED/PLAUSIBLE** → seguem para o enriquecimento (Passo 5).
- Achados **REFUTED** → viram itens de `discarded` (Passo 6), com o motivo da recusa.

## Passo 5 — Enriquecer cada achado confirmado

Para cada achado confirmado, leia o código real (arquivos do worktree/PR) e produza um
objeto no schema padronizado. Seja detalhista e concreto. Dispare subagentes em paralelo
por achado quando forem muitos.

Schema de cada item:

```json
{
  "id": "C1", // sequencial por severidade: C=Crítico, A=Alto, M=Médio, B=Baixo
  "titulo": "frase curta do defeito",
  "severidade": "Crítico | Alto | Médio | Baixo",
  "prioridade": "P0 | P1 | P2 | P3",
  "estado": "Confirmado | Latente", // Latente = real mas não dispara nas configs atuais
  "origem": "ângulo/agente que sinalizou",
  "area": "arquivo:linha[ · arquivo:linha]",
  "descricao": "detalhamento técnico do problema",
  "impacto": "o que quebra, para quem, em qual ambiente/config",
  "como_reproduzir": "passos ou entrada/estado que dispara o defeito",
  "exemplo_correcao": "trecho de código (diff/patch) corrigindo — texto puro, sem markdown fence",
  "testes_regressao": "testes concretos que garantem que o defeito não volta",
  "validacao": "evidência de que é real: repro empírico, contexto de deploy/CFN, leitura de código"
}
```

Regras de severidade (impacto técnico):

- **Crítico** — falha/segurança/perda de dados atingindo produção ou o merge.
- **Alto** — bug de correção com impacto real sob condição alcançável.
- **Médio** — bug de resiliência/eficiência sob falha ou caso de borda.
- **Baixo** — regressão latente/robustez/smell; não dispara nas configs atuais.

Prioridade (urgência) — default por severidade, ajuste quando a urgência real divergir
(justifique em `validacao`): **Crítico→P0 · Alto→P1 · Médio→P2 · Baixo→P3**.

Valide toda afirmação contra o código antes de classificar. Não invente reprodução nem
testes que não façam sentido para o defeito.

## Passo 6 — Montar o findings.json

Monte um único JSON:

```json
{
  "pr": {"numero": <N>, "titulo": "<title ou PR #N>", "url": "<url>", "base": "<BASE>", "head": "<HEAD ou 'não informado'>"},
  "execution": {"agent": "<Copilot|Claude Code|...>", "model": "<modelo usado>"},
  "items": [ ...achados enriquecidos... ],
  "discarded": [ {"id","titulo","area","motivo"}, ... ]
}
```

Grave-o num arquivo temporário (ex.: no scratchpad).

## Passo 7 — Gerar os relatórios

```bash
python3 "$BASE_REPO/.claude/skills/pr-review/scripts/build_report.py" \
  --findings <caminho-do-findings.json> \
  --template-html "$BASE_REPO/.claude/skills/pr-review/assets/report-template.html" \
  --template-md   "$BASE_REPO/.claude/skills/pr-review/assets/report-template.md" \
  --out-dir "$BASE_REPO/docs/pr-review" \
  --agent <Copilot|Claude Code|...> \
  --model <modelo usado na execução> \
  --effort <effort>
```

O script cria a pasta `$BASE_REPO/docs/pr-review/<repo>/<N>/<timestamp>/` (repositório base →
repo da PR → número da PR → timestamp da execução) e grava três arquivos: `report.md`,
`report.html` e `findings.json`
(os próprios findings persistidos). O `<repo>` é extraído da `pr.url` (o nome do repositório
em `github.com/<owner>/<repo>/pull/<N>`); se a URL não casar com esse
padrão, o script **falha**. `<timestamp>` é a hora local (America/Sao_Paulo) no formato
`AAAA-MM-DD_HH-MM-SS`. Cada execução vira uma pasta autocontida — não sobrescreve as
anteriores.
Ele **falha** se sobrar qualquer placeholder ou se uma severidade for inválida — trate o
erro (corrija o findings.json) em vez de ignorar.

Se `--agent`/`--model` não forem passados, o script usa `execution.agent` e
`execution.model` do `findings.json`; se também não existirem, mostra `não informado`.

## Passo 8 — Postar na PR (somente se `--comment`)

Se, e somente se, `--comment` foi passado, poste o `report.md` gerado na PR:

```bash
python3 "$BASE_REPO/.claude/skills/pr-review/scripts/post_comment.py" \
  --repo <owner>/<repo> \
  --pr <N> \
  --body-file "$BASE_REPO/docs/pr-review/<repo>/<N>/<timestamp>/report.md"
```

- Posta **um comentário** com o markdown inteiro; se exceder o limite do GitHub
  (~65.536 chars), o script **divide em várias partes** ("parte i/N") automaticamente.
- **Requer `gh` autenticado.** Se `--comment` foi passado e o `gh` não estiver
  disponível/autenticado, o script falha — **pare** e reporte ao usuário (não silencie,
  não tente outro caminho).
- Sem `--comment`, **não** poste nada.
- Use `--dry-run` para pré-visualizar o plano de postagem sem publicar, se o usuário pedir.

## Passo 9 — Limpeza e resposta

- Remova a branch temporária: `git branch -D pr-<N>` (e worktree, se criou um).
- Informe ao usuário os caminhos gerados (`report.md`, `report.html`, `findings.json`), um
  resumo curto das contagens por severidade e, se `--comment` foi usado, o link/confirmação
  do(s) comentário(s) postado(s).

## Erros que devem PARAR a execução (nunca inferir)

- URL de PR inválida.
- `gh` indisponível **e** sem `--base`.
- `git fetch` da ref `pull/<N>/head` falha.
- `--comment` passado **e** `gh` indisponível/não autenticado (não dá para postar) → pare.
- Se `/code-review` não retornar achados, gere mesmo assim os relatórios com
  `items: []` (o board fica vazio e o resumo indica 0 achados) — explicitamente, não
  silenciosamente.
