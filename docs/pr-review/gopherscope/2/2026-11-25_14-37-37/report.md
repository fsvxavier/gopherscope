# Code Review — PR #2

**PR:** [BE-F0-001: criar o repositório e a árvore](https://github.com/fsvxavier/gopherscope/pull/2)
**Merge:** `feat/BE-F0-001` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-25 14:37:37

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (1)

### [M1] .tool-versions não foi criado  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Sonnet 5.5 (revisão manual + QA)
- **Área:** `(ausente) · AGENTS.md:208 · Arch/ADR/backend/ADR-0012-go-minimo-1-26.md:38 · Arch/Plano/Backend/Tarefas/F0/BE-F0-001.md:14`

**📋 Descrição**

AGENTS.md §6 e ADR-0012 dizem que o toolchain fica no .tool-versions criado na BE-F0-001, mas a lista Arquivos da tarefa não o cita ('Nenhum outro arquivo'). A implementação seguiu a tarefa. O conflito está no acervo; pela regra de autoridade vale o ADR.

**💥 Impacto**

Sem a versão do Go fixada, BE-F0-002 (CI) e os agentes não têm a fonte de verdade do toolchain; só a diretiva go 1.26 do go.mod é a versão mínima.

**🔁 Como reproduzir**

ls .tool-versions -> não existe.

**✅ Exemplo de correção**

```
Criar .tool-versions com 'golang <versão 1.26.x usada>' (versão conferida com 'go version') em commit próprio, ou registrar em ADR-0012/BE-F0-001 que nasce na BE-F0-002.
```

**🧪 Testes de regressão**

Teste futuro: BE-F0-002 deve ler .tool-versions e comparar com go.mod.

**🔎 Validação**

grep -n tool-versions em AGENTS.md, ADR-0012 e Tarefas/F0 confirma a divergência. Não corrigido por esta revisão: exige decisão do owner (versão e onde nasce).

---

## 🔵 Baixo (3)

### [B1] repomix-output.xml (3,3 MB) versionado apesar de AGENTS.md §6 e .gitignore  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Sonnet 5.5 (revisão manual + QA)
- **Área:** `repomix-output.xml · .gitignore:28`

**📋 Descrição**

O arquivo está rastreado desde o commit 4f5596f ('Update project'), anterior a esta PR; não aparece no diff da PR. O .gitignore da PR já tem 'repomix-output.*', mas ignorar não desrastreia arquivo já commitado.

**💥 Impacto**

Repositório carrega retrato desatualizado e pesado do código; AGENTS §6 manda não commitar.

**🔁 Como reproduzir**

git ls-files | grep repomix -> repomix-output.xml.

**✅ Exemplo de correção**

```
git rm --cached repomix-output.xml (commit separado, a critério do owner).
```

**🧪 Testes de regressão**

Sem teste; verificação: git ls-files | grep repomix vazio.

**🔎 Validação**

git log --diff-filter=A -- repomix-output.xml -> 4f5596f; git diff origin/develop...HEAD --stat não o lista.

---

### [B2] doc.go de detector/* cita faixa genérica RFC-0004 a RFC-0008  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Sonnet 5.5 (revisão manual + QA)
- **Área:** `detector/cpu/doc.go:3 · detector/mem/doc.go:3 · detector/conc/doc.go:3 · detector/ioint/doc.go:3 · detector/rt/doc.go:3`

**📋 Descrição**

Cada pacote de área poderia citar o RFC específico (cpu=RFC-0004, mem=RFC-0005, conc=RFC-0006, ioint=RFC-0007, rt=RFC-0008), conforme os títulos em Arch/RFC/. A faixa não é falsa, só imprecisa. AGENTS §7.2 pede lista de códigos e guia só quando os detectores existirem.

**💥 Impacto**

Leitor do godoc não vai direto ao RFC certo.

**🔁 Como reproduzir**

go doc ./detector/cpu

**✅ Exemplo de correção**

```
Trocar 'RFC-0004 to RFC-0008' pelo RFC da área em cada doc.go (ou na tarefa do primeiro detector de cada área).
```

**🧪 Testes de regressão**

Sem teste.

**🔎 Validação**

Mapeamento conferido nos títulos de RFC-0004..0008. Não corrigido: depende de a equipe preferir a faixa ou o RFC exato.

---

### [B3] doc.go de render/csv e render/docx citavam só o ADR-0017 (CORRIGIDO)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Sonnet 5.5 (revisão manual + QA)
- **Área:** `render/csv/doc.go:3 · render/docx/doc.go:3`

**📋 Descrição**

A frase 'standard library only' vem do ADR-0010 (CSV e DOCX só com a biblioteca padrão); ADR-0017 só governa a estrutura de pacotes.

**💥 Impacto**

ADR incorreto no comentário de pacote exigido pela tarefa (Passo 3).

**🔁 Como reproduzir**

Ler o doc.go e ADR-0010 (título).

**✅ Exemplo de correção**

```
(ADR-0017) -> (ADR-0010, ADR-0017)
```

**🧪 Testes de regressão**

make doc-check (BE-F0-002) não cobre ADR citado; conferência é na revisão.

**🔎 Validação**

Corrigido no commit c6e8778; go vet, gofmt e checktree seguem verdes.

---



---

## Escopo revisado

- PR: https://github.com/fsvxavier/gopherscope/pull/2 · branch `feat/BE-F0-001` → `develop` · tarefa **BE-F0-001** (RFC-0001 §3, ADR-0017, ADR-0012, PRJ-05 §2 e §3).
- Commits: 3bc49af, 359cd79, 2d1c547 (implementação) + c6e8778 (correção desta revisão: ADR-0010 nos doc.go de render/csv e render/docx). Head do PR na abertura da revisão: 2d1c547.
- Skills: `anti-hallucination` (`.claude/skills/anti-hallucination/SKILL.md`) e `pr-review` (`.claude/skills/pr-review/SKILL.md`).

## Resultado do QA (rodado da raiz, após o commit c6e8778 salvo onde indicado)

| Comando | Resultado |
|---|---|
| `make build` | exit 0 |
| `make test` (`go test -race -timeout 30s ./...`) | exit 0; 15 pacotes `[no test files]` |
| `grep -n race Makefile` | linha 9: `go test -race -timeout 30s ./...` |
| `bash tools/checktree.sh` | `ok` |
| Prova negativa (`tracex/doc.go` movido) | `pacotes faltando:  tracex`, exit 1; arquivo restaurado, `git status` limpo |
| `go vet ./...` | exit 0 |
| `gofmt -l .` | sem saída |
| `golangci-lint run ./...` | `0 issues.` |
| `go mod tidy && go mod verify` | `all modules verified`; sem diff |
| `check_ids.py Arch` | OK: 56 IDs registrados, 161 arquivos |
| `check_order.py Arch/Plano/Backend` | OK: 54 tarefas, 53 dependências |
| `check_tarefas.py Arch/Plano/Backend` | OK: 54/54 |

Testes unitários e E2E não se aplicam: não há código de lógica (só `doc.go` e `package`); a prova é `tools/checktree.sh` com a prova negativa.

## Conferência contra a tarefa

- `go.mod`: `module github.com/fsvxavier/gopherscope`, `go 1.26` (RFC-0001 §3.1, ADR-0012): conforme.
- Árvore: 15 pacotes de PRJ-05 §3 / tarefa (raiz, collector, analysis, detector, detector/{cpu,mem,conc,ioint,rt}, tracex, report, render/{html,csv,docx}, httpapi, internal/testprog), sem sobras; `cmd/`, `adapters/`, `exporters/` ficam fora de escopo.
- `Makefile` com `build` e `test` (`-race -timeout 30s`); `.gitignore` cobre binários, `coverage.out`, `*.pprof` com exceção para `testdata/`, `repomix-output.*`; `.editorconfig` (tab em .go, LF, UTF-8); `LICENSE` Apache 2.0 e caminho do módulo registrados em RFC-0001 §10.1; README com resumo, instalação, estado e idioma da documentação (inglês).
- Arquivos além da lista da tarefa: `tools/checktree.sh` (autorizado no Passo 1) e edições de acervo (README, RFC-0001 §10/§10.1, ADRs aceitos, BE-F0-001.md): coerentes com a decisão do owner de 2026-11-25.

## Conferência da documentação do código (AGENTS.md §7; idioma inglês)

- Todos os 16 `doc.go` têm cabeçalho de arquivo, linha em branco e `Package <nome>` imediatamente acima de `package`; idioma inglês; só o `doc.go` carrega o comentário de pacote.
- Etapa do pipeline conferida contra PRJ-05 §2: collector=1, analysis=2, detector=3 (e áreas cpu/mem/conc/ioint/rt), report=4, render/*=5. `tracex` e `httpapi` e `internal/testprog` declaram corretamente que não são etapa. ADRs conferidos: collector ADR-0006, analysis ADR-0003, tracex ADR-0007, httpapi ADR-0002, render/html ADR-0009, render/csv e docx ADR-0010 (corrigido), todos com ADR-0017; RFCs: 0002, 0003, 0008, 0009, 0010, 0011 conferem com os títulos.
- Detectores: sem regra implementada, portanto §7.2 (RFC, limiar, exemplo numérico, lista de códigos) ainda não se aplica.

## Pontos já conhecidos (gravidade)

- `.tool-versions` ausente: **Médio** (M1).
- `repomix-output.xml` versionado: **Baixo** (B1); anterior à PR (commit 4f5596f), não introduzido por ela.

## Sem conferência

- Execução do CI no GitHub (não existe CI antes da BE-F0-002).
- `make doc-check` e o lint de documentação (nascem na BE-F0-002).
- PLANO_STATUS.md e a linha de status de BE-F0-001.md ficam para o orquestrador (Passo 7 ainda `[ ]`).
- Versão exata do Go instalada vs. `.tool-versions` (arquivo inexistente).

## Veredito

**Aprovado com ressalvas.** Nenhum achado Crítico ou Alto. Tratar M1 (decisão do owner) antes ou na BE-F0-002; B1 e B2 são opcionais; B3 já corrigido.
