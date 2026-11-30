# Code Review — PR #13

**PR:** [BE-F1-005: detectores cpu.hot_path e cpu.busy_loop](https://github.com/fsvxavier/gopherscope/pull/13)
**Merge:** `feat/BE-F1-005` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 14:50:45

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **9**.

---

## 🟠 Alto (1)

### [A1] Subtipo idle renderiza texto de função quente (afirmação sem evidência)  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** revisão manual + QA
- **Área:** `detector/cpu/hotpath.go:236-250 · report (catálogo RFC-0015)`

**📋 Descrição**

O achado idle (T < cpu.min_cpu_total) não tem local e o catálogo só conhece o código, não o subtipo. report.RenderText devolve o texto de cpu.hot_path: 'Função consome 500 ms da CPU / Este ponto do código gasta 500 ms ... no próprio código da função (flat) ... Esta ocorrência está em código que não é do serviço'. Nada disso é verdade: o perfil só tinha pouca amostra.

**💥 Impacto**

Todo serviço quieto (o caso mais comum de coleta curta) terá um cartão com afirmação falsa e sem local, contra PRJ-04 §6 e AGENTS.md §3 (problema sem evidência/local). Hoje não aparece só porque a renderização (HTML/CSV) ainda não existe.

**🔁 Como reproduzir**

Renderizar o finding da saída de hotPath.Detect com T = 0,5 s em pt-BR e en-US (RenderText).

**✅ Exemplo de correção**

```
Recomendação: manter o finding info (RFC-0004 §3 e T8 mandam) mas dar texto próprio por subtipo (RFC-0015 §10.1 + catálogo por code.subtype). pt-BR: título 'Processo ocioso na janela: só {valor} de CPU amostrada'; por quê: 'O perfil de CPU acumulou {valor}, abaixo do mínimo de {limiar} para avaliar a janela. Com tão poucas amostras não dá para separar função quente de ruído; nenhum problema de CPU foi avaliado.'; correção: 'Repita a coleta durante carga representativa ou com uma janela maior.' en-US equivalente. Alternativa mais limpa a médio prazo: nota em Report.Warnings ('não avaliado: amostra de CPU insuficiente'), que já existe, em vez de Finding; exige revisão de RFC-0004 §3/T8, então fica como decisão do owner. Antes de qualquer renderização, o subtipo não pode cair no texto de função quente.
```

**🧪 Testes de regressão**

Golden de texto do idle nos dois idiomas, afirmando que 'consome' e 'função' não aparecem; teste de catálogo que falha se um subtipo emitido por detector não tiver entrada.

**🔎 Validação**

Reproduzido com RenderText num teste temporário (removido): saída pt-BR/en-US com o texto de função quente para Subtype idle.

---

## 🟡 Médio (3)

### [M1] Subtipo data_structure também cai no texto 'flat' de cpu.hot_path  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual + QA
- **Área:** `detector/cpu/hotpath.go:195-209 · detector/cpu/text_test.go:15-40`

**📋 Descrição**

A parte cum de R1 emite Subtype data_structure com Metric cum_share, mas o catálogo renderiza o texto da regra flat ('gasta 35% ... no próprio código da função (flat)'). O texto afirma flat quando a evidência é cum de runtime de baixo nível. O TestTextRender só confere título e guia dos dois casos flat e busy; não cobre idle nem data_structure (C4 pede o dourado do código).

**💥 Impacto**

Texto impreciso (afirma flat) para achado de laço sobre estrutura de dados; o guia cpu-hot-path já descreve o subtipo, o texto não.

**🔁 Como reproduzir**

RenderText de um finding com Subtype data_structure.

**✅ Exemplo de correção**

```
Mesmo tratamento de A1: entrada de catálogo por subtipo (ex.: 'Laço sobre estrutura de dados consome {valor} da CPU em acesso a mapa, hash ou cópia de memória') e golden nos dois idiomas.
```

**🧪 Testes de regressão**

TestTextRender com casos idle e data_structure, comparando título e porquê completos.

**🔎 Validação**

Reproduzido com RenderText; texto lido na saída.

---

### [M2] cpu.busy_loop e cpu.hot_path disparam sobre as mesmas amostras (R7 não aplicada a R6)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual + QA
- **Área:** `detector/cpu/busyloop.go:35-76 · detector/cpu/hotpath.go:101-131 · RFC-0004 §5 R7`

**📋 Descrição**

R7 ordena R3, R2, R5, R4, R6, R1: amostra consumida por detector anterior não entra no R1. busyLoop.Detect não chama claim, então o laço da cobaia busyloop gera dois cartões (hot_path high com flat_share 0,99 e busy_loop medium com 1,09 núcleo), e a cobaia hotpath, que é um laço aritmético, também gera busy_loop (1,10 núcleo). O §10.1 diz que a ordem 'fica para a BE-F1-006', mas o conflito já existe com os dois detectores desta tarefa e nenhum teste fixa o comportamento esperado. Run ordena por Code, e 'cpu.busy_loop' < 'cpu.hot_path', então busy_loop rodaria antes de hot_path sem custo.

**💥 Impacto**

Cartão duplicado para o mesmo local; o texto de hot_path ('função quente') contradiz o de busy_loop ('laço sem bloqueio') para um defeito só.

**🔁 Como reproduzir**

Rodar hotPath e busyLoop sobre o perfil gravado de busyloop (go1.26 ou go1.27): dois achados na linha 24.

**✅ Exemplo de correção**

```
Em busyLoop.Detect, depois de decidir disparar: for cada amostra do grupo, claim(b).mark(índice); ou registrar em RFC-0004 §10.1 que R6 não consome e os dois disparam. Decidir com o owner; qualquer das duas escolhas precisa de teste.
```

**🧪 Testes de regressão**

TestBusyConsumesHotPath (ou TestBothFire), com perfil sintético de 0,95 núcleo, afirmando exatamente o conjunto de códigos esperado.

**🔎 Validação**

Reproduzido com teste temporário sobre os dois perfis gravados e as duas cobaias (removido).

---

### [M3] relPath depende do nome do diretório do checkout: a linha do usuário (ADR-0005) degrada em builds reais  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual + QA
- **Área:** `analysis/path.go:18-34 (BE-F0-005) · detector/cpu/live_integration_test.go`

**📋 Descrição**

Sem -trimpath, o arquivo vem absoluto e relPath só reconhece o diretório com o último elemento do módulo. Neste worktree (gopherscope-wt/BE-F1-005) os dois testes ao vivo falharam 6/6 com caminho 'github.com/fsvxavier/gopherscope-wt/BE-F1-005/internal/...'; num build em /app (Dockerfile com WORKDIR /app, muito comum) ou /builds/grupo/proj, o arquivo cai no nome-base ('main.go'), sem o diretório do pacote. A função e a linha continuam certas; o arquivo perde a ambiguidade (vários main.go). Nenhum caminho absoluto vaza.

**💥 Impacto**

Usuário real com binário construído em CI/Docker em diretório de outro nome recebe arquivo truncado; worktrees do próprio projeto (AGENTS.md §5) quebravam os testes ao vivo.

**🔁 Como reproduzir**

go test -tags=integration ./detector/cpu/ em checkout cujo diretório não se chama gopherscope.

**✅ Exemplo de correção**

```
Corrigido neste PR só no teste (commit fd21b45: underModule corta o caminho para o relativo ao módulo). Para o produto, recomendação: abrir tarefa de follow-up em BE-F0-005/relPath, sem bloquear este PR: quando o pacote do quadro está sob o módulo principal, o diretório relativo do pacote (pkg menos o módulo) é sufixo do diretório do arquivo, então o relativo = pkg relativo + '/' + nome-base, independente do nome do checkout; só 'package main' (pkg = 'main') continua dependendo do atalho.
```

**🧪 Testes de regressão**

Teste de relPath com /app/internal/x/a.go e pkg github.com/acme/foo/internal/x (espera internal/x/a.go) e com /builds/g/p/ como raiz.

**🔎 Validação**

Reproduzido: 6 falhas em -count=3 no worktree; 0 após o commit fd21b45 (5 execuções -count=1 ok).

---

## 🔵 Baixo (5)

### [B1] Janela de 1 s do hotpath gravado fica a 10% de min_cpu_total  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual + QA
- **Área:** `tools/record/main.go:34 · detector/cpu/recorded_test.go:17`

**📋 Descrição**

O perfil gravado do hotpath tem T = 1,10 s (go1.26) e 1,11 s (go1.27) com min_cpu_total = 1 s. Um 'make record' numa máquina carregada pode gravar T < 1 s, e TestRecorded passaria a ver só o idle. Os arquivos já commitados são determinísticos; o risco é na regravação.

**💥 Impacto**

Regravação instável de fixtures; falha de teste difícil de diagnosticar.

**🔁 Como reproduzir**

make record em máquina sob carga.

**✅ Exemplo de correção**

```
Recomendação: sim, subir a janela do hotpath para 2 s (como o busyloop, T ~ 2,2 s) e regravar; o custo é segundos no make record. Fica fora de BE-F1-005 se o owner preferir (muda analysis/testdata, usado pela F0).
```

**🧪 Testes de regressão**

Asserção em tools/record de que T >= 1,5 x min_cpu_total após gravar.

**🔎 Validação**

Totais lidos do perfil gravado por teste temporário.

---

### [B2] A cobaia hotpath é um laço aritmético, não a busca linear de RFC-0004 §9 T1  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual + QA
- **Área:** `internal/testprog/hotpath/main.go:22-30`

**📋 Descrição**

T1 pede busca linear em laço; a cobaia (da F0) gira uma multiplicação e por isso também aciona busy_loop. Não diferencia os dois detectores. Não é alteração deste PR.

**💥 Impacto**

Cobaia não prova que hot_path distingue de busy_loop.

**🔁 Como reproduzir**

Rodar busyLoop sobre o perfil gravado de hotpath: dispara com 1,10 núcleo.

**✅ Exemplo de correção**

```
Em tarefa futura, trocar o corpo por busca linear sobre fatia com chamadas a função da stdlib, ou registrar em §10.1 que T1 é atendido pelo laço aritmético.
```

**🧪 Testes de regressão**

Conferir que busyLoop não dispara sobre o perfil gravado de hotpath.

**🔎 Validação**

Reproduzido (ver M2).

---

### [B3] Código de reivindicações (claims) sem uso em produção e com mapa global por *Bundle  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual + QA
- **Área:** `detector/cpu/hotpath.go:92-135`

**📋 Descrição**

claim/mark só são chamados por TestOrder; claimsOf é um mapa global com mutex que só é liberado quando a BE-F1-006 mover o registro para analysis.Bundle (já declarado como shortcut). Nenhum vazamento hoje, porque nada chama claim em produção.

**💥 Impacto**

Superfície morta e estado global até a BE-F1-006.

**🔁 Como reproduzir**

Procurar chamadores de claim fora de _test.go: nenhum.

**✅ Exemplo de correção**

```
Aceitável; a BE-F1-006 deve remover o mapa global.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Leitura do código.

---

### [B4] busy_max_depth = 4 não cobre laço dentro de handler HTTP  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual + QA
- **Área:** `detector/cpu/busyloop.go:81-97`

**📋 Descrição**

A profundidade conta todos os quadros abaixo do laço, inclusive runtime.goexit. Um laço sob net/http (conn.serve, serverHandler, ServeHTTP, mux, handler) tem profundidade acima de 4 e não dispara. É calibração, não defeito (ADR-0013 §2).

**💥 Impacto**

Falso negativo para busy loop em handler.

**🔁 Como reproduzir**

Perfil sintético com seis quadros abaixo do laço.

**✅ Exemplo de correção**

```
Calibrar com cobaia de handler em BE-F1-016; documentar no guia que a regra cobre goroutines de trabalho.
```

**🧪 Testes de regressão**

Caso sintético em handler quando o limiar for calibrado.

**🔎 Validação**

Leitura do código.

---

### [B5] Pacote público analysis/analysistest fora de Arquivos e fora de ADR-0017; cobertura 94,7%  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual + QA
- **Área:** `analysis/analysistest/*`

**📋 Descrição**

O Plano dizia 'nenhum outro arquivo', mas o archtest r4 proíbe o pprof fora de analysis, então o construtor de perfis de teste precisa viver sob analysis/. A solução é correta e a diferença está declarada no PR. Ressalvas: o pacote é exportado e não aparece em ADR-0017 nem em RFC-0003 (superfície pública nova), e a cobertura é 94,7% (ramo de panic), abaixo dos 98% exigidos do módulo raiz a partir de BE-F1-015.

**💥 Impacto**

Superfície pública não registrada.

**🔁 Como reproduzir**

go doc ./analysis/analysistest; go test -cover.

**✅ Exemplo de correção**

```
Registrar o pacote em RFC-0003 §10.1 (dono de analysis) e cobrir o ramo de erro ou justificá-lo; considerar internal/ se o archtest r4 permitir.
```

**🧪 Testes de regressão**

Teste do panic de codificação, ou nota no doc.

**🔎 Validação**

Cobertura medida; grep por 'analysistest' em Arch/ sem ocorrências fora da tarefa.

---


## ❌ Descartados (falsos-positivos)

### [D1] Teste ao vivo de busy com 0,9 de núcleo instável sob -race

- **Área:** `detector/cpu/live_integration_test.go`

**Motivo:** Refutado: 5 execuções -count=1 com -race e a tag integration passaram; as falhas vistas eram do caminho do arquivo (M3). Cuidado: -count=3 com -timeout 30s chega a 29,5 s (cada rodada leva ~10 s), então -count>=3 estoura o timeout; é limite do comando, não instabilidade.

---

### [D2] R6 com >= (0,90 exato dispara) contra o roteiro

- **Área:** `detector/cpu/busyloop.go:62`

**Motivo:** Legítimo: R6 diz 'pelo menos'; vale RFC > Plano e o §10.1 registra. Aritmética exata: 9e9/10e9 == 0.9.

---

### [D3] Entradas novas em RFC-0004 §10.1

- **Área:** `Arch/RFC/RFC-0004-detectores-de-cpu.md`

**Motivo:** Legítimas: são revisões registradas (não edição silenciosa), cada limiar novo está na tabela com padrão e declarado com domínio (ratio 0..1, count >= 0/1) conforme ADR-0013; nenhuma muda regra aceita sem apontar a leitura. Ressalva: a leitura estreita de share(cum) (só lowlevel) é interpretação, bem sinalizada.

---


---

## Escopo, verificação e veredito (complemento do revisor)

**Revisado:** PR #13, branch `feat/BE-F1-005` (base `develop`, merge-base a6fd91e), tarefa BE-F1-005, 4 commits do autor (35b379f, 65c06b2, 4448e27, 994c38e) + 1 commit do revisor (fd21b45). Skills: `.claude/skills/anti-hallucination`, `pr-review`, `golang-profile-cpu`, `go-pprof-profiling`, `go-performance-evidence` (SKILL.md lidos).

**Testes, lint e validadores (saída real):**
- `make build test lint archtest doc-check acervo-check coverage-check` -> `EXIT=0`; `golangci-lint`: `0 issues.`; `check_ids` OK (59 IDs, 167 arquivos); `check_order` OK (57 tarefas); `check_tarefas` OK (57/57).
- `go test -race -cover ./detector/cpu/...` -> `ok ... coverage: 99.1% of statements`; `analysis/analysistest` 94,7%.
- `go test -tags=integration -race -timeout 30s ./detector/cpu/... -count=1` x5 -> `ok` (10,8 a 11,5 s). Antes do commit fd21b45, neste worktree, 6 de 6 testes ao vivo falhavam só pelo caminho do arquivo (M3). `-count=3` leva 29,5 s e encosta no `-timeout 30s`.
- `go vet ./...` ok; `gofmt -l .` vazio; `go mod tidy && go mod verify` -> `all modules verified`, sem diff; `go 1.26.0`.

**Foco da tarefa:** TestIdle (T8), TestHotLine (R1, linha de maior valor), TestHotThresholdExact (`>` em R1), `>=` em R6 (RFC vence o roteiro), confiança sempre medium e `Evidence.Threshold` presente: conferidos nos testes e no código. Três casos sintéticos, cobaia que dispara e versão corrigida que não dispara (AssertNoFinding, idle filtrado), perfis gravados 1.26/1.27 e guias revisados: presentes. Dourado de texto: só título e guia dos casos flat e busy (ver A1, M1).

**Documentação (AGENTS.md §7, §7.2):** cabeçalho de arquivo, doc.go com os códigos e regra de detector com RFC, limiar e exemplo numérico no godoc de `Detect` (hot_path: 2,0 s de 10,0 s = 0,20; busy_loop: 9,5 s em 10 s = 0,95): conforme. Os limiares novos têm padrão e domínio (ADR-0013).

**Pontos declarados no PR:**
1. `idle` sem texto: ver A1; texto proposto no achado, mais a alternativa de `Report.Warnings`.
2. Janela de 1 s: aceitável hoje, subir para 2 s (B1).
3. `relPath`: ver M3; vira follow-up de BE-F0-005 com a regra por sufixo do pacote.
4. `analysis/analysistest` fora de Arquivos: aceitável (archtest r4 obriga), registrar o pacote (B5).
5. Perfis `analysis/testdata/hotpath` regravados: testes da F0 seguem verdes; sem objeção.
6. Teste ao vivo de busy sob -race: estável em 5 execuções (D1).

**Veredito: aprovado com ressalvas.** Sem crítico. Ressalvas a tratar ou registrar antes de renderizar relatórios: A1 e M1 (texto por subtipo), M2 (R7 entre R6 e R1: decidir e testar), M3 (follow-up de relPath). Baixos a critério do owner.

**Sem conferência:** mutation testing (gremlins não rodado); a afirmação de 79%/21% das linhas 27/26 do §10.1 não foi refeita; `go1.27` só pelos perfis gravados (a máquina roda uma versão local do Go).
