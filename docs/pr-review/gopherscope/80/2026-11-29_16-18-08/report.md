# Code Review — PR #80

**PR:** [docs: documentação de uso em inglês (base) com pt-BR e es-ES](https://github.com/fsvxavier/gopherscope/pull/80)
**Merge:** `docs/i18n` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-opus-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 16:18:08

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **5**.

---

## 🟠 Alto (1)

### [A1] Nota de rascunho do agente vazada no README es-ES do exemplo auth-prefix  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** comparação de spans e de estrutura por trio en/pt-BR/es-ES (i18ncheck.py)
- **Área:** `examples/auth-prefix/README.es-ES.md:29-31 (em e2927ff)`

**📋 Descrição**

Entre a lista 'Integrar en 3 pasos' e o bloco Go, o arquivo trazia dois parágrafos em inglês que são raciocínio do agente tradutor: 'Hmm, I said impersonal earlier but here I used "Cree/Móntelo" (usted form). Consistency: decide es-ES uses impersonal...' e 'Also "`Replace the busy wait...`" stays.'. Veio do commit 7a00eaa (lote 1).

**💥 Impacto**

Todo leitor do README em espanhol do exemplo veria a nota; conteúdo não publicável que chegaria a develop no merge. Os testes TestDocsMatch e tools/examples não pegam (o texto fica fora de blocos marcados).

**🔁 Como reproduzir**

git show e2927ff:examples/auth-prefix/README.es-ES.md | sed -n 29,31p

**✅ Exemplo de correção**

```
sed -i '29,32d' examples/auth-prefix/README.es-ES.md   # aplicado no commit local 2161378, pendente de push
```

**🧪 Testes de regressão**

Busca por notas vazadas em todo arquivo do PR: grep -nE "Hmm|I'll|Let's|Let me|I said|TODO|FIXME" (zero ocorrências depois da correção) e comparação de contagem de títulos, parágrafos, itens de lista e linhas de tabela por trio (todos iguais depois da correção).

**🔎 Validação**

Corrigido no commit local 2161378 (pendente de push). Depois da correção, a estrutura do trio auth-prefix (títulos, parágrafos, listas, tabelas, comentários) é idêntica entre en, pt-BR e es-ES; nenhum outro arquivo do PR tem nota vazada.

---

## 🔵 Baixo (4)

### [B1] Link de docs/opentelemetry pt-BR e es-ES apontava para o README do exemplo otel em inglês  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** checador de links relativos (idioma do alvo)
- **Área:** `docs/opentelemetry.pt-BR.md:14 · docs/opentelemetry.es-ES.md:10`

**📋 Descrição**

As páginas em pt-BR e es-ES ligavam ../examples/otel/README.md em vez da versão no mesmo idioma, que existe no PR.

**💥 Impacto**

Leitor de pt-BR/es-ES cai no README em inglês do exemplo.

**🔁 Como reproduzir**

git show e2927ff:docs/opentelemetry.es-ES.md | grep otel/README

**✅ Exemplo de correção**

```
[`examples/otel`](../examples/otel/README.es-ES.md)  /  [`examples/otel`](../examples/otel/README.pt-BR.md)
```

**🧪 Testes de regressão**

i18ncheck.py: todo link relativo para .md com variante no idioma da página deve apontar para a variante (zero apontamentos depois da correção).

**🔎 Validação**

Alteração não commitada da rodada anterior, conferida e commitada no commit local e7edd48 (pendente de push).

---

### [B2] Frase de estado diz que a F4 não começou, mas BE-F4-001 a BE-F4-007 estão concluídas  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** leitura do README contra PLANO_STATUS.md
- **Área:** `README.md:7 · README.pt-BR.md:13 · README.es-ES.md:7`

**📋 Descrição**

'F4 (maturity, with the CLI collect) has not started' / 'A F4 ... não começou' / 'La F4 ... no ha comenzado'. PLANO_STATUS.md registra BE-F4-001 a BE-F4-006 (e develop tem o merge da BE-F4-007). A frase já existia no README pt-BR de develop; a tradução a reproduziu fielmente.

**💥 Impacto**

Estado do projeto desatualizado nos três idiomas; não é regressão deste PR.

**🔁 Como reproduzir**

git show develop:README.md | grep -n 'não começou'; grep BE-F4 PLANO_STATUS.md

**✅ Exemplo de correção**

```
Atualizar a frase nos três idiomas numa tarefa própria (fora do escopo de tradução), p.ex. 'F4 (maturidade) está em andamento: BE-F4-001 a BE-F4-007 concluídas'.
```

**🧪 Testes de regressão**

Nenhum automatizável; revisar a frase de estado ao fechar cada tarefa.

**🔎 Validação**

Pré-existente em develop; idêntica nos três idiomas, então a tradução está correta. Registrado, não corrigido aqui.

---

### [B3] Terminologia es-ES dividida entre docs/ e examples/: encabezado/cabecera e solicitud/petición  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** contagem de termos em todos os *.es-ES.md
- **Área:** `docs/*.es-ES.md · examples/*/README.es-ES.md`

**📋 Descrição**

As páginas de docs/ e o README raiz usam 'encabezado' (14 ocorrências em 5 arquivos) e 'solicitud' (18 em 6), enquanto os READMEs de exemplo usam 'cabecera' (11 em 9) e 'petición' (54 em 18). Os dois pares são espanhol correto, mas o glossário não é único.

**💥 Impacto**

Inconsistência de estilo para o leitor que passa da documentação para os exemplos; nenhum fato muda.

**🔁 Como reproduzir**

git ls-files '*.es-ES.md' | xargs grep -ci encabezado; idem cabecera, solicitud, petición

**✅ Exemplo de correção**

```
Escolher um par (p.ex. 'encabezado' e 'solicitud', como em docs/) e trocar nos READMEs de exemplo, sem tocar blocos verificáveis.
```

**🧪 Testes de regressão**

Contagem por termo: o termo descartado deve dar zero fora de blocos de código.

**🔎 Validação**

Contagem com grep no worktree em 2161378.

---

### [B4] Tabela de docs/overhead.md em inglês ganhou separador de milhar que a tabela pt-BR não tem  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** comparação de números por trio
- **Área:** `docs/overhead.md:80-100 · docs/overhead.es-ES.md:80-100`

**📋 Descrição**

A tabela pt-BR (conteúdo anterior) traz 17047 e 29196; a en traz 17,047 e 29,196, e a es-ES 17.047 e 29.196 com vírgula decimal. Os dígitos conferem nos três; só a formatação muda. tools/overhead escreve a tabela em Markdown, e a pt-BR é a que mais se aproxima da saída da ferramenta.

**💥 Impacto**

Nenhum hoje: nenhum teste compara a página com a saída de tools/overhead. Se um dia houver, a en e a es-ES deixam de bater.

**🔁 Como reproduzir**

grep -n 29196 docs/overhead.pt-BR.md; grep -n 29,196 docs/overhead.md

**✅ Exemplo de correção**

```
Nenhuma exigida; registrar que a tabela é formatada por idioma.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Comparação de dígitos (sem separadores) de toda a prosa e tabelas: idêntica nos três idiomas.

---


## ❌ Descartados (falsos-positivos)

### [D1] Blocos de código diferentes entre idiomas

- **Área:** `README.*, docs/cli.*, docs/integration.*, docs/security.*`

**Motivo:** Diferem só em comentários e strings de exemplo traduzidos (log.Fatal, errors.New, echo, # comentários). Nenhum bloco marcado <!-- example: --> ou <!-- verify --> difere: as linhas de marcador e os blocos de código dos 35 exemplos são idênticos nos três idiomas.

---

### [D2] Spans de código só nas traduções

- **Área:** `examples/grpc, examples/nethttp, examples/problem-mem-alloc-churn`

**Motivo:** `checker`, `net/http` e `append` são só formatação em crase de palavras que o inglês escreve sem crase; nenhuma oração a mais.

---

### [D3] Placeholders traduzidos em spans

- **Área:** `docs/cli, docs/integration, docs/overhead, docs/security, examples/otel`

**Motivo:** <format>/<formato>, name/nome, <line>/<linha>: marcadores de lugar, não literais; o texto literal (p.ex. 'listening on') ficou igual.

---

### [D4] Reversão de commits pelo amend/update-ref

- **Área:** `docs/*.es-ES.md`

**Motivo:** git diff 3513c7c HEAD e 4714476 HEAD nos arquivos que cada um tocou: só mudanças posteriores (comentários traduzidos de 4714476 e o link de e7edd48); nada revertido; nenhum imperativo de usted (Cree, Use, Ejecute...) nos es-ES.

---


## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas, condicionado ao push** dos commits locais e7edd48 (B1) e 2161378 (A1). B2 a B4 ficam registrados (B2 é anterior ao PR). PR 80, branch docs/i18n, revisado em e2927ff + correções locais; sem tarefa do Plano (tradução de documentação).

O que foi revisado e como:

- Escopo: 126 arquivos (21 na raiz e em docs/: 7 alterados + 14 novos; examples: 70 novos + 35 alterados). Nada se perdeu no amend/update-ref: cada exemplo e cada página tem os três idiomas, e os commits 3513c7c e 4714476 não foram revertidos.
- `README.pt-BR.md` e `docs/*.pt-BR.md` contra `develop:<arquivo>.md`: só o seletor e os links para a variante pt-BR mudaram.
- `examples/*/README.md`: cada um ganhou só o seletor e uma linha em branco; a linha 1 está intacta.
- Checador do scratchpad (`i18ncheck.py`), sobre os 126 arquivos: seletor na linha 3 em todos; nenhum link relativo quebrado; nenhuma âncora inexistente; nenhum link para outro idioma quando existe a variante. Por trio, são idênticos: os IDs (ADR/RFC/DER/PRJ/MS/BE), os números (dígitos), os spans de código (com as exceções de D2 e D3), os blocos de código dos exemplos, as linhas `<!-- example: -->` e `<!-- verify -->`, e a contagem de títulos, parágrafos, itens de lista, linhas de tabela e comentários.
- Amostra lida: README raiz (en), docs/security (es-ES), docs/overhead (os três), os exemplos gin, nethttp, grpc e auth-prefix, e problem-mem-alloc-churn, problem-mem-read-all e problem-conc-*.

Desvios da skill (declarados):

- Passo 0: o relatório foi gravado no worktree da branch do PR, não no checkout base. Segue AGENTS.md §5 e o precedente do PR #79.
- Passo 3: o `git fetch pull/80/head` não foi feito, porque o HEAD do worktree é igual a `headRefOid` (e2927ff).
- Passo 4: o `/code-review` foi substituído pela comparação estrutural e de fatos por script, com amostragem manual, que é o foco pedido para uma PR só de documentação.

Comandos (worktree, em 2161378):

- `go test -race -timeout 30s ./tools/examples/...`: ok (tools/examples 2,9 s; exampletest ok).
- `go test -count=1 -race -timeout 30s -tags e2e -run TestDocsMatch ./tools/e2e/`: PASS (TestDocsMatchExamples, TestDocsMatchOTel).
- `make lint doc-check acervo-check`: lint 0 issues (raiz e tests/live); doc-check ok; check_ids OK (63 IDs, 174 arquivos), check_order OK (60 tarefas), check_tarefas OK (60/60).
- Documentação do código (§7): o PR não toca em `.go`; `make doc-check` ok.
