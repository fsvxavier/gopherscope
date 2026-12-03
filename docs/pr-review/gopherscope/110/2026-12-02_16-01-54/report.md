# Code Review — PR #110

**PR:** [BE-F5-011: v1.0.0](https://github.com/fsvxavier/gopherscope/pull/110)
**Merge:** `feat/BE-F5-011` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 16:01:54

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **7**.

---

## 🟠 Alto (1)

### [A1] Suíte do módulo raiz falha no Go 1.26.5 (mínimo suportado): TestEvidenceListComplete  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5) contra o Foco de revisão
- **Área:** `internal/archtest/evidence_list_test.go:193-210 · internal/testprog/harness.go:232`

**📋 Descrição**

O teste monta o mapa 'have' a partir do MANIFEST.json filtrando só pelo prefixo da versão do Go. A entrada goleak-chan.goroutineleak do go1.26 está no manifesto (marcada como indisponível, ADR-0008 §5, docs/go-versions.md §2), mas o arquivo .pprof não existe; o teste a trata como gravada e LoadRecorded chama t.Fatalf. A falha já existe em develop (BE-F5-002); não vem deste PR.

**💥 Impacto**

O gate da F4 em roadmap.md §4 exige 'suíte verde em todas as versões suportadas do Go'. O PR marca o item 2 da lista como verde com ressalva, mas a suíte completa só rodou no go1.27.4. Quem consome com o Go 1.26 (mínimo da v1.0.0, ADR-0012) tem o go test ./... do módulo raiz vermelho.

**🔁 Como reproduzir**

GOTOOLCHAIN=go1.26.5 go test -race -timeout 30s -count=1 -run TestEvidenceListComplete ./internal/archtest/  -> FAIL: goleak-chan.goroutineleak.go1.26.pprof: 0 arquivos em testdata; quer 1. Suíte inteira em go1.26.5: 27 pacotes ok, 1 FAIL (archtest).

**✅ Exemplo de correção**

```
Em recordedInputs/loader do manifesto, pular a entrada cujo estado seja 'unavailable' (ou conferir a existência do arquivo antes de pôr em 'have'): if f.Unavailable { continue }.
```

**🧪 Testes de regressão**

Rodar TestEvidenceListComplete com GOTOOLCHAIN=go1.26.5 e go1.27.4; incluir o go1.26 na matriz do CI (docs/go-versions.md).

**🔎 Validação**

Reproduzido por mim neste worktree (exit 1). A correção está fora de Arquivos: da BE-F5-011 e fora do escopo desta revisão; decisão do owner: corrigir em tarefa/PR próprio antes da tag, ou registrar a exceção.

---

## 🟡 Médio (3)

### [M1] Item 7 da lista incompleto; RFC-0015 'revisão en-US por pessoa nativa antes da v1.0.0' sem decisão registrada  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5) contra o Foco de revisão
- **Área:** `Arch/RFC/RFC-0015-texto-humanizado-dos-problemas.md:172 · Arch/RFC/RFC-0014-integracao-opentelemetry.md:212-215 · Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md (§10) · Arch/RFC/RFC-0011-exportadores.md (§10)`

**📋 Descrição**

Conferido na fonte: todo item de '§10 Abertos' tem dono, mas o PR lista só 7 e omite: RFC-0014 (nome final dos atributos gopherscope.*, dono construtor; direção do limiar, owner), RFC-0017 (exemplar sem span_id; itens [não verificado] de §4 e R1-R9, 13 ocorrências no arquivo; regra de idioma da documentação sem ADR, owner), RFC-0011 (PDF dentro do módulo raiz, owner, ADR-0010) e itens do construtor em RFC-0002/0004/0005/0006/0007 sem marca de fechamento. Para RFC-0010 (identidade visual), RFC-0013 (distribuição do binário, 10.1 de 2026-11-28 diz 'segue aberta') e RFC-0016 (output/ na F3; gorilla/mux) não há decisão. RFC-0015 §10 é o único item que se declara condição da v1.0.0 e não tem registro de revisão en-US em §10.1.

**💥 Impacto**

O critério 7 ('sem dono e sem decisão') é satisfeito à letra (todos têm dono), mas a revisão en-US é bloqueio de fato da tag pelo próprio texto do RFC, até o owner fazer a revisão ou dispensá-la por revisão registrada em RFC-0015 §10.1.

**🔁 Como reproduzir**

grep -n '## 10. Abertos' -A8 Arch/RFC/RFC-00*.md e conferir 10.1 de cada um.

**✅ Exemplo de correção**

```
Acrescentar à entrega a lista completa e, para RFC-0015, pedir ao owner a revisão en-US ou a dispensa registrada em §10.1.
```

**🧪 Testes de regressão**

Sem teste: é conferência de acervo. Um teste de archtest poderia exigir que todo item de §10 tenha 'Dono:' ou 'Fechado'.

**🔎 Validação**

Leitura direta dos 17 RFCs. Não conferi se cada item do construtor foi de fato resolvido no código.

---

### [M2] tracex com integration+race muito perto do limite de 30 s  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5) contra o Foco de revisão
- **Área:** `tracex/ (testes com tag integration) · Makefile:17-18`

**📋 Descrição**

Em duas rodadas minhas, go test -tags=integration -race -timeout 30s ./tracex/ levou 28,4 s e 21,1 s (o PR relata 29,1 s, 24,9 s e 30,3 s em paralelo). A variação é grande e a margem mínima é de 1,6 s. O -p 1 de make integration é intencional (a fração de CPU medida pelos testes ao vivo depende da carga); por isso a falha de TestBusyLoopLive em paralelo não é defeito.

**💥 Impacto**

Flaky por timeout em máquina mais lenta ou CI compartilhado, em contradição com AGENTS.md §2 (todo go test com -race -timeout 30s). Não impede a v1.0.0, mas o gate integration pode falhar sem mudança de código.

**🔁 Como reproduzir**

go test -tags=integration -race -timeout 30s -count=1 ./tracex/ (repetir 3x).

**✅ Exemplo de correção**

```
Reduzir o volume do teste mais longo de tracex ou dividi-lo em sub-pacotes executáveis em paralelo.
```

**🧪 Testes de regressão**

O próprio teste, com medição de duração registrada.

**🔎 Validação**

Medido por mim. Qual teste domina o tempo não foi investigado.

---

### [M3] Gate de mutação só reproduzido localmente, com --workers 1 e cópia do script  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5) contra o Foco de revisão
- **Área:** `tools/mutation/run.sh:51 · .github/workflows/mutation.yml:42-46`

**📋 Descrição**

make mutation PKG=./detector/... dá panic do gremlins v0.6.0 com 8 workers; o implementador rodou uma cópia do run.sh com --workers 1 (detector 0,91 contra piso 0,90, margem de 0,01). O script do repositório não tem como passar --workers, então o comando documentado não reproduz o gate neste ambiente. O job diário (ADR-0019) é o gate oficial e o CI remoto não roda (pagamento da conta); BE-F4-008 já registrou 'a confirmar pelo job diário antes da tag' com detector 0,906. Não reexecutei a mutação (instrução do owner).

**💥 Impacto**

O critério de aceite 'mutation >= 90% em detector/**' está atendido só por medição local fora do repositório; sem o job diário, não há confirmação independente. Margem de 0,01 em detector.

**🔁 Como reproduzir**

make mutation PKG=./detector/... (panic relatado pelo implementador).

**✅ Exemplo de correção**

```
Aceitar MUTATION_WORKERS no run.sh (padrão atual) e passar --workers ao gremlins.
```

**🧪 Testes de regressão**

Rodar o gate com MUTATION_WORKERS=1 e conferir a tabela.

**🔎 Validação**

Relato do PR e leitura do run.sh/workflow; não verifiquei os números.

---

## 🔵 Baixo (3)

### [B1] ADR-0015: nota 'ainda proposto' no corpo com cabeçalho Aceito  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5) contra o Foco de revisão
- **Área:** `Arch/ADR/backend/ADR-0015-anti-hallucination-antes-da-skill-de-implementacao.md:8 e :3`

**📋 Descrição**

A nota de revisão de 2026-11-25 diz 'Este ADR, ainda proposto, foi ajustado'; o cabeçalho (linha 3) diz 'Aceito (owner, 2026-11-25)'. ADR aceito não se edita (AGENTS.md §3). Os 26 ADRs têm Status Aceito e o índice tem 26 linhas Aceito e nenhuma Proposto.

**💥 Impacto**

Inconsistência histórica, sem efeito no teste (TestNoProposedADR olha o índice). Registrada, não corrigida.

**🔁 Como reproduzir**

grep -n 'ainda proposto' Arch/ADR/backend/ADR-0015*.md

**✅ Exemplo de correção**

```
Nenhuma edição. Se o owner quiser, um ADR novo que substitua o ADR-0015, ou aceitar a nota como histórica.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Conferido na fonte.

---

### [B2] TestNoProposedADR varre o README inteiro, não só a tabela de §1  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5) contra o Foco de revisão
- **Área:** `internal/archtest/release_test.go:197-207`

**📋 Descrição**

proposedRows procura '🟡 Proposto' em qualquer linha de Arch/ADR/README.md. Prova negativa: com uma linha de prosa e com a linha da tabela do ADR-0026 trocadas para 🟡 Proposto o teste falha nos dois casos (correto), mas uma frase explicativa que cite o rótulo geraria falso positivo.

**💥 Impacto**

Falso positivo futuro se alguém documentar a legenda dos estados no próprio README.

**🔁 Como reproduzir**

sed -i '/ADR-0026/s/✅ Aceito/🟡 Proposto/' Arch/ADR/README.md && go test -run TestNoProposedADR$ ./internal/archtest/

**✅ Exemplo de correção**

```
Filtrar por strings.HasPrefix(strings.TrimSpace(l), "| [ADR-").
```

**🧪 Testes de regressão**

TestNoProposedADRDetects com uma linha de prosa citando o rótulo, esperando 0.

**🔎 Validação**

Prova negativa executada por mim e revertida (git checkout).

---

### [B3] Verificação da tarefa cita o alvo inexistente 'make cover-check'  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5) contra o Foco de revisão
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-011.md (Verificação)`

**📋 Descrição**

O alvo real é make coverage-check (Makefile:3), como o PR já registra. Não corrigi: o arquivo está fora do foco desta revisão e o bloco de next_steps/F5.md prevalece.

**💥 Impacto**

Quem seguir a Verificação à letra recebe 'No rule to make target'.

**🔁 Como reproduzir**

make cover-check

**✅ Exemplo de correção**

```
Trocar por coverage-check.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Conferido no Makefile.

---


## ❌ Descartados (falsos-positivos)

### [D1] TestBusyLoopLive falha em paralelo

- **Área:** `internal/cpulive/hotpath`

**Motivo:** Comportamento projetado: make integration usa -p 1 porque a fração de CPU medida depende da carga (Makefile:15-18).

---

### [D2] CHANGELOG 1.0.0 afirma pendência como pronta ou inventa data

- **Área:** `CHANGELOG*.md`

**Motivo:** Refutado: os três idiomas dizem 'não publicada', sem data, tags a cargo do owner, e a seção 'Mudanças incompatíveis' declara que a comparação com a v0.3.0 não foi feita. Paridade EN/PT/ES conferida.

---


---

## Complemento da revisão (AGENTS.md §5)

**Revisado:** PR #110, branch `feat/BE-F5-011`, commit `419c749`, tarefa BE-F5-011 (Passos 1 a 3; o Passo 4 e as tags ficam com o owner). Skills: `/anti-hallucination`, `.claude/skills/pr-review/SKILL.md`, `.claude/skills/verification-before-completion/SKILL.md`.

**Veredito: aprovado com ressalvas** para o PR (documentação e testes de publicação corretos). **A tag v1.0.0 não está pronta:** A1 (suíte vermelha no Go 1.26.5), M1 (RFC-0015 en-US) e o item 3 dependem de decisão ou correção antes.

**Execução própria (exit de cada comando):**

| Comando | Exit | Resultado |
|---|---|---|
| `make test` | 0 | 30 pacotes ok |
| `make archtest` | 0 | ok |
| `make apicheck` | 0 | 11 módulos conferem |
| `make coverage-check` | 0 | cobertura 98,7% (limiar 98%) |
| `go test -race -timeout 30s -count=1 ./internal/archtest/` | 0 | ok (9,7 s) |
| `check_ids.py`, `check_order.py`, `check_tarefas.py` | 0, 0, 0 | 65 IDs; 75 tarefas; 75/75 |
| `GOTOOLCHAIN=go1.26.5 go test -race -timeout 30s ./...` | 1 | só `TestEvidenceListComplete` falha (A1) |
| `go test -tags=integration -race -timeout 30s ./tracex/` (2x) | 0, 0 | 28,4 s e 21,1 s (M2) |

**Prova negativa (revertida com `git checkout`):** ADR-0026 como `🟡 Proposto` no índice: `TestNoProposedADR` falha (exit 1). CHANGELOG com "F5 still open": falha. CHANGELOG sem F4/F5 na seção 1.0.0: falha ("não cita F4").

**Lista de conferência do Passo 4, estado segundo a revisão:**

| # | Item | Estado | Evidência |
|---|---|---|---|
| 1 | Gates PRJ-08 §2 | verde no módulo raiz (Go 1.27.4) | `make test`, `archtest`, `apicheck`, `coverage-check` reexecutados; lint, rbcheck, record-check, e2e, integration, satélites e govulncheck não reexecutados (relato do PR) |
| 2 | Gates da F4 e da F5 | vermelho | F4 pede suíte verde em todas as versões; vermelha no Go 1.26.5 (A1) |
| 3 | Métricas de PRJ-01 §6 | depende do owner | "Tempo até o diagnóstico < 2 min" não medido; BE-F4-008 registrou "métricas humanas de PRJ-01 §6 não medidas" e a Lacuna 'a parte humana, ler e entender, não foi medida'; adoção ("uma linha") sem script |
| 4 | ADRs aceitos | verde | 26 arquivos e 26 linhas do índice `✅ Aceito`, zero `🟡 Proposto`; nota antiga no ADR-0015 (B1) |
| 5 | Testes manuais DOCX e PDF | verde | RFC-0011 §10.1, 2026-11-28 (BE-F3-002, BE-F3-003), owner |
| 6 | Licença e caminho do módulo | verde | `docs/api-stability.md` linhas 5-9: confirmado pelo owner em 2026-11-29 |
| 7 | `§10 Abertos` | depende do owner | M1; RFC-0015 en-US "antes da v1.0.0" sem decisão |
| 8 | `make live` | não conferido por mim | relato do PR (exit 0); Docker não reexecutado |

**Documentação do código (§7):** `release_test.go` tem cabeçalho de arquivo e godoc em todo teste, tipo e função auxiliar; sem identificador exportado novo.

**Sem conferência:** `make lint`, `make live`, `make live-dashboards`, `make e2e`, 48 módulos satélites, `govulncheck`, mutação (não rodar, por instrução), CI remoto, itens `[não verificado]` de RFC-0017 (13 ocorrências), fechamento real dos itens do construtor nos RFCs 0002 e 0004 a 0007.
