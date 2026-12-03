# Code Review — PR #115

**PR:** [fix(tracex): testes com integration e -race com folga no limite de 30 s (M2 da revisão do PR #110)](https://github.com/fsvxavier/gopherscope/pull/115)
**Merge:** `fix/tracex-test-time` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 22:20:15

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Comentário do t.Parallel em TestSummaryGolden dá a razão errada (a ordem dos testes)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5), foco: t.Parallel e medição de heap
- **Área:** `tracex/summary_units_test.go:728`

**📋 Descrição**

O comentário diz que os testes de memória constante 'run before, not alongside' os subtestes. A garantia real não é a ordem: pela semântica de testing.T.Parallel, um subteste paralelo só retoma quando a função do pai retorna e o pai só termina depois dele, e o próximo teste de nível superior (sequencial) só começa depois do pai. Os testes de nível superior paralelos ficam pausados até todos os sequenciais terminarem. Os três TestConstantMemory* não chamam t.Parallel, então nunca se sobrepõem aos subtestes, em qualquer ordem de arquivo.

**💥 Impacto**

Nenhum hoje. Se alguém marcar um TestConstantMemory* como paralelo, o comentário sugere que a ordem protege, e não protege: o pico de heap (runtime.GC e ReadMemStats em summary_integration_test.go:189-193) seria contaminado pelos subtestes do golden.

**🔁 Como reproduzir**

Leitura: go doc testing.T.Parallel; grep t.Parallel em summary_integration_test.go (nenhum).

**✅ Exemplo de correção**

```
-			t.Parallel() // no heap measure here: the constant-memory tests run before, not alongside, these subtests
+			t.Parallel() // safe next to the heap measures: they are sequential top-level tests, and these subtests finish inside TestSummaryGolden
```

**🧪 Testes de regressão**

Nenhum necessário; o archtest poderia proibir t.Parallel em arquivo com runtime.GC, mas é desproporcional.

**🔎 Validação**

Confirmado por leitura de go doc testing.T.Parallel e grep. Não bloqueia.

---

### [B2] Nome de subteste é o caminho do arquivo, com barras e '..'  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `tracex/waitkey_test.go:164`

**📋 Descrição**

t.Run(path, ...) usa 'testdata/go1.26/hotpath.trace' e '../detector/rt/...' como nome. O testing trata '/' como separador de níveis, então -run 'TestAppendWaitKeyMatchesReference/hotpath' não seleciona um trace de forma óbvia, e o '..' é reescrito na saída.

**💥 Impacto**

Só ergonomia ao depurar um trace; a falha continua atribuída ao subteste certo e a mensagem do Fatalf traz o caminho.

**🔁 Como reproduzir**

go test -v -run TestAppendWaitKeyMatchesReference ./tracex/ e ler os nomes.

**✅ Exemplo de correção**

```
t.Run(strings.TrimPrefix(filepath.ToSlash(path), "../detector/rt/testdata/recorded/"), ...) ou usar ver+"/"+filepath.Base(path), como TestSummaryGolden.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Leitura do diff e execução com -v.

---


## ❌ Descartados (falsos-positivos)

### [D1] A chave de dedup poderia colidir e pular uma pilha em silêncio

- **Área:** `tracex/waitkey_test.go:100-125`

**Motivo:** Refutado: a chave escreve cada texto com o comprimento e termina cada quadro com ';', então a análise é única (injetiva). Provado por argumento e por TestAppendDedupKeyInjective (adicionado nesta revisão; falha se o comprimento sair). Contagem de pilhas distintas igual à de refWaitKey nos 16 traces.

---

### [D2] t.Parallel em TestSummaryGolden interfere na medição de heap

- **Área:** `tracex/summary_units_test.go:728`

**Motivo:** Refutado: os testes de memória são de nível superior sequenciais e nunca rodam junto dos subtestes (ver B1 para o comentário).

---

### [D3] Mutação em appendWaitKey deixou de ser pega

- **Área:** `tracex/summary.go:718`

**Motivo:** Refutado: três mutações (separador 0 para 1, ':' para ';', linha fixa em 0) falham em TestAppendWaitKeyMatchesReference; revertidas.

---


---

## Revisão: escopo, medições e veredito

**Revisado:** PR #115, branch `fix/tracex-test-time` (commit `4a08b3b`), base `develop`; trata a ressalva M2 da revisão do PR #110 (tempo de `go test -tags=integration -race ./tracex/`). Skills lidas: `anti-hallucination`, `pr-review`, `go-performance-evidence`, `go-concurrency-safety` (com as referências `measurement.md` e `checks.md`).

**Veredito: aprovado** (dois achados Baixos, nenhum bloqueia).

**Complemento da revisão:** acrescentei `TestAppendDedupKeyInjective` em `tracex/waitkey_test.go` (16 casos adversariais: prefixo de comprimento, separadores `:` e `;` dentro do texto, dígitos de linha). Prova negativa: sem o comprimento em `appendLenText`, ele falha em 3 pares.

### Medições (3 rodadas cada, `-count=1`, mesma máquina, em série, WSL2)

| Comando | develop (base) | PR #115 |
|---|---|---|
| `go test -tags=integration -race -timeout 30s ./tracex/` | 26,4 s; 26,3 s; 24,8 s (parede 27,5; 26,8; 25,4) | 17,6 s; 17,6 s; 18,2 s (parede 18,2; 18,4; 18,8) |
| `go test -race -timeout 30s ./tracex/` | 8,9 s; 9,7 s; 9,1 s | 3,8 s; 3,8 s; 3,7 s |

Rodadas extras do PR com o teste novo: 18,4 s, 16,7 s e 17,2 s. Variância do PR no integration+race: 16,7 a 18,4 s; folga de 11,6 a 13,3 s sob o limite de 30 s (pior caso medido 18,4 s). A base ficou entre 24,8 e 26,4 s, sem folga confortável.

Diferença para o relato do PR (14,0 a 15,1 s no integration+race): minhas rodadas ficaram 2 a 3 s acima, na mesma ordem de grandeza e na mesma direção do ganho (cerca de 30% a menos no integration+race e 60% a menos no race comum). O relato não é reproduzido ao segundo; o ganho e a folga sim.

### Pontos críticos

1. **Injetividade da chave de dedup:** confirmada. A chave é `len:reason` e, por quadro, `len:func len:file line;`. Cada texto tem o comprimento antes, o inteiro termina em `;`, então a análise da cadeia é única e duas pilhas distintas nunca colidem. A dedup antiga usava `refWaitKey`, que não é injetiva por construção; a nova é igual ou mais estrita, e o conjunto verificado não encolhe. Contagem de pilhas distintas por trace (16 traces, Go 1.26 e 1.27) idêntica à contagem por `refWaitKey` (29, 34, 31, 63, 29, 30, 36, 32, 33, 34, 33, 52, 28, 30, 37, 32). As linhas 0, 1, 9, 10, 65535, -1, o caso original e o caso com prefixo continuam em `TestAppendWaitKeyMatchesReference`.
2. **Mutação em `appendWaitKey`:** pega. Separador `0` para `1`, `':'` para `';'` e linha fixa em 0: as três falham em `TestAppendWaitKeyMatchesReference`; revertidas (`git status` limpo em `summary.go`).
3. **`t.Parallel` em `TestSummaryGolden`:** seguro. `go doc testing.T.Parallel`: o teste paralelo roda só com outros paralelos e pausa até os não paralelos terminarem. Os `TestConstantMemory*` (`summary_integration_test.go:29,38,47`) não são paralelos; os subtestes do golden terminam dentro do pai, antes do próximo teste de nível superior; os paralelos de nível superior só começam depois de todos os sequenciais. Sem sobreposição com `runtime.GC` e `ReadMemStats` (`summary_integration_test.go:189-193`), em qualquer ordem. O comentário cita a razão errada (B1). Com `-update`, cada subteste grava um golden próprio e `MkdirAll` é seguro em paralelo.
4. **Concorrência dos subtestes:** cada subteste lê o seu trace e usa `seen`, `scratch` e `key` locais; sem estado compartilhado mutável; variável de laço por iteração (`go 1.26.0`). `-race` limpo.

### Verificação

| Comando | Resultado |
|---|---|
| `go test -race -timeout 30s ./...` | todos ok |
| `go test -tags=integration -race -timeout 30s -count=1 ./tracex/` (3x após o teste novo) | ok: 18,4 s; 16,7 s; 17,2 s |
| `make lint` | 0 issues (módulo raiz e `tests/live`) |
| `make doc-check` | ok |
| `gofmt -l .`, `go vet ./tracex/` | limpos |

**Documentação do código (§7):** `distinctTransitions`, `appendDedupKey` e `appendLenText` têm cabeçalho godoc que começa pelo nome e explica a lógica não óbvia (injetividade, por que a chave não é a de `appendWaitKey`); arquivo com cabeçalho; sem identificador exportado novo.

**Sem conferência:** `go mod tidy && go mod verify` (nenhum `go.mod` tocado); satélites; CI remoto; `make mutation` (as três mutações foram manuais); outras versões do Go (só o toolchain local 1.27.x); `make e2e` e `live`.
