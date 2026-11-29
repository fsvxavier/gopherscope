# Code Review — PR #79

**PR:** [BE-F4-007: fechar a matriz de versões do Go e o catálogo de símbolos](https://github.com/fsvxavier/gopherscope/pull/79)
**Merge:** `feat/BE-F4-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 14:34:41

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 7       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **8**.

---

## 🟡 Médio (1)

### [M1] Job go-matrix roda os testes de integração sem -p 1 (TestBusyLoopLive instável)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** CI / testes ao vivo
- **Área:** `.github/workflows/ci.yml:76-77 · Makefile:17-18`

**📋 Descrição**

O passo de integração do go-matrix usava `go test -tags=integration -race -timeout 30s ./...`. O alvo `make integration` existe com `-p 1` porque a fração de CPU medida pelas cobaias ao vivo depende da carga dos outros pacotes (BE-F1-007, M2 do PR #23). TestBusyLoopLive (internal/cpulive/hotpath) falhou uma vez em cada suíte completa citada no pedido.

**💥 Impacto**

Instabilidade pré-existente, não introduzida pela regravação: o go-matrix a expõe no CI em duas versões do Go e pode reprovar o PR sem relação com o código.

**🔁 Como reproduzir**

Em origin/develop (b7707d2), sem -p 1: `go test -tags=integration -race -timeout 30s -count=1 ./...` falhou 1 de 2 vezes (live_integration_test.go:22: esperado cpu.busy_loop em internal/testprog/busyloop/main.go:24; obtido nenhum achado; e cpu.hot_path não esperado). O pacote isolado passou 8/8 em develop e 8/8 no branch do PR.

**✅ Exemplo de correção**

```
- run: go test -tags=integration -race -timeout 30s ./...
+ run: make integration  # -p 1
```

**🧪 Testes de regressão**

O próprio CI do go-matrix; make integration completo no branch do PR passou (ok hotpath 9,056s, 7m57s).

**🔎 Validação**

Corrigido neste review (commit 59f5764): o passo passou a chamar `make integration`. Classificação: pré-existente em develop, causada por falta de -p 1; sem relação com os perfis regravados.

---

## 🔵 Baixo (7)

### [B1] go-matrix duplica o job test  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** CI
- **Área:** `.github/workflows/ci.yml:15-61 · :63-81`

**📋 Descrição**

O job `test` já roda na mesma matriz 1.26/1.27 build, lint, make test, make integration, archtest, cobertura e acervo. O go-matrix repete `go test -race ./...` e a integração e acrescenta só `make record-check`. A matriz de versões vive em dois jobs.

**💥 Impacto**

Dobra o tempo de CI (a suíte de integração leva cerca de 8 min) e cria uma segunda lista de versões a manter (docs/go-versions.md §4 passo 6 já a cita).

**🔁 Como reproduzir**

Ler o workflow.

**✅ Exemplo de correção**

```
Acrescentar `make record-check` ao job `test` e remover o go-matrix; ou manter o job exigido pelo bloco só com `make record-check`, sem repetir a suíte.
```

**🧪 Testes de regressão**

Conferir no CI que record-check roda nas duas versões.

**🔎 Validação**

Leitura do workflow. O bloco da tarefa manda o job `go-matrix`; manter ou não a duplicação é decisão do owner. Registrado, não alterado.

---

### [B2] TestUnsupportedVersionWarns não existe: é furo do acervo, não falta de implementação  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Conformidade com o bloco da tarefa
- **Área:** `Arch/Plano/Backend/Tarefas/F4/BE-F4-007.md:42 · docs/go-versions.md:79-81`

**📋 Descrição**

O Passo 1 pede o aviso "versão do Go não suportada" para perfil anterior à mínima, mas o mesmo arquivo declara `Fora de escopo: versões anteriores à mínima`, e `Arquivos:` não inclui analysis nem report. RFC-0003 §5 R6 só trata de catálogo versionado; ADR-0012 §6 diz que abaixo da mínima o caminho é o CLI (`gopherscope analyze`), sem prever aviso. Nenhum RFC, DER ou ADR define o aviso, o campo ou o texto.

**💥 Impacto**

Sem decisão do owner, implementar o aviso seria inventar contrato (AGENTS §3). A omissão está registrada em docs/go-versions.md §5, mas não no arquivo da tarefa nem como diferença de entrega.

**🔁 Como reproduzir**

grep -rn "não suportada" Arch: só a tarefa cita.

**✅ Exemplo de correção**

```
Registrar a diferença na entrega e abrir lacuna: o owner define o aviso por revisão em RFC-0003 §10.1 (campo em Report, texto no catálogo do RFC-0015) em tarefa própria, ou remove a linha do Passo 1.
```

**🧪 Testes de regressão**

Quando existir: TestUnsupportedVersionWarns com perfil de go1.25.

**🔎 Validação**

Leitura de ADR-0012, RFC-0003 §5 R6 e §6, e da tarefa. Decisão do owner.

---

### [B3] TestRecordedMatrix só confere presença no MANIFEST; a matriz "detector acha em cada versão" está nos recorded_test.go  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Testes
- **Área:** `internal/testprog/recorded_matrix_test.go:151-186`

**📋 Descrição**

O bloco pede "para cada versão e cada cobaia o detector acha o problema esperado; na versão corrigida, não acha". O teste implementado só exige que exista algum perfil por versão para cobaias com marcador gopherscope:expect, o que TestRecordedComplete já garante. O pedido real está nos recorded_test.go de conc, cpu, ioint, mem e rt, que iteram go1.26 e go1.27 (conferido). Não há asserção central de que toda cobaia com expectativa seja exercitada por um teste recorded nas duas versões.

**💥 Impacto**

O nome promete mais do que o teste faz: cobaia nova sem teste recorded passaria sem aviso.

**🔁 Como reproduzir**

Remover o uso de uma cobaia dos testes recorded: TestRecordedMatrix continua verde.

**✅ Exemplo de correção**

```
Renomear para TestRecordedExpectationsHaveProfiles, ou acrescentar um teste que, para cada Expectation, rode o detector e confira código e linha nas duas versões.
```

**🧪 Testes de regressão**

Mutação: apagar a cobaia de um recorded_test e ver o teste central falhar.

**🔎 Validação**

Leitura dos recorded_test.go e execução da suíte (verde). A matriz está coberta por pacote; a lacuna é de rastreabilidade.

---

### [B4] Catálogo sem nenhuma entrada com Since/Until: R6 verificada só por prova vazia; 9 entradas não conferidas  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Cobertura de R6
- **Área:** `detector/symbols.go · tools/symcheck/main.go:20-26 · docs/go-versions.md:25-26,48-55`

**📋 Descrição**

Nenhuma entrada declarada usa Since ou Until (grep). A prova negativa do bloco (apagar a variante de um símbolo que mudou de nome) não tem símbolo real para exercitar; só TestCoversBounds e TestSymcheckFindsStale cobrem o mecanismo, com entradas sintéticas. Além disso, 9 entradas (zap, zerolog, logrus, json-iterator, go-json, sonic, protobuf, encoding/xml, encoding/gob) saem como "não conferido", 18 linhas por execução (9 por versão), e nunca são verificadas contra perfil.

**💥 Impacto**

Um nome da biblioteca padrão (xml, gob) que mude entre versões do Go deixa de casar sem que o gate perceba. Ruído de 18 linhas no make record-check.

**🔁 Como reproduzir**

go run ./tools/symcheck.

**✅ Exemplo de correção**

```
Acrescentar cobaia que chame encoding/xml e encoding/gob (corpo novo, com revisão) e esvaziar `notSampled`; agrupar as linhas "não conferido" por entrada, não por versão.
```

**🧪 Testes de regressão**

TestSymcheckReal com a cobaia nova.

**🔎 Validação**

Execução de go run ./tools/symcheck (exit 0). A lista está documentada em docs/go-versions.md §3, o que atende o AGENTS §7.

---

### [B5] docs/go-versions.md dizia que database/sql não aparece em perfil, contra o PRJ-12 V9  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Documentação
- **Área:** `docs/go-versions.md:27`

**📋 Descrição**

A frase citava `database/sql` e `net/http (queueForIdleConn)` como não amostrados, mas V9 e o symcheck mostram `database/sql.(*DB).conn` e `net/http.(*Transport).getConn` presentes nas duas versões; só `queueForIdleConn` não foi amostrado.

**💥 Impacto**

Documento contradiz a tabela V9 que ele mesmo cita.

**🔁 Como reproduzir**

Ler docs/go-versions.md §2 e PRJ-12 §2 V9.

**✅ Exemplo de correção**

```
Frase corrigida para citar só `net/http.(*Transport).queueForIdleConn`.
```

**🧪 Testes de regressão**

make doc-check acervo-check.

**🔎 Validação**

Corrigido neste review (commits 59f5764 e 0d1e4ec). Ressalva ao autor: a coluna Fonte de V9 ainda cita só `go doc` e grep no Go 1.27.4, sem os perfis gravados que agora sustentam a 1.26.

---

### [B6] Expectativas de teste alteradas: justificadas pela regravação  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco do pedido
- **Área:** `render/html/top_test.go:105-125 · cmd/gopherscope/analyze_test.go:338-347`

**📋 Descrição**

(a) O oráculo do top foi conferido contra `go tool pprof -top -unit=ns` sobre detector/cpu/testdata/regexloop.cpu.go1.27.pprof: as cinco linhas, os valores e o 6,84% saem idênticos; o perfil antigo (develop) dava 130 ms, 5,31% e total de 2,45 s. O texto novo explica o empate de mallocgc e memclrNoHeapPointers a 90 ms e a ordem por nome. (b) O limiar 0,99 passou a 0,999 porque o flat da hotpath regravado é 99,09% (2,18 s de 2,2 s): com 0,99 o detector ainda dispara; o teste continua exigindo que dispare no padrão e não dispare com o limiar ajustado, então regressão não é mascarada.

**💥 Impacto**

A margem do 0,999 é de 0,0009 sobre a gravação: uma regravação com 99,95% quebraria o teste de novo.

**🔁 Como reproduzir**

go tool pprof -top -unit=ns nos dois perfis.

**✅ Exemplo de correção**

```
Opcional: derivar o limiar do valor da evidência do baseline em vez de fixar 0,999.
```

**🧪 Testes de regressão**

Os dois testes passam (make test).

**🔎 Validação**

go tool pprof executado nos perfis de develop e do PR.

---

### [B7] Registro e escopo: arquivos fora de Arquivos:, status da tarefa e idioma do doc  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Conformidade AGENTS §2
- **Área:** `Arch/Plano/Backend/Tarefas/F4/BE-F4-007.md:1-60 · PLANO_STATUS.md · docs/go-versions.md`

**📋 Descrição**

(1) Alteram-se arquivos além de `Arquivos:` (ci.yml, Makefile, tools/record, tools/symcheck, render/html/top_test.go, cmd/gopherscope/analyze_test.go, PRJ-12): decorrem dos Passos 3 e 6 e das regravações, mas a diferença precisa constar da entrega. (2) A linha Status da tarefa segue pendente, o Passo 7 está aberto e PLANO_STATUS.md não foi tocado; é papel do orquestrador depois da revisão. (3) docs/go-versions.md está em pt-BR; o owner decidiu doc de uso base em inglês com traduções, e outra branch faz a tradução: apenas registrado, sem tradução. (4) A lista de versões está em dois pontos do código (symcheck e recorded_matrix_test) mais o CI: documentado em docs §4 passo 6.

**💥 Impacto**

Rastreabilidade da entrega.

**🔁 Como reproduzir**

git diff --stat origin/develop...HEAD.

**✅ Exemplo de correção**

```
Orquestrador: marcar status e PLANO_STATUS.md; citar as diferenças na entrega.
```

**🧪 Testes de regressão**

-

**🔎 Validação**

Perfis: 166 entradas no MANIFEST (83 em go1.26.5, 83 em go1.27.4; 6 goroutineleak go1.26 marcadas indisponíveis); sha256 recalculado dos 160 arquivos existentes confere; os 158 arquivos de testdata alterados estão todos no MANIFEST; as 8 entradas não alteradas no diff são as 6 indisponíveis e 2 garbage.trace idênticos.

---


## ❌ Descartados (falsos-positivos)

### [D1] Perfil regravado à mão

- **Área:** `internal/testprog/MANIFEST.json`

**Motivo:** Refutado: sha256 de todos os arquivos confere com o MANIFEST e make record-check passa.

---

### [D2] pprof/profile usado fora de analysis (ADR-0007)

- **Área:** `tools/symcheck/main.go`

**Motivo:** Refutado: symcheck usa analysis.Load e View.Match; grep não acha google/pprof/profile em tools, detector ou internal/testprog.

---

### [D3] Godoc ausente em symbols.go e symcheck

- **Área:** `detector/symbols.go:66-96`

**Motivo:** Refutado: CatalogNames, Entries, Covers e AppliesTo têm comentário iniciado pelo nome, com exemplo numérico em Covers; make doc-check passa.

---

### [D4] TestBusyLoopLive causado pela regravação

- **Área:** `internal/cpulive/hotpath`

**Motivo:** Refutado: falha reproduzida em origin/develop sem -p 1; ver M1.

---


## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** Tarefa BE-F4-007, PR #79, branch `feat/BE-F4-007`, base `b7707d2`; ADR-0012, RFC-0003 §5 R6, PRJ-08 §3, PRJ-12 §2 V9.

| Verificação | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check record-check` | exit 0; cobertura 98,7% (limiar 98%); acervo OK (63 IDs, 60 tarefas); rbcheck 22 códigos e 22 guias; `record-check: 166 entradas conferidas`; `symcheck: 6 catálogos conferidos em go1.26, go1.27` |
| `make integration` (com `-p 1`) no branch do PR | ok, inclusive `internal/cpulive/hotpath` |
| TestBusyLoopLive sem `-p 1` | falha em origin/develop em 1 de 2 suítes completas; isolado passa 8/8 em develop e no PR; pré-existente (M1) |
| `sha256` do MANIFEST | 160 arquivos existentes conferem; 6 indisponíveis (goroutineleak go1.26); nenhum testdata alterado fora do MANIFEST |
| Oráculo do top (`go tool pprof -top -unit=ns`) | idêntico ao novo `TestTopMatchesPprof` |
| Godoc (§7) | `CatalogNames`, `Entries`, `Covers`, `AppliesTo`, `tools/symcheck` e `tools/record/manifest.go` documentados; `make doc-check` verde |
| ADR-0007 | nenhum `google/pprof/profile` em `tools/`, `detector/` ou `internal/testprog` |

Correções feitas na revisão (sem push): `59f5764` (go-matrix com `make integration`; frase de `docs/go-versions.md`) e `0d1e4ec` (concordância).

Pendências para o orquestrador e o owner: linha Status e Passo 7 da tarefa, `PLANO_STATUS.md`; decisão sobre o aviso de versão não suportada (B2, furo do acervo); manter ou não o go-matrix duplicado (B1); `docs/go-versions.md` em pt-BR, com a versão base em inglês e a tradução em outra branch (B7). Skills: `anti-hallucination` (`.claude/skills/anti-hallucination/SKILL.md`), `pr-review` (`.claude/skills/pr-review/SKILL.md`), `go-pprof-profiling` e `golang-pprof-collect` lidas. Sem conferência: a execução do CI real (go-matrix) e as versões do Go 1.26.0/1.27.0 do bloco (usadas 1.26.5 e 1.27.4).
