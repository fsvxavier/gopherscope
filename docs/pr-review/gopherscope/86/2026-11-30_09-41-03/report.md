# Code Review — PR #86

**PR:** [docs(i18n): PRD, Architecture e CHANGELOG com base em inglês e traduções pt-BR/es-ES](https://github.com/fsvxavier/gopherscope/pull/86)
**Merge:** `docs/i18n-prd-arch` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-30 09:41:03

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] Tarefa BE-F5-011 só lista PRD.md e CHANGELOG.md; as variantes pt-BR e es-ES ficam fora de Arquivos  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de fidelidade/links
- **Área:** `Arch/Plano/Backend/next_steps/F5.md:158-159 · Arch/Plano/Backend/Tarefas/F5/BE-F5-011.md:14,30`

**📋 Descrição**

A BE-F5-011 manda alterar CHANGELOG.md e PRD.md (contagem da fila, linha de fases, seção v1.0.0 com a F5) e lista README.md, README.pt-BR.md e README.es-ES.md, mas não CHANGELOG.pt-BR.md, CHANGELOG.es-ES.md, PRD.pt-BR.md, PRD.es-ES.md, Architecture.*. Com este PR, o CHANGELOG.md e o PRD.md passam a ser só a base em inglês.

**💥 Impacto**

Na publicação da v1.0.0, o implementador seguirá Arquivos: à risca e deixará as versões pt-BR e es-ES sem a F5 e sem o fecho da v1.0.0 (ou tocará arquivos fora de Arquivos, quebrando o DoD). O acervo ficaria em três idiomas divergentes justamente no release.

**🔁 Como reproduzir**

grep -n 'CHANGELOG.md\|PRD.md' Arch/Plano/Backend/next_steps/F5.md Arch/Plano/Backend/Tarefas/F5/BE-F5-011.md

**✅ Exemplo de correção**

```
Em Arquivos da BE-F5-011 (bloco de next_steps/F5.md e Tarefas/F5/BE-F5-011.md), acrescentar CHANGELOG.pt-BR.md, CHANGELOG.es-ES.md, PRD.pt-BR.md, PRD.es-ES.md e, se a F5 mudar a seção 10, Architecture.pt-BR.md e Architecture.es-ES.md; ajustar o passo 3 para citar as três variantes.
```

**🧪 Testes de regressão**

python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend (bloco e arquivo da tarefa consistentes) e um teste em internal/archtest/release_test.go que exija a seção 1.0.0 com a F5 nas três variantes do CHANGELOG.

**🔎 Validação**

Leitura direta dos dois arquivos de plano nas linhas citadas; a lista de Arquivos não inclui nenhuma variante traduzida de PRD ou CHANGELOG.

---

## 🔵 Baixo (4)

### [B1] CHANGELOG.es-ES.md aponta para docs/api-stability.md (inglês) em vez de docs/api-stability.es-ES.md  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão de fidelidade/links
- **Área:** `CHANGELOG.es-ES.md:16`

**📋 Descrição**

A linha 16 diz `docs/api-stability.md`, con traducciones, enquanto o CHANGELOG.pt-BR.md:16 aponta para docs/api-stability.pt-BR.md e a linha 9 do próprio es-ES já usa docs/api-stability.es-ES.md.

**💥 Impacto**

Leitor em espanhol cai na versão em inglês; inconsistência de idioma entre links do mesmo arquivo. O arquivo existe, então não há link quebrado.

**🔁 Como reproduzir**

grep -n 'api-stability' CHANGELOG.es-ES.md CHANGELOG.pt-BR.md

**✅ Exemplo de correção**

```
- Documentación de la estabilidad de la API (`docs/api-stability.es-ES.md`, con traducciones) y `NEXT_STEPS.es-ES.md`.
```

**🧪 Testes de regressão**

Verificação manual; o teste de links (se vier a existir) deve exigir a variante do idioma do arquivo.

**🔎 Validação**

grep nos dois arquivos mostra pt-BR com a variante e es-ES com a base.

---

### [B2] H1 de Architecture.pt-BR.md e Architecture.es-ES.md mantém o nome de arquivo antigo `Architecture.md`  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão de fidelidade/links
- **Área:** `Architecture.pt-BR.md:1 · Architecture.es-ES.md:1`

**📋 Descrição**

O título é `# Architecture.md — GopherScope` nas três variantes. Em en está certo; nas traduções o nome do arquivo no título não bate com o arquivo (Architecture.pt-BR.md, Architecture.es-ES.md).

**💥 Impacto**

Cosmético: o título cita um arquivo que, naquele idioma, é outro.

**🔁 Como reproduzir**

head -1 Architecture*.md

**✅ Exemplo de correção**

```
Trocar por `# Architecture — GopherScope` (ou o nome da variante) nas três, ou aceitar como título fixo do documento.
```

**🧪 Testes de regressão**

Nenhum; ajuste editorial.

**🔎 Validação**

head -1 nos três arquivos.

---

### [B3] Tradução en usa "repository" para "acervo"; o termo do projeto é outro  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão de fidelidade/links
- **Área:** `PRD.md:7 · Architecture.md:7`

**📋 Descrição**

"source document in the repository" e "repository bug" traduzem "acervo" (a árvore Arch/). Na mesma frase PRD.md:9 "repository root" usa o repositório git de fato. A regra `ADR > RFC > DER > Projeto > Plano` também mantém "Projeto" em português nas versões en e es (é o nome do diretório Arch/Projeto, correto, mas sem nota).

**💥 Impacto**

Ambiguidade leve para quem lê só em inglês: não fica claro que a fonte é o acervo Arch/ e não o repositório inteiro.

**🔁 Como reproduzir**

Ler PRD.md:7-9 e Architecture.md:7.

**✅ Exemplo de correção**

```
"...the source document in the archive (`Arch/`)..." e "record the divergence as an archive bug"; opcionalmente nota de que Projeto = Arch/Projeto.
```

**🧪 Testes de regressão**

Nenhum; ajuste editorial.

**🔎 Validação**

Comparação com PRD.pt-BR.md:7-10 e AGENTS.md ("bug do acervo").

---

### [B4] Arch/README.md:48 cita PRD.md e Architecture.md sem as variantes pt-BR e es-ES  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão de fidelidade/links
- **Área:** `Arch/README.md:48`

**📋 Descrição**

A árvore do acervo lista `PRD.md, Architecture.md` como sínteses; passam a existir PRD.*.md e Architecture.*.md.

**💥 Impacto**

Mapa do acervo desatualizado em relação ao PR.

**🔁 Como reproduzir**

sed -n 48p Arch/README.md

**✅ Exemplo de correção**

```
├── PRD[.pt-BR|.es-ES].md, Architecture[...].md  # sínteses do acervo (base em inglês)
```

**🧪 Testes de regressão**

make acervo-check continua verde.

**🔎 Validação**

Leitura da linha 48; fora de Arquivos do PR, portanto ressalva, não bloqueio.

---


## ❌ Descartados (falsos-positivos)

### [D1] Fidelidade en/es contra pt-BR

- **Área:** `PRD*.md, Architecture*.md, CHANGELOG*.md`

**Motivo:** Sem achado: mesmo número de linhas de tabela, itens, títulos e identificadores (ADR/RFC/PRJ/DER/FR/R-/BE-/MS-, comparados por hash) nas três variantes; mermaid idêntico (mesmo md5); leitura integral de PRD en/es e das seções alteradas de Architecture/CHANGELOG sem omissão ou acréscimo.

---

### [D2] Fatos corrigidos conferidos na fonte

- **Área:** `PRD.md:112-123 · Architecture.md:90 · CHANGELOG.md:7-9`

**Motivo:** Confirmados: 71 tarefas e 127 pd (next_steps.md:4, roadmap.md:31; soma das fases 14,5+37+24+21,5+13+17=127); F4 sem tag e F5 com MS-04/v1.0.0 (roadmap.md:26,76,83); overhead.md §7.1 (CPU <5 pontos nas três rodadas; uso-trace r3 +32,3%; vai para F5) e BE-F5-010 = Investigar e reduzir o p99 do trace (next_steps.md:129); Apache-2.0, módulo e 2026-11-29 em docs/api-stability.md:5-6.

---

### [D3] Links, âncoras e caminhos

- **Área:** `12 arquivos .md`

**Motivo:** Todos os links relativos e caminhos entre crases (docs/*, NEXT_STEPS*, Arch/Diagramas, Arch/Concorrentes, Arch/Runbooks) existem; não há âncoras internas; seletor da linha 3 idêntico nos três idiomas; URLs keepachangelog en, pt-BR e es-ES respondem 200.

---

### [D4] Formato numérico

- **Área:** `PRD*, Architecture*, CHANGELOG*`

**Motivo:** en sem vírgula decimal (+32.3%); pt/es com vírgula (+32,3%); pontos restantes são versões e números de seção.

---


---

## Escopo, verificações e veredito (AGENTS.md §5)

- **Revisado:** PR #86, branch `docs/i18n-prd-arch` (commit `8d32263`), base `develop`; documentação, sem tarefa do Plano associada.
- **Verificações rodadas no worktree:** `make doc-check` ok; `make acervo-check` ok (65 IDs, 188 arquivos; 71 tarefas, 70 dependências, 71/71 arquivos de tarefa); `go test -race -timeout 30s ./internal/archtest/...` ok. Não houve código Go alterado (go vet/golangci-lint não se aplicam).
- **Documentação do código (§7):** sem alteração de `.go`; n/a.
- **Idiomas:** en, pt-BR e es-ES com paridade estrutural (linhas de tabela, itens, títulos e IDs idênticos; mermaid idêntico).
- **Fatos corrigidos conferidos:** 71 tarefas/127 pd e F0-F5/MS-04 (`roadmap.md`, `next_steps.md`); custo e p99 +32,3% -> BE-F5-010 (`docs/overhead.md` §7.1); Apache-2.0 e módulo em 2026-11-29 (`docs/api-stability.md`).

**Veredito: aprovado com ressalvas.** Sem achado crítico ou alto. Ressalva principal: M1 (ajustar `Arquivos:` da BE-F5-011 para as variantes traduzidas antes da publicação da v1.0.0). B1 a B4 são ajustes editoriais.
