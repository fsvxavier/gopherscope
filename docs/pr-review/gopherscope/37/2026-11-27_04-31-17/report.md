# Code Review — PR #37

**PR:** [BE-F1-017: infraestrutura de exemplos, sucesso e problemas de CPU e memória (rodada 2)](https://github.com/fsvxavier/gopherscope/pull/37)
**Merge:** `feat/BE-F1-017` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 04:31:17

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

### [M1] bytes.(*Buffer).grow e bytes.growSlice no catálogo fazem Write de buffer grande virar mem.read_all  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: os três nomes novos do catálogo; readOwner
- **Área:** `detector/mem/patterns.go:62-66 · detector/mem/patterns.go:370-379`

**📋 Descrição**

readOwner aceita a amostra quando o primeiro quadro fora do runtime, da folha, é do catálogo. bytes.growSlice é chamado por bytes.(*Buffer).grow, e este por Write, WriteString, WriteByte, WriteRune, Grow e ReadFrom (bytes/buffer.go do Go 1.26.5 e 1.27.4, linhas 144-327). Como o primeiro quadro não-runtime de qualquer crescimento do Buffer é growSlice, a regra passa a contar toda alocação de crescimento de bytes.Buffer, não só a de ReadFrom. O comentário do catálogo e a entrada de RFC-0005 §10.1 afirmam que essas funções são 'a alocação de ReadFrom', o que a fonte desmente.

**💥 Impacto**

Um serviço que monta uma resposta grande em bytes.Buffer por Write (por exemplo encoding/json, que usa Buffer interno) e passa de mem.readall_min_bytes com objeto médio acima de mem.readall_avg_object_bytes recebe mem.read_all com texto de 'leitura inteira do conteúdo' num local que não lê nada. Falso positivo novo, introduzido pela rodada 2; antes a regra exigia ReadFrom na pilha.

**🔁 Como reproduzir**

Teste temporário em detector/mem: allocSample com pilha mallocgc, runtime.growslice, bytes.growSlice, bytes.(*Buffer).grow, bytes.(*Buffer).Write, quadro do usuário; 33 objetos, 528 MiB. Saída: findings=1, mem.read_all.

**✅ Exemplo de correção**

```
Exigir ReadFrom na pilha para os dois nomes internos do Buffer: em readOwner, para f em {bytes.(*Buffer).grow, bytes.growSlice}, aceitar só se algum quadro mais abaixo na pilha for bytes.(*Buffer).ReadFrom. Alternativa: tirar os dois do catálogo e contar a amostra cujo primeiro quadro não-runtime é bytes.(*Buffer).ReadFrom apenas quando não houver grow na frente (decisão do owner, mexe na regra do RFC).
```

**🧪 Testes de regressão**

Sintético: Write sob usuário, mesmo volume, sem achado; ReadFrom > grow > growSlice, com achado. Os dois testes atuais continuam valendo.

**🔎 Validação**

Reproduzido com a sonda descrita. Não corrigido no commit: muda a regra de RFC-0005 §10.1 e exige decisão do owner.

---

## 🔵 Baixo (4)

### [B1] Comentário e RFC dizem que os.readFileContents é do Go 1.27; existe desde o 1.26.0  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: conferir os nomes na fonte
- **Área:** `detector/mem/patterns.go:57-58 · Arch/RFC/RFC-0005-detectores-de-memoria.md:102`

**📋 Descrição**

os/file.go define readFileContents nos toolchains 1.26.0, 1.26.2, 1.26.5, 1.27.0 e 1.27.4 (grep -c = 3 em todos). O texto dizia 'o laço de os.ReadFile no Go 1.27'.

**💥 Impacto**

Documentação enganosa sobre a versão; o catálogo em si está certo para as duas versões suportadas.

**🔁 Como reproduzir**

grep -n readFileContents $GOMODCACHE/golang.org/toolchain@v0.0.1-go1.26.5.linux-amd64/src/os/file.go

**✅ Exemplo de correção**

```
Corrigido neste review: 'presente desde o Go 1.26.0', com as versões conferidas.
```

**🧪 Testes de regressão**

Nenhum (texto).

**🔎 Validação**

Leitura da fonte nos cinco toolchains do modcache.

---

### [B2] Texto de processo na entrada de RFC-0005 §10.1: 'a sair na entrega do exemplo' e 'abaixo' apontando para cima  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: texto de processo removido
- **Área:** `Arch/RFC/RFC-0005-detectores-de-memoria.md:102 · :104`

**📋 Descrição**

A entrada de 2026-11-27 terminava com 'Medição do exemplo: a sair na entrega do exemplo.' (marcador de trabalho a fazer). A entrada seguinte dizia que a causa foi isolada 'na entrada abaixo', mas a entrada está acima.

**💥 Impacto**

RFC aceito com pendência declarada e referência cruzada errada.

**🔁 Como reproduzir**

Ler as duas entradas.

**✅ Exemplo de correção**

```
Corrigido neste review: medição registrada (5 de 5 sem -race; make examples 2 de 2 com -race) e 'acima'.
```

**🧪 Testes de regressão**

Nenhum (texto).

**🔎 Validação**

Leitura do RFC.

---

### [B3] Where (exampletest) sem teste unitário  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: (process) para Location vazio
- **Área:** `tools/examples/exampletest/report.go:98-104`

**📋 Descrição**

Where é usado por 14 exemplos, mas só era exercitado indiretamente pelos exemplos; nenhum teste em report_test.go cobria o ramo '(process)'.

**💥 Impacto**

O ramo '(process)' podia regredir sem teste dedicado.

**🔁 Como reproduzir**

grep Where tools/examples/exampletest/*_test.go: sem ocorrência.

**✅ Exemplo de correção**

```
Corrigido neste review: TestWhere em report_test.go (caminho com arquivo e Location vazio).
```

**🧪 Testes de regressão**

TestWhere.

**🔎 Validação**

Executado: go test -race ./tools/examples/exampletest/ passa.

---

### [B4] RFC-0005 §5 R3 ainda lista só três nomes e não descreve o primeiro quadro fora do runtime  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: entrada do RFC-0005 §10.1
- **Área:** `Arch/RFC/RFC-0005-detectores-de-memoria.md:48`

**📋 Descrição**

O corpo da regra R3 diz 'Seleciona amostras com io.ReadAll, os.ReadFile ou bytes.(*Buffer).ReadFrom'. A regra vigente está só em §10.1. Quem lê R3 não vê a regra nem os três nomes novos.

**💥 Impacto**

Leitor do RFC-0005 implementa ou documenta a regra antiga.

**🔁 Como reproduzir**

Ler §5 R3 e §10.1.

**✅ Exemplo de correção**

```
Acrescentar a R3 uma remissão a §10.1 (decisão de 2026-11-27), junto com a resolução de M1.
```

**🧪 Testes de regressão**

Nenhum (texto).

**🔎 Validação**

Não corrigido: o texto de R3 depende da decisão de M1.

---


## ❌ Descartados (falsos-positivos)

### [D1] Pular runtime/* esconde um alocador legítimo

- **Área:** `detector/mem/patterns.go:384-386`

**Motivo:** As alocações sempre têm quadros de runtime no topo (mallocgc, growslice, makeslice); o primeiro quadro não-runtime é o chamador no código do usuário ou da biblioteca. Um alocador legítimo fora do runtime não é pulado. internal/runtime/ é coberto pelo prefixo.

---

### [D2] Supressão de mem.alloc_churn em fusion.go

- **Área:** `fusion.go:14-39`

**Motivo:** Correta e testada (TestFuseDropsChurnUnderReadAll e TestFuseKeepsChurnWithoutReadAll), comparando o Location inteiro. O lugar faz sentido: só o pacote raiz vê os achados de todos os detectores, e fuse já fazia a supressão de goroutine_leak sob io.*.

---

### [D3] Prova do reject nos blocos -fixed não discrimina

- **Área:** `tools/examples/exampletest/readme.go:140-160`

**Motivo:** Reject é avaliado após Expect; (?s).* mais reject do código falha se o -fixed imprimir o código. Os blocos que saem vazios usam ^$, que não casa saída com conteúdo. TestParseCommandsReadsReject cobre a leitura do atributo.

---

### [D4] Versão corrigida com achado de severidade high ou critical

- **Área:** `examples/*/output-fixed/report.json`

**Motivo:** Lidos os 11 report.json de -fixed: só problem-mem-alloc-churn (cpu.busy_loop medium) e problem-mem-read-all (mem.alloc_churn medium) têm achado; nenhum high nem critical.

---


---

## Escopo, verificações e veredito (rodada 2)

**Revisado:** PR #37, branch `feat/BE-F1-017`, tarefa BE-F1-017, commits `b9d0719`, `45d311d`, `70fdbd0` e `1a17b57` (desde `53ee1dd`; os merges da develop ficaram de fora). Relatório da rodada 1: `docs/pr-review/gopherscope/37/2026-11-27_02-37-12/`.

| Verificação | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check integration` | todos com código 0; cobertura 99.4% (limiar 98%); lint 0 issues; 58/58 tarefas conferidas |
| `GOFLAGS=-count=1 make examples` (com `-race`), duas vezes | 2 de 2 passaram |
| `problem-mem-read-all`, `go test -count=1`, cinco vezes | `mem.read_all` disparou 5 de 5 (12,2 s; 12,2 s; 12,2 s; 11,9 s; 11,9 s) |
| `make mutation PKG=./detector/mem/` | **não verificado**: o gremlins v0.6.0 entra em pânico em `executor.go:165` ("error, this is temporary") nas duas tentativas, com e sem TMPDIR próprio; a causa é do ambiente ou da ferramenta e não foi isolada |
| Versões corrigidas com achado high ou critical | nenhuma (11 `output-fixed/report.json` lidos) |
| `os.readFileContents`, `bytes.(*Buffer).grow`, `bytes.growSlice` na fonte | existem no Go 1.26.0, 1.26.2, 1.26.5, 1.27.0 e 1.27.4; ver M1 sobre o uso de `grow` e `growSlice` |
| Documentação do código (AGENTS.md §7) | `make doc-check` ok; godoc de `readOwner`, `isRuntimeFrame`, `Where` e `fuse` presente |

**Correções pequenas feitas na revisão:** B1 (versão do Go no comentário e no RFC), B2 (texto de processo e "abaixo"), B3 (`TestWhere`).

**Veredito: aprovado com ressalvas.** A ressalva é M1: a entrada de `bytes.(*Buffer).grow` e `bytes.growSlice` no catálogo faz o crescimento por `Write` de um `bytes.Buffer` grande ser lido como `mem.read_all`; precisa de decisão do owner antes de a regra ser dada como fechada. B4 depende dessa decisão. O mutation testing de `detector/mem` não pôde ser conferido.
