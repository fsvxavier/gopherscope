# Code Review — PR #21

**PR:** [BE-F1-009: detectores de alocação (churn, string_concat, heap_escape, read_all)](https://github.com/fsvxavier/gopherscope/pull/21)
**Merge:** `feat/BE-F1-009` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 17:33:32

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **8**.

---

## 🟡 Médio (3)

### [M1] mem.kind_min_cpu_samples = 4 tem folga de 1 amostra sobre o mínimo medido, e sob CPU disputada o tipo se perde  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** QA: 5 execuções por teste ao vivo e carga concorrente
- **Área:** `detector/mem/patterns.go:61 · detector/mem/patterns.go:314 · Arch/RFC/RFC-0005-detectores-de-memoria.md §10.1 (item 3)`

**📋 Descrição**

O limiar é um número absoluto de amostras de CPU no local (4, ou 0,04 s a 100 Hz), e o mínimo medido sob -race foi 5. A folga é de 1 amostra (20%). Sem CPU suficiente no local, R5 e R4 não disparam e o tráfego cai em mem.alloc_churn com subtipo pool, ou seja, o achado muda de código em vez de sumir.

**💥 Impacto**

Em CI sobrecarregada, ou num processo real em que a CPU do local seja pouca na janela, a mesma cobaia dá mem.alloc_churn/pool em vez de mem.string_concat ou mem.heap_escape. O texto da sugestão muda (sync.Pool no lugar de strings.Builder). Em teste, flake do TestConcatLive.

**🔁 Como reproduzir**

go test -c -race -tags=integration -o mem.test ./detector/mem/ ; em detector/mem rode 8 processos em paralelo: mem.test -test.run '^TestConcatLive$' (e os outros quatro ao vivo). Em 3 rodadas de 8 processos (oversubscrição de 8 CPUs), TestConcatLive falhou em 2 de 6 instâncias: 'esperado mem.string_concat em internal/testprog/concat/main.go:30' e 'código mem.alloc_churn não esperado'. Sozinho: 0 falhas em 5 execuções de cada um dos cinco testes. Com os pacotes do módulo em paralelo (go test -tags=integration -race ./... três vezes): 0 falhas.

**✅ Exemplo de correção**

```
Opções, sem aplicar: (a) baixar o padrão para 2 ou 3 e provar a versão corrigida com 0 amostras (o corrigido mede 0, então a margem contra falso positivo é grande); (b) trocar a contagem absoluta por fração das amostras de CPU do local sob o auxiliar (por exemplo, pelo menos 20% das amostras do local), que não depende da carga; (c) manter 4 e documentar que o teste ao vivo exige máquina sem disputa, marcando-o para o job de integração com -p 1.
```

**🧪 Testes de regressão**

Teste ao vivo repetido sob carga (stress de 8 processos) como parte do job de integração; teste sintético com o limiar no limite já foi acrescentado nesta revisão (4 dispara, 3 não).

**🔎 Validação**

Reprodução empírica descrita acima; margem 5 vs 4 retirada do texto do RFC-0005 §10.1 e do comentário do código.

---

### [M2] Classificação por quadro chamado lê só runtime.growslice e os concatstring*; auxiliares novos do Go 1.27 viram pool ou somem  ·  🟡 Médio · P3

- **Estado:** Latente
- **Origem:** conferência na fonte do Go 1.27.4
- **Área:** `detector/mem/patterns.go:65-76 · detector/mem/patterns.go:178-193 · detector/mem/leak.go (catálogo mem.leak_slice)`

**📋 Descrição**

O Go 1.27.4 tem runtime.growsliceNoAlias, growsliceBuf e growsliceBufNoAlias (src/runtime/slice.go:303, 510, 547), que chamam growslice por baixo; e runtime.concatbyte2 a concatbyte5 e concatbytes (src/runtime/string.go:85-130) para a concatenação que produz []byte. O detector olha só o chamado direto do local: se ele for growsliceBuf, o subtipo vira pool; concatbyte* não entra em mem.kind_concat. growsliceNoAlias só é emitido com GOEXPERIMENT runtimefreegc, que está desligado no 1.27.4 (internal/goexperiment/exp_runtimefreegc_off.go); growsliceBuf é usado pelo compilador para buffer na pilha (cmd/compile/internal/ssagen/ssa.go:3942) e não conferi quando dispara por padrão.

**💥 Impacto**

Latente: nas cobaias gravadas o compilador emite runtime.growslice e o teste passa. Em código de usuário com append que o compilador atende com growsliceBuf, o mem.alloc_churn sai como pool (sugestão sync.Pool em vez de pré-alocar com make).

**🔁 Como reproduzir**

Compilar com GOEXPERIMENT=runtimefreegc um laço de append sem capacidade em go1.27.4, gravar CPU+heap e ver o chamado direto do local; não executado nesta revisão.

**✅ Exemplo de correção**

```
Opção: acrescentar runtime.growsliceNoAlias, growsliceBuf e growsliceBufNoAlias a mem.leak_slice, ou criar um catálogo mem.kind_grow, e runtime.concatbyte2..5 e concatbytes a mem.kind_concat; cada entrada com prova em cobaia gravado em go1.27.
```

**🧪 Testes de regressão**

TestChurnSubtype com cada auxiliar como chamado direto; cobaia gravado com GOEXPERIMENT quando a regravação for possível.

**🔎 Validação**

Leitura da fonte em /usr/local/go/src/runtime (Go 1.27.4). Não confirmei por execução que o compilador emita esses auxiliares nas cobaias.

---

### [M3] A suíte de integração de detector/mem usa 23,4 s dos 30 s de -timeout  ·  🟡 Médio · P3

- **Estado:** Latente
- **Origem:** QA: medição dos comandos obrigatórios
- **Área:** `detector/mem/live_integration_test.go:56-167`

**📋 Descrição**

Sete testes ao vivo, cada um com duas coletas (defeituosa e corrigida) de 1,5 s mais preparação, rodam em série e fecham em 23,4 s com -race (24,2 s e 23,7 s em outras rodadas). O limite do AGENTS.md é 30 s por pacote. A BE-F1-010 em diante acrescenta cobaias ao mesmo pacote.

**💥 Impacto**

Margem de 22% hoje; a próxima tarefa de detector de memória com cobaia ao vivo estoura -timeout 30s em CI mais lenta, sem erro de lógica.

**🔁 Como reproduzir**

time go test -tags=integration -race -timeout 30s ./detector/mem/... -count=1 -> 23,4 s (real 26,5 s com a compilação).

**✅ Exemplo de correção**

```
Opções: dividir os testes ao vivo em dois pacotes de teste (por exemplo detector/mem/alloc), ou reduzir a janela de 1,5 s por cobaia quando o volume bastar, ou coletar a versão corrigida só com o par de heap. t.Parallel não serve: Collect muda taxas globais do runtime.
```

**🧪 Testes de regressão**

Um teste que falhe quando a soma das janelas passar de 20 s, ou o próprio -timeout 30s no CI.

**🔎 Validação**

Medição com time(1) nesta revisão.

---

## 🔵 Baixo (5)

### [B1] Os limiares novos não estão na tabela de limiares do RFC-0005 §5  ·  🔵 Baixo · P2

- **Estado:** Confirmado
- **Origem:** pedido da revisão (limiares na tabela)
- **Área:** `Arch/RFC/RFC-0005-detectores-de-memoria.md:55-66 (tabela) · RFC-0005 §10.1`

**📋 Descrição**

mem.kind_min_cpu_samples (4) e mem.churn_min_bytes (16 MiB) estão só no texto da revisão de §10.1, não na tabela 'Limiares padrão'. O texto de R4 ('folha runtime.newobject') e de R5 ('amostras com runtime.concatstrings') continua o original; a revisão de §10.1 o substitui, mas quem lê só o §5 ou a tabela não vê isso. A tabela também usa nomes sem o prefixo mem. que o código declara.

**💥 Impacto**

ADR-0013 pede limiar documentado com padrão; quem calibra pela tabela não encontra os dois novos.

**🔁 Como reproduzir**

grep -n 'kind_min\|churn_min' Arch/RFC/RFC-0005-detectores-de-memoria.md -> só a linha da revisão.

**✅ Exemplo de correção**

```
Acrescentar à tabela as linhas '| kind_min_cpu_samples | 4 amostras |' e '| churn_min_bytes | 16 MiB |', e uma nota em R4 e R5 apontando para §10.1 (2026-11-26). Não apliquei: RFC aceito muda por revisão registrada, e a decisão sobre o texto é do owner.
```

**🧪 Testes de regressão**

Teste de arquitetura que cruze detector.DeclareThreshold com a tabela do RFC (ADR-0013).

**🔎 Validação**

Leitura do RFC e do git diff origin/develop...HEAD.

---

### [B2] TestLeakMapLive falha com -count>1 no mesmo processo (BE-F1-008, não desta tarefa)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pedido da revisão; QA
- **Área:** `internal/testprog/leakmap/main.go:17-33`

**📋 Descrição**

A versão defeituosa escreve cache[i] com i começando em 0 a cada execução, e cache é variável de pacote que persiste. Da segunda execução em diante as chaves 0..N já existem e a escrita só sobrescreve: não há crescimento, então mem.leak não dispara. Não é a quarta rodada apenas: com -test.count=4 falharam as rodadas 2, 3 e 4 (3 de 4). Os arquivos leakmap e leak.go não mudam neste PR (git diff vazio); só os perfis gravados foram regravados.

**💥 Impacto**

Só teste: -count>1 e 'go test -count=N' mascaram a regressão como flake. Não afeta o detector nem o PR atual.

**🔁 Como reproduzir**

mem.test -test.run '^TestLeakMapLive$' -test.count=4 -> 'esperado mem.leak em internal/testprog/leakmap/main.go:29 (confiança medium); obtido nenhum achado'.

**✅ Exemplo de correção**

```
No início de run: clear(cache) (e clear(bounded) em fixed), ou usar um contador de pacote em vez de i local. Fora de Arquivos: desta tarefa, por isso não corrigi.
```

**🧪 Testes de regressão**

Rodar TestLeakMapLive e TestLeakSliceLive com -count=3.

**🔎 Validação**

Reprodução nesta revisão; leitura do código. As cinco cobaias novas passaram com -count=3 sem estado compartilhado.

---

### [B3] Comentários dizem que o heap 'não tem quadros do runtime', mas o protomem só remove os do topo  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência na fonte do Go 1.27.4
- **Área:** `detector/mem/patterns.go:1-4 · Arch/RFC/RFC-0005 §10.1 item 1`

**📋 Descrição**

runtime/pprof/protomem.go:37-45 percorre a pilha e descarta os quadros iniciais cujo nome começa com 'runtime.' ou 'internal/runtime/' até o primeiro quadro de outro pacote; quadros do runtime acima dele no meio da pilha permanecem, e se sobrar pilha vazia ele refaz sem esconder nada. A afirmação central do desenho (a pilha começa no primeiro quadro que não é do runtime) está correta; só a redação 'não tem quadros do runtime' é mais forte do que o código.

**💥 Impacto**

Redação. Pode induzir a achar que 'runtime.' nunca aparece num perfil de heap.

**🔁 Como reproduzir**

Ler /usr/local/go/src/runtime/pprof/protomem.go linhas 37-55.

**✅ Exemplo de correção**

```
Trocar por 'a pilha de heap começa no primeiro quadro que não é runtime.* nem internal/runtime/*'.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Leitura da fonte do Go 1.27.4.

---

### [B4] valueIndex devolve 0 em silêncio quando o perfil de CPU não tem o valor 'samples'  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** cobertura (patterns.go:243 sem teste)
- **Área:** `detector/mem/patterns.go:237-245`

**📋 Descrição**

Se o perfil de CPU não trouxer o tipo de valor samples, o índice cai em 0, que num perfil de CPU do Go é samples de qualquer forma, mas em outro formato seria nanosegundos e contaria como amostras. Linha 243 é a única sem cobertura nessa função.

**💥 Impacto**

Hoje nenhum: o perfil de CPU do runtime sempre traz samples primeiro. Risco só com perfil externo.

**🔁 Como reproduzir**

Perfil de CPU sintético com um único valor 'cpu/nanoseconds'.

**✅ Exemplo de correção**

```
Devolver (int, bool) e tratar a ausência como 'sem perfil de CPU' (NotEvaluable) em vez de índice 0.
```

**🧪 Testes de regressão**

Teste sintético com CPU sem 'samples'.

**🔎 Validação**

Leitura do código e do relatório de cobertura (valueIndex 75%).

---

### [B5] Comentários em inglês com vírgula decimal e uma linha em branco a mais no RFC  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência de documentação (AGENTS §7)
- **Área:** `detector/mem/churn.go:36 · detector/mem/samples_test.go · tools/record/main.go · Arch/RFC/RFC-0005:95`

**📋 Descrição**

Os godocs estão em inglês, como pede AGENTS §7, mas usam '1,1 MB', '1,5 s' e '0,5 s' com vírgula decimal; em inglês seria '1.1 MB'. O diff do RFC-0005 acrescenta uma linha em branco antes de '### 10.1'.

**💥 Impacto**

Estético.

**🔁 Como reproduzir**

grep -rn '1,5 s\|1,1 MB' detector tools internal.

**✅ Exemplo de correção**

```
Trocar a vírgula por ponto nos comentários em inglês.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Leitura do diff.

---


## ❌ Descartados (falsos-positivos)

### [D1] Prefixo runtime.race pularia função que não é de instrumentação

- **Área:** `detector/mem/patterns.go:178`

**Motivo:** Em src/runtime/race.go os nomes com esse prefixo (racefuncenter, raceread, racecall, racemalloc, race_Read...) são todos da instrumentação do -race; o teste TestChurnSubtypeSkipsRace e TestEscapeObjectHelpers (novo) cobrem o pulo.

---

### [D2] O comando go build -gcflags='-m' sairia com caminho absoluto

- **Área:** `detector/mem/patterns.go:362`

**Motivo:** Os quadros de usuário trazem arquivo relativo ao módulo (analysis/path.go); path.Dir('x/y.go') = 'x', e o arquivo na raiz dá './'. O teste ao vivo confere './internal/testprog/escape'.

---

### [D3] A cobaia readall deixa arquivo de 16 MiB em /tmp

- **Área:** `internal/testprog/readall/main.go:23`

**Motivo:** O defer os.Remove roda ao fim de cada execução; nenhum gopherscope-readall-* sobrou depois de -count=3 e das 25 execuções. Ver a avaliação de CreateTemp no resumo.

---

### [D4] Regressão em detector/cpu pelo harness (Pair com CPU, índice em LoadRecorded)

- **Área:** `internal/testprog/harness.go`

**Motivo:** Os testes de detector/cpu passam sem e com -tags=integration (3 rodadas completas do módulo); o índice é construído uma vez por binário sobre o mesmo critério da busca anterior (arquivo com o nome certo sob testdata).

---


---

## Anexo da revisão (BE-F1-009)

**Veredito: aprovado com ressalvas.** Nenhum defeito Crítico ou Alto. As ressalvas M1 a M3 são de robustez e desenho (margem do limiar, auxiliares do Go 1.27, tempo da suíte); B1 a B5 são documentação e teste. Revisado: PR #21, branch `feat/BE-F1-009`, commit `888a1e0` (merge de develop) mais o commit desta revisão; tarefa BE-F1-009 (RFC-0005 §5 R2 a R6 e §10.1, RFC-0015 §10.1, PRJ-04 §3.2).

### Conferências pedidas

- **protomem (Go 1.27.4):** `runtime/pprof/protomem.go:37-45` descarta os quadros iniciais `runtime.*` e `internal/runtime/*` e, se a pilha ficar vazia, refaz sem esconder. A premissa do desenho vale; a redação é mais forte que o código (B3).
- **Classificação pelo quadro chamado:** nomes conferidos em `src/runtime`: `concatstring2` a `concatstring5` e `concatstrings` (string.go), `newobject` (malloc.go:2140), `mallocgc*` do Go 1.27 (`mallocgcSmallNoScanSC2` etc., malloc_generated.go), `growslice` (slice.go:178), e os prefixos `runtime.race*` são todos da instrumentação (race.go). Lacuna latente: `growsliceBuf`, `growsliceNoAlias`, `concatbyte*` (M2). `slicebytetostring` e `stringtoslicebyte` estão no catálogo `mem.conv`.
- **`mem.kind_min_cpu_samples` = 4:** folga de 1 amostra sobre o mínimo medido (5). Cada teste ao vivo novo, 5 execuções isoladas com `-race`: TestChurnLive 0/5, TestBytesConvLive 0/5, TestReadAllLive 0/5, TestConcatLive 0/5, TestEscapeLive 0/5. Com `-count=3` no mesmo processo: todos passam. Três rodadas de `go test -tags=integration -race ./...` (detector/cpu e detector/mem em paralelo): 0 falhas. Sob oversubscrição proposital (8 processos em 8 CPUs, 3 rodadas, 8 instâncias cada), TestConcatLive falhou em 2 das 6 instâncias (M1).
- **Sem CPU:** `mem.string_concat` e `mem.heap_escape` devolvem `ErrNotEvaluable` (`TestConcatNotEvaluable`, `TestPatternsNotEvaluable`), e `mem.alloc_churn` sai `pool` com confiança `medium` (`TestChurnConfidenceWithoutCPU`). Conferido no código.
- **`os.CreateTemp` na cobaia readall:** aceitável. O código da cobaia roda também em `tools/record` e fora de `testing.T`, então `t.TempDir` não está disponível; `os.TempDir()` respeita `TMPDIR`; o `defer os.Remove` limpou nas 25 execuções e nos `-count=3` (nenhum `gopherscope-readall-*` sobrou). A regra de não usar /tmp vale para agentes, não para o programa de teste. Ressalva menor: um `kill -9` no meio deixa 16 MiB para trás; a alocação do `make([]byte, size)` de `prepare` cai antes do primeiro retrato do par (PairGap 0,5 s) e por isso não entra no delta.
- **Harness (`Pair` com CPU, índice de `LoadRecorded`):** sem regressão em `detector/cpu` (passa sem tag e com `-tags=integration`). Faltava teste para `Pair` com CPU; acrescentei `TestCollectPairWithCPU`.
- **Merge de develop:** `tools/record/main.go`, `report/subtype_test.go` e RFC-0015 §10.1 conferidos contra o lado de develop: a entrada `cpu.regex_compile/warmup` (BE-F1-006) e os testes dela continuam; as entradas novas de churn convivem com as existentes; `make record` usa uma coleta por cobaia (CPU + par) e nomeia `*.heap.first.*` e `*.heap.*`. Sem perda.
- **Limiares no RFC:** só em §10.1; fora da tabela (B1).
- **Documentação em inglês (AGENTS §7):** godoc, cabeçalhos e `doc.go` em inglês; `make doc-check` verde. Ressalva B5 (vírgula decimal). Corrigi dois godocs imprecisos (`Needs` de concat e escape; `Capture`).
- **TestLeakMapLive com `-count>1`:** defeito pré-existente da BE-F1-008 (a cobaia reescreve as mesmas chaves do mapa global); o PR diz que falha na quarta rodada, na verdade falham as rodadas 2 a 4. Não bloqueia (B2).

### Comandos e saídas

```
$ make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?
... ok detector/mem 2.127s coverage 98.4% | ok internal/testprog | ok report 100.0%
OK: 59 IDs registrados, 61 autodeclarados, 167 arquivos verificados   (check_ids)
OK: 57 tarefa(s), 56 dependência(s) verificada(s), 4 marco(s) declarado(s)   (check_order)
OK: 57/57 arquivos de tarefa conferidos   (check_tarefas)
cobertura 89.5% (limiar 0%)
EXIT=0

$ go test -tags=integration -race -timeout 30s ./detector/mem/... -count=1
ok  github.com/fsvxavier/gopherscope/detector/mem  23.417s   (real 26.5 s com a compilação)

$ go vet ./...            -> exit 0
$ gofmt -l .              -> vazio
$ go mod tidy && go mod verify -> all modules verified; git status sem mudança em go.mod/go.sum
$ go test -race -timeout 30s -cover ./detector/mem/ -count=1 -> ok, 98.4% (linhas sem cobertura: caminhos de erro de ByUserFrame e valueIndex)
```

### Correções feitas nesta revisão

Commit `ce675a8` (`BE-F1-009: testes do limiar de amostras de CPU, Pair com CPU e docs de Needs (revisão do PR #21)`): `TestEscapeObjectHelpers` (newobject, mallocgc de classe de tamanho, limiar inclusivo 4/3, quadro de race no meio), casos de limite em `TestConcatFires` e `TestChurnSubtype`, `TestCollectPairWithCPU`, e godoc de `Needs` e de `Capture`.

### Sem conferência

`growsliceBuf` por padrão no 1.27.4 (M2) e execução com `GOEXPERIMENT=runtimefreegc`; Go 1.26.5 ao vivo (só os perfis gravados passam nos dois); `make mutation`; carga em CI real.
