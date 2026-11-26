# Code Review — PR #23

**PR:** [BE-F1-007: detector cpu.gc_pressure](https://github.com/fsvxavier/gopherscope/pull/23)
**Merge:** `feat/BE-F1-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 18:19:26

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **7**.

---

## 🟡 Médio (3)

### [M1] Isenção de cpu.gc_pressure em TestRegexLoopLive mascara um disparo frequente na versão corrigida, e é mais larga do que precisa  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Software Engineer Specialist)
- **Área:** `internal/cpulive/category/live_integration_test.go:27 · internal/cpulive/live_integration.go:Case`

**📋 Descrição**

A PR diz que a versão corrigida de regexloop tem gc_union de 0,20 a 0,23 sob -race. Medi 15 coletas da versão corrigida (go1.27.4, 8 CPUs, -race, janela de 2 s): cpu.gc_pressure disparou em 5 (33%), com gc_share 0,264; 0,269; 0,272; 0,302 e 0,332. A versão defeituosa não disparou em nenhuma das 15 (nem em 6 coletas anteriores). A isenção, porém, vale para as duas versões: o parâmetro ignore é aplicado também à checagem 'nenhum outro código' da versão defeituosa, onde o código nunca aparece, então perde-se a prova de R7 para esse código sem ganho nenhum.

**💥 Impacto**

Sem a isenção, TestRegexLoopLive falharia em cerca de um terço das execuções (medido: 4 de 8 com o teste sem ignore). A isenção é justificável como medida provisória, mas o comentário do teste cita números que subestimam o problema e a causa não está explicada: a versão corrigida é um laço de CPU a 100% sobre FindString, e a fração do coletor (bgsweep e gcBgMarkWorker em Ps ociosos) é calculada sobre T, não sobre a janela vezes GOMAXPROCS. Um programa de uma goroutine em máquina com muitos núcleos pode passar do limiar de 0,25 sem ser um problema real (hipótese, não verificada com perfil de produção).

**🔁 Como reproduzir**

go test -tags=integration -race -timeout 120s -run TestTmpRegexNoIgnore ./internal/cpulive/category -count=8 com Case(t, "regexloop", "cpu.regex_compile") sem o parâmetro ignore (teste temporário, removido).

**✅ Exemplo de correção**

```
Opção A (menor): manter a isenção, mas aplicá-la só à versão corrigida (Case recebe ignoreFixed) e corrigir os números do comentário (0,26 a 0,33, 5 de 15). Opção B (cobaia): trocar FindString por MatchString na versão corrigida de regexloop, que não aloca; exige reconferir o perfil gravado de regexloop (make record) e remove a isenção. Opção C (regra): decidir no RFC-0004 se gc_share deve descontar o tempo ocioso; é mudança de desenho do R4, fora desta tarefa. Recomendação: B, porque deixa a cobaia provar um código só, como o §10.1 de 2026-11-26 pede; A é aceitável se o owner preferir não regravar perfis.
```

**🧪 Testes de regressão**

Com a opção B: 20 execuções de TestRegexLoopLive sem isenção, 0 falhas.

**🔎 Validação**

Medição própria (15 coletas com gc_share impresso; 8 coletas com o teste sem ignore, 4 falhas). Não vi perfil de produção.

---

### [M2] A divisão em pacotes faz os três testes ao vivo de CPU rodarem em paralelo no CI, e TestBusyLoopLive falhou uma vez em sete execuções de ./...  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Software Engineer Specialist)
- **Área:** `.github/workflows/ci.yml:35 · internal/cpulive/hotpath/live_integration_test.go:21`

**📋 Descrição**

go test roda pacotes em paralelo (-p igual ao número de CPUs). Antes, os testes ao vivo de CPU estavam num pacote só e rodavam em série; agora internal/cpulive/{category,gc,hotpath} disputam os mesmos núcleos entre si e com os outros pacotes, e os testes medem fração de CPU. Em 7 execuções de 'go test -tags=integration -race -timeout 30s ./... -count=1' houve 1 falha: TestBusyLoopLive 'esperado cpu.busy_loop em internal/testprog/busyloop/main.go:24; obtido nenhum achado'. Em 8 execuções só de ./internal/cpulive/... e em 6 com -p 1, nenhuma falha. Além disso, o Makefile não tem alvo de integração: make test não roda esses testes; só o passo do CI roda (a PR pede que rodem 'pelo make e pelo CI').

**💥 Impacto**

Falso vermelho intermitente no CI (cerca de 1 em 7 medido, amostra pequena) em um passo que a PR #19 já tinha marcado como sensível a janela e carga (M1 daquele PR).

**🔁 Como reproduzir**

for i in 1 2 3 4 5 6 7; do go test -tags=integration -race -timeout 30s ./... -count=1; done

**✅ Exemplo de correção**

```
No ci.yml: 'go test -p 1 -tags=integration -race -timeout 30s ./...' (ou -p 1 só para ./internal/cpulive/...). Acrescentar ao Makefile um alvo 'integration' com o mesmo comando, para rodar localmente do mesmo jeito que no CI.
```

**🧪 Testes de regressão**

Repetir a execução de ./... 20 vezes com -p 1: 0 falhas. Tempo total: soma dos três pacotes (cerca de 28 s) mais os demais.

**🔎 Validação**

Medição própria; 1 falha em 7 execuções completas. A amostra é pequena; a causa (concorrência entre pacotes) é a hipótese consistente com 0 falhas em 14 execuções dos pacotes cpulive sozinhos, e não foi isolada por outro experimento.

---

### [M3] BE-F1-007 não registra em RFC-0004 §10.1 as decisões que o RFC deixa em aberto (severidade, local vazio, assinatura, catálogo)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Software Engineer Specialist)
- **Área:** `Arch/RFC/RFC-0004-detectores-de-cpu.md:97 (§10.1) · Arch/Runbooks/Backend/cpu-gc-pressure.md:9`

**📋 Descrição**

A diff não toca o acervo além do arquivo da tarefa. R4 não fixa a severidade; a implementação usa medium (confiança high, de PRJ-04 §3.1). A BE-F1-005 e a BE-F1-006 registraram decisões desse tipo em §10.1. Também não estão registrados: local principal vazio com attribution user, a evidência malloc_share com Threshold 0, o catálogo gc sem variantes por versão (a dica do Plano sobre runtime.scanobject não confere, o que bate com PRJ-12 V9), e a assinatura topAllocators(v, value, samples, n). O Passo 7 pede a revisão do guia cpu-gc-pressure contra a cobaia: o guia §1 diz que mallocgc 'soma' com o coletor, e a regra mede mallocgc à parte.

**💥 Impacto**

O próximo implementador (BE-F1-009, BE-F3-007) não encontra a decisão escrita; AGENTS §3 diz que RFC aceito muda por revisão registrada.

**🔁 Como reproduzir**

git diff origin/develop...HEAD --stat -- Arch

**✅ Exemplo de correção**

```
Acrescentar a §10.1 uma entrada datada de BE-F1-007 e ajustar a frase do guia §1 ('mallocgc é contado à parte').
```

**🧪 Testes de regressão**

check_ids.py, check_order.py e check_tarefas.py continuam verdes.

**🔎 Validação**

Diff e leitura de §10.1 e do guia.

---

## 🔵 Baixo (4)

### [B1] Nota e texto dizem que malloc_share fica fora de gc_share, mas as amostras com gcAssistAlloc sob mallocgc contam nas duas  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Software Engineer Specialist)
- **Área:** `detector/cpu/gc.go:95-100 · report/catalog/pt-BR.json (cpu.gc_pressure.why)`

**📋 Descrição**

Os dois somatórios (gc e malloc) percorrem as mesmas amostras e cada um testa a pilha inteira. Uma amostra com mallocgc e gcAssistAlloc na pilha (é o caso real: no perfil go1.27 gravado, deductAssistCredit chama gcAssistAlloc a partir de mallocgc) entra em gc_share e em malloc_share. A nota 'cost of allocating, not in gc_share' fica imprecisa nesse caso. O texto do catálogo diz 'alocando e coletando' com o valor Primary, que é só gc_share. No perfil gravado a sobreposição é de 0,01 s em 3,19 s, sem efeito prático.

**💥 Impacto**

Pequeno: texto e nota levemente imprecisos; o número de gc_share não é afetado.

**🔁 Como reproduzir**

Perfil sintético com uma amostra [gcAssistAlloc, mallocgc, user]: aparece nas duas evidências.

**✅ Exemplo de correção**

```
Trocar a nota para 'cost of allocating; may overlap gc_share' ou excluir de malloc as amostras já contadas em gc; o texto do catálogo é do RFC-0015.
```

**🧪 Testes de regressão**

TestMallocSeparate com uma amostra sobreposta, fixando a escolha.

**🔎 Validação**

Leitura do código e pprof -peek no perfil gravado go1.27.

---

### [B2] A marcação de amostras do GC em claims (R7) não tem efeito observável: removê-la não deixa teste vermelho  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Software Engineer Specialist)
- **Área:** `detector/cpu/gc.go:98-100 · detector/cpu/hotpath.go:leafGroups`

**📋 Descrição**

gcCharge marca as amostras do coletor para que as regras seguintes as pulem. cpu.busy_loop e o ramo de flat de cpu.hot_path só olham amostras cujo quadro-folha é do usuário (leafGroups); amostra do coletor tem folha do runtime, então a marcação não muda o resultado dessas regras. Escrevi um TestGCConsumesHotPath (usuário sob gcAssistAlloc, 30% de T) e a mutação sem cl.mark continuou verde, então o teste não prova nada e foi descartado. Só o ramo de cum de R1 poderia se beneficiar, e ele depende de funções de baixo nível do catálogo, não de GC.

**💥 Impacto**

Nenhum hoje; a marcação é código sem prova de efeito.

**🔁 Como reproduzir**

Remover cl.mark(x.idx) em gcCharge: todos os testes passam.

**✅ Exemplo de correção**

```
Manter (cumpre R7 de forma declarativa) e registrar em §10.1 que não há interação observável hoje, ou remover.
```

**🧪 Testes de regressão**

Um teste só faz sentido com um caso em que a marcação mude o resultado; não achei um.

**🔎 Validação**

Mutação executada localmente e revertida.

---

### [B3] Cobaia gcpressure aloca 16 MiB no init do pacote, em todo binário que a importa  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Software Engineer Specialist)
- **Área:** `internal/testprog/gcpressure/main.go:19`

**📋 Descrição**

live = build() é variável de pacote: 1<<18 objetos de 64 bytes (16 MiB mais o vetor de ponteiros) são alocados quando o pacote é carregado, inclusive em tools/record, que importa todas as cobaias num processo só, e em qualquer teste que a importe. Esse heap sempre vivo aumenta o trabalho de marcação do GC durante a gravação das outras cobaias. Não medi o efeito nos perfis das outras cobaias; TestRecordedGCOnlyGCSamples passa nas duas versões do Go, então hoje não há disparo indevido.

**💥 Impacto**

Risco de contaminar perfis gravados de outras cobaias com mais GC; custo de memória sem uso.

**🔁 Como reproduzir**

go run ./tools/record: o heap inicial já carrega os 16 MiB.

**✅ Exemplo de correção**

```
Construir o conjunto dentro de run (antes do laço), não no init.
```

**🧪 Testes de regressão**

make record e TestRecordedGC / TestRecordedGCOnlyGCSamples nas duas versões.

**🔎 Validação**

Leitura do código; efeito não medido.

---

### [B4] Arquivos fora de 'Arquivos:' (a tarefa diz 'Nenhum outro arquivo')  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Software Engineer Specialist)
- **Área:** `detector/symbols.go · detector/cpu/category.go · detector/cpu/doc.go · tools/record/main.go · internal/cpulive/**`

**📋 Descrição**

A tarefa lista gc.go, a cobaia e testes. A diff também altera symbols.go (catálogos gc e malloc, que o próprio Passo 3 pede), category.go (charge e comentário de Order), doc.go, tools/record/main.go (necessário para make record) e cria internal/cpulive/** (correção do M1 do PR #19, pedida fora da tarefa). A descrição do PR cita symbols.go e cpulive, mas não category.go, doc.go nem tools/record.

**💥 Impacto**

Só rastreabilidade: as mudanças são necessárias e pequenas.

**🔁 Como reproduzir**

git diff origin/develop...HEAD --stat

**✅ Exemplo de correção**

```
Listar os arquivos extras na descrição do PR.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Diff.

---


## ❌ Descartados (falsos-positivos)

### [D1] Nomes dos catálogos gc e malloc incorretos no Go 1.27.4

- **Área:** `detector/symbols.go:177-185`

**Motivo:** Refutado: runtime.gcBgMarkWorker (mgc.go:1766), gcAssistAlloc (mgcmark.go:499), gcDrain (mgcmark.go:1253), bgsweep (mgcsweep.go:272) e mallocgc (malloc.go:1067) existem em /usr/local/go (1.27.4) e também nos fontes do 1.26.5.

---

### [D2] Validação do JSON recusa Location vazio

- **Área:** `report/json.go:84-101`

**Motivo:** Refutado: Finding.validate só confere enums; Location vazia com attribution user passa e faz o round trip (teste TestEmptyLocationAccepted acrescentado).

---

### [D3] Tempo dos pacotes internal/cpulive/* acima de 20 s

- **Área:** `internal/cpulive/*`

**Motivo:** Refutado: medidos com -race: category 13,2 s, gc 5,2 s, hotpath 9,1 s; detector/cpu 2,4 s.

---


---

## Veredito: aprovado com ressalvas

Revisado: PR #23, branch `feat/BE-F1-007`, commit `894c230`, tarefa BE-F1-007 (RFC-0004 §5 R4, R7, §9 T4 e T9; PRJ-12 §2 V9). Skills lidas: `.claude/skills/pr-review/SKILL.md`, `.claude/skills/golang-profile-cpu/SKILL.md`, `.claude/skills/anti-hallucination/SKILL.md`. A diff foi lida inteira; nenhum achado Crítico ou Alto. Os três Médios (M1 a M3) são de teste, CI e acervo, não de lógica do detector.

### Pontos de atenção pedidos

1. **Catálogos `gc` e `malloc`.** Conferidos nos fontes do Go 1.27.4 (`/usr/local/go/src/runtime`): `gcBgMarkWorker` (mgc.go:1766), `gcAssistAlloc` (mgcmark.go:499), `gcDrain` (mgcmark.go:1253), `bgsweep` (mgcsweep.go:272), `mallocgc` (malloc.go:1067); as cinco também existem no 1.26.5. Nos perfis gravados, `gcBgMarkWorker`, `gcDrain`, `bgsweep` e `mallocgc` aparecem nas duas versões; `gcAssistAlloc` só aparece (0,01 s) no perfil go1.27, e o comentário de `symbols.go` já avisa. A separação malloc e GC está correta no total, com a sobreposição de B1.
2. **Local principal vazio e `attribution`.** `report.Finding.validate` só confere enums: `Location` vazia passa (teste `TestEmptyLocationAccepted`, acrescentado). O texto renderizado sai bem em pt-BR e en-US, porque os templates não veem `Location` (`report/catalog.go`, comentário de `view`): "Coleta de lixo (GC) consome 35% da CPU" e "Garbage collector (GC) uses 35% of the CPU". Os renderizadores de HTML, CSV e DOCX ainda não existem (`render/*` sem teste), então não conferi como tratam local vazio. Valor `process`? Opções: (A) acrescentar `process` ao enum em DER-02 §3 e em `report.Attribution`, com o ajuste em ADR-0005 (os ADRs ainda estão `proposto`, então a edição é direta; depois de aceitos seria um ADR novo). A lacuna do próprio Plano de BE-F1-007 já prevê esse valor. Serve também a `rt.gc_latency` (BE-F3-007), que é outro problema do processo. (B) manter `user` com `Location` vazia e escrever a exceção em DER-02 §3 e em RFC-0004 §10.1: custo zero, mas `user` afirma um quadro que não existe. (C) `nearest` não serve: liga a frase "esta ocorrência está em código que não é do serviço" do catálogo (`.Nearest`). Recomendação: B agora, registrada, e A quando a BE-F3-007 chegar, para decidir uma vez só.
3. **Isenção em `TestRegexLoopLive`:** ver M1. Cinco execuções do teste (com a isenção): 5 de 5 `ok`, 5,08 s cada.
4. **`internal/cpulive/*`:** abaixo de 20 s com `-race` (13,2 s, 5,2 s, 9,1 s); entram no CI por `-tags=integration ./...`, mas não há alvo no `make` (M2); cobertura e archtest continuam verdes (`internal/cpulive/*` sem código fora da tag `integration`, e `detector/cpu` com 99,6%); não sobrou teste ao vivo duplicado em `detector/cpu` (o arquivo `live_integration_test.go` foi removido; `detector/mem` mantém os seus, de outra área).
5. **`topAllocators(v, value, samples, n)`:** a diferença em relação ao Plano (`topAllocators(v, n)`) se justifica: a função serve ao perfil de CPU, restrito às amostras sob `mallocgc`, e ao de `allocs`, com `alloc_space`. É função não exportada. Falta o registro em §10.1 (M3).
6. **Documentação em inglês (AGENTS §7):** `make doc-check` verde; godoc dos símbolos novos, cabeçalho de arquivo e `doc.go` conferidos. A regra tem exemplo numérico e cita RFC e limiar (AGENTS §7.2).

### Testes unitários acrescentados

- `report/report_test.go`: `TestEmptyLocationAccepted` (finding sem local principal, como o de `cpu.gc_pressure`, valida e faz o round trip do JSON).
- Tentei `TestGCConsumesHotPath` (R7 entre `cpu.gc_pressure` e `cpu.hot_path`). Descartado: a mutação sem `cl.mark` continuou verde, porque nenhuma regra seguinte lê amostra de GC (B2).

### Comandos e saídas

`make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?` → `EXIT=0` (execução completa; `detector/cpu` com 99,6%, `detector/mem` com 98,4%, `report` com 100%, total 89,2% contra limiar 0% até a BE-F1-015; `golangci-lint run ./...` sem saída; validadores do acervo: `OK: 59 IDs registrados, 61 autodeclarados, 167 arquivos verificados`; `OK: 57 tarefa(s), 56 dependência(s) verificada(s), 4 marco(s) declarado(s)`; `OK: 57/57 arquivos de tarefa conferidos`).

`go test -tags=integration -race -timeout 30s ./detector/cpu/... ./internal/cpulive/... -count=1`:

```
ok  	github.com/fsvxavier/gopherscope/detector/cpu	2.359s
?   	github.com/fsvxavier/gopherscope/internal/cpulive	[no test files]
ok  	github.com/fsvxavier/gopherscope/internal/cpulive/category	13.196s
ok  	github.com/fsvxavier/gopherscope/internal/cpulive/gc	5.178s
ok  	github.com/fsvxavier/gopherscope/internal/cpulive/hotpath	9.062s
```

`go vet ./...` limpo; `gofmt -l .` sem saída; `go mod tidy && go mod verify` → `all modules verified`, `git status` sem mudança em `go.mod` e `go.sum`.

Estabilidade: `-tags=integration -race ./... -count=1`, 7 execuções, 1 falha (`TestBusyLoopLive`, M2). `./internal/cpulive/...` sozinho: 8 execuções, 0 falhas; com `-p 1`: 6 execuções, 0 falhas. `regexloop` corrigido sem isenção: 5 de 15 coletas dispararam `cpu.gc_pressure` (M1).

### Sem conferência

Comportamento em máquina com outro número de núcleos (medi em 8 CPUs, WSL2); como os renderizadores de HTML, CSV e DOCX tratam `Location` vazia (ainda não existem); efeito do heap de `gcpressure` nos perfis das outras cobaias (B3); o runbook `cpu-gc-pressure` foi lido, mas a conferência contra a cobaia (Passo 7, C4) não foi refeita além do ponto de M3; Go 1.26.5 conferido só pelos fontes em `~/go/pkg/mod`, não por execução; `report.html` traz os achados, mas não esta seção.
