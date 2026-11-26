# Code Review — PR #5

**PR:** [BE-F0-004: leitura de perfil, ProfileView e estatísticas](https://github.com/fsvxavier/gopherscope/pull/5)
**Merge:** `feat/BE-F0-004` → `feat/BE-F0-003` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 12:07:12

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] Nome de valor desconhecido devolve 0/nil em silêncio (RFC-0003 §3 pede erro claro)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: RFC-0003 §10.1 / TestValueByName
- **Área:** `analysis/stats.go:15-17 · analysis/stats.go:43-46 · Arch/RFC/RFC-0003-analise-e-atribuicao.md:131`

**📋 Descrição**

RFC-0003 §3 diz que o código 'falha com erro claro se o nome não existir'. Total devolve 0 e TopFlat/TopCum devolvem nil quando o nome não está em v.index, e parse não valida os nomes que os detectores usam. A revisão de 2026-11-26 do RFC §10.1 é honesta e bem justificada (a assinatura de §4.1 não tem canal de erro) e registra a lacuna, mas deixa a decisão em aberto; a decisão é barata agora e cara depois de BE-F0-005..F1 consumirem a API.

**💥 Impacto**

Um detector com nome de valor digitado errado (ex.: 'inuse_bytes' em vez de 'inuse_space') ou perfil de versão futura do Go que renomeie o tipo recebe total 0 e topo vazio: o detector 'não dispara' e o relatório sai verde, sem sinal de que a leitura falhou. É o modo de falha que o foco de revisão 'valor por nome' quer evitar.

**🔁 Como reproduzir**

v.Total("nope") == 0 e v.TopFlat("nope", 5) == nil, sem erro (já coberto por TestValueByName como comportamento aceito).

**✅ Exemplo de correção**

```
Opção A (menor): expor v.Has(value string) bool (ou os detectores consultam Values()) e exigir a checagem na construção do detector.
Opção B: Total(value string) (int64, error) com ErrUnknownValue; TopFlat/TopCum idem. Exige revisão registrada em RFC-0003 §4.1 e ajuste das assinaturas antes de BE-F0-005 consumir.
```

**🧪 Testes de regressão**

TestValueByName passa a afirmar errors.Is(err, ErrUnknownValue) (opção B) ou Has("nope")==false (opção A).

**🔎 Validação**

Lido stats.go e RFC-0003 §3, §4.1 e §10.1 (linhas 37, 53-55, 131). Decisão do owner; não corrigido nesta revisão.

---

## 🔵 Baixo (4)

### [B1] Comando de regravação dos fixtures não está registrado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: gerador reprodutível; Lacuna da tarefa
- **Área:** `analysis/testdata/gen/main.go:1 · analysis/testdata/cpu.go1.27.pprof.top.txt:1 · corpo do PR`

**📋 Descrição**

A Lacuna da tarefa pede registrar na entrega o comando usado. O cabeçalho de gen/main.go diz só 'run by hand with go run'; os .top.txt registram o comando do pprof mas não o do gerador; o corpo do PR não traz o comando. Os flags (-kind cpu|heap, -o) só se descobrem lendo o código. Além disso, o fixture de CPU é reprodutível no workload e na ordem relativa (A>B>C>D>E), não nos bytes (valores de nanossegundos variam por execução); o de heap reproduz exatamente (conferi: allocA=25174269B, igual ao gravado).

**💥 Impacto**

BE-F0-008 (make record) e quem regravar não têm o comando canônico; risco de regravar com flags diferentes e divergir das anotações.

**🔁 Como reproduzir**

go run ./analysis/testdata/gen -kind heap -o heap.pprof (descoberto lendo o fonte).

**✅ Exemplo de correção**

```
No godoc de gen/main.go: 'Run from the repository root: go run ./analysis/testdata/gen -kind cpu -o analysis/testdata/cpu.go1.27.pprof (and -kind heap ...). After regenerating, rewrite the .top.txt with the commands on their first lines. The CPU values vary per run; only the order is stable.'
```

**🧪 Testes de regressão**

Nenhum (documentação).

**🔎 Validação**

Executei o gerador em heap e comparei com go tool pprof -top: valores idênticos aos do fixture.

---

### [B2] gen/main.go reprova no golangci-lint fora do gate (errcheck, unused)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** QA lint
- **Área:** `analysis/testdata/gen/main.go:14 · analysis/testdata/gen/main.go:125`

**📋 Descrição**

golangci-lint run ./analysis/testdata/gen/ acusa errcheck em 'defer f.Close()' (linha 125) e unused em 'var sink' (linha 14; só é escrito). make lint passa porque ./... ignora testdata, então o gate não vê.

**💥 Impacto**

Nenhum no gate; ruído se o gerador for promovido a pacote em BE-F0-008. Observação: o Close do arquivo de perfil sem checagem pode ocultar falha de escrita.

**🔁 Como reproduzir**

golangci-lint run ./analysis/testdata/gen/

**✅ Exemplo de correção**

```
Fechar com checagem de erro antes do return e tornar sink lido (//nolint:unused com justificativa ou runtime.KeepAlive).
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Saída do golangci-lint: 2 issues (errcheck: 1, unused: 1).

---

### [B3] Código escrito antes dos testes: não há commit vermelho  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: TDD declarado
- **Área:** `commits cb345ea e e09251e`

**📋 Descrição**

Os passos 2 e 6 (ver falhar) estão marcados [x], mas cb345ea traz testes e implementação juntos, e e09251e traz teste e fixtures juntos; o estado vermelho não é verificável no histórico. O implementador declarou o desvio.

**💥 Impacto**

Processo, não correção. Mitigação: as provas negativas funcionam. Reexecutei a mutação 'somar cum por quadro' em stats.go: TestCumRecursion falha com 'TopCum = [{f 21} {main 7}]; quer [{f 7} ...]'.

**🔁 Como reproduzir**

git log --stat feat/BE-F0-003..HEAD

**✅ Exemplo de correção**

```
Nas próximas tarefas, commitar o teste vermelho primeiro (ou registrar a saída do passo 2 na entrega).
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Mutação aplicada e revertida (git status limpo).

---

### [B4] Texto da tarefa ainda descreve FuncStat{Flat,Cum}; diferenças não listadas  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: arquivos/diferenças
- **Área:** `Arch/Plano/Backend/Tarefas/F0/BE-F0-004.md:15 e :4`

**📋 Descrição**

O campo Interfaces do arquivo da tarefa continua com 'FuncStat struct{ Function string; Flat, Cum int64 }' e Total/Top* sem erro; a diferença está só no RFC §10.1 e no PR. A linha de status continua 'pendente' (Passo 8 aberto), onde a instrução manda listar as diferenças.

**💥 Impacto**

Quem executar BE-F0-005 a partir do arquivo da tarefa vê uma interface que não existe (report.FuncStat tem Function e Value).

**🔁 Como reproduzir**

Ler a linha 15 do arquivo da tarefa.

**✅ Exemplo de correção**

```
Ao fechar o Passo 8: 'Concluída em ... (PR #5). Diferenças: report.FuncStat{Function,Value} no lugar de analysis.FuncStat{Flat,Cum} (RFC-0003 §10.1); valor desconhecido devolve 0/nil.'
```

**🧪 Testes de regressão**

python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend

**🔎 Validação**

Diff do arquivo da tarefa: só marcações [x].

---


## ❌ Descartados (falsos-positivos)

### [D1] Panic com Line.Function nulo

- **Área:** `analysis/view.go:68`

**Motivo:** Refutado: montei perfil com Line sem Function; profile.ParseData devolve 'location id: 1 has a line with nil function', que parse transforma em ErrInvalidProfile. Sem panic.

---

### [D2] Versão do pprof fixada é risco de segurança/estabilidade

- **Área:** `go.mod:5`

**Motivo:** Não é defeito. Pseudo-versão de 2026-08-02 (go 1.25.0) funciona e o módulo upstream não tem tags; ver análise no relatório.

---

### [D3] Revisões de 2026-11-26 no RFC-0003 §10.1 são ilegítimas

- **Área:** `Arch/RFC/RFC-0003-analise-e-atribuicao.md:130-131`

**Motivo:** Refutado: seguem o formato de §10.1 (data, tarefa, motivo), não editam o corpo do RFC e as duas divergências são reais (report.FuncStat já existia com Function/Value na BE-F0-003; §4.1 sem canal de erro).

---


---

## Escopo revisado

PR #5, branch `feat/BE-F0-004` (base `feat/BE-F0-003`), commits `cb345ea` e `e09251e` (HEAD `e09251e`), tarefa BE-F0-004. Lido: tarefa, RFC-0003 (§3, §4.1, §10.1 inclusive as duas revisões de 2026-11-26), ADR-0003, `analysis/*.go`, testes, gerador, fixtures e `.top.txt`, `go.mod`. Skills: `.claude/skills/anti-hallucination/SKILL.md`, `.claude/skills/pr-review/SKILL.md`, `.claude/skills/go-pprof-profiling/SKILL.md` (flat = próprio, cum = próprio mais chamados).

## Pontos do foco

- **cum uma vez por amostra:** correto (`stats.go:56-62`, mapa `seen` por amostra). Mutação (contar por quadro) quebra `TestCumRecursion` com `cum(f)=21`; revertida.
- **Valor por nome:** `index[SampleType.Type]`, nunca por posição; `TestValueByName` cobre ordem trocada. Ver M1 para nome desconhecido.
- **ADR-0003:** `github.com/google/pprof/profile` só em `analysis` (input.go, view.go); `ProfileView` não expõe `profile.Profile`; `make archtest` verde.
- **Perfil inválido:** `ParseData` (que roda `CheckValid`) vira `ErrInvalidProfile`; `Line.Function` nulo também (D1).
- **Conferência com `go tool pprof`:** rodei `-top` e `-top -cum` sobre `cpu.go1.27.pprof` e `heap.go1.27.pprof`; os valores batem com as anotações e com `TestRecordedTop` (cpu: workA 580000000ns, workB 490000000ns, workC 350000000ns; heap: allocA 25174269B, allocB 20978557B, allocC 16782846B; main.main/runtime.main empatam em cum e saem por nome). O gerador em heap reproduz os bytes exatos. O fixture não tem recursão nem inlining; esses casos só têm teste sintético.
- **RFC-0003 §10.1:** as duas revisões são legítimas: formato correto, motivo verificável, sem editar o corpo do RFC; a segunda deixa a decisão como lacuna (M1).
- **go.mod / pprof fixado:** confirmei com `go get github.com/google/pprof@latest` em cópia descartável: `v0.0.0-20261118010117-084b33a85f63` declara `go 1.26.0` e faz o Go subir `go 1.26` para `go 1.26.0`. A versão fixada declara `go 1.25.0`. Riscos da fixação: pseudo-versão de agosto de 2026 fica para trás de correções do pprof, e um bot de dependências proporá o upgrade, que reescreve a diretiva. Opções: (A) manter a fixação, sem custo agora (recomendada até decisão do owner); (B) `go 1.26.0` no `go.mod`, equivalente ao mínimo 1.26 do ADR-0012 na prática, mas exige alterar `tools/checktree.sh:32` (`want_go="go 1.26"`) e o texto da BE-F0-001, o que é decisão do owner e não cabe neste PR. Sem mudança de diretiva, como pedido.
- **Arquivos fora de `Arquivos:`:** `go.mod`, `go.sum` (dependência permitida), `analysis/testdata/gen/main.go`, `*.top.txt`, RFC-0003 §10.1; todos justificados no PR.

## Resultados de QA (Go 1.27.4, `.tool-versions`)

| Comando | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check` | exit 0; lint `0 issues`; doc-check `ok`; check_ids `OK: 56 IDs`; check_order `OK: 54 tarefa(s)`; check_tarefas `OK: 54/54`; coverage `100.0%` |
| `go vet ./...` | sem saída |
| `gofmt -l .` | sem saída |
| `go mod tidy && go mod verify` | `all modules verified`, `git status` sem diff |
| `go test -race -timeout 30s -count=1 -cover ./analysis/...` | `ok ... coverage: 100.0% of statements` |
| `golangci-lint run ./analysis/testdata/gen/` | 2 issues (B2), fora do gate |

Testes unitários: nenhum faltava (cobertura 100%, bordas e provas negativas presentes); não acrescentei testes. Sem correção de código nesta revisão.

## Diferenças declaradas pelo implementador

Código antes dos testes (B3); pprof fixado em pseudo-versão que mantém `go 1.26` (análise acima); arquivos fora de `Arquivos:` (justificados); `report.FuncStat{Function,Value}` no lugar de `Flat,Cum` e `Total` sem erro (RFC §10.1, M1 e B4).

## Documentação do código (AGENTS.md §7, inglês)

Cabeçalho de arquivo presente em todo `.go` novo (input, view, stats, testes, gerador), separado de `package` por linha em branco; todo exportado documentado começando pelo nome (`Input`, `ErrUnknownKind`, `ProfileView`, `Total`, `TopFlat`, `TopCum`, `ByFunction`, etc.); regra com RFC citado (`RFC-0003 §3`, `§5 R1`, `R4`, `R10`). `make doc-check` ok. Ressalva: godoc do gerador sem o comando de uso (B1).

## Veredito

**Aprovado com ressalvas.** Núcleo correto e conferido contra o `go tool pprof`. Ressalvas: M1 (decisão do owner antes de BE-F0-005 consumir a API; pode ir como follow-up com revisão registrada no RFC), B1 a B4 (documentação/processo, sem bloqueio).
