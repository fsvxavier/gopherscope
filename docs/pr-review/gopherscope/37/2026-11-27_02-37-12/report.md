# Code Review — PR #37

**PR:** [BE-F1-017: infraestrutura de exemplos, sucesso e problemas de CPU e memória](https://github.com/fsvxavier/gopherscope/pull/37)
**Merge:** `feat/BE-F1-017` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 02:37:12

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

### [M1] TestFixedClean de problem-cpu-gc-pressure nunca falha (corrigido neste review)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: a versão corrigida não dispara o código
- **Área:** `examples/problem-cpu-gc-pressure/example_test.go:30-41`

**📋 Descrição**

O teste chamava FindingsIn(got, "cpu.gc_pressure", "main.go"), que filtra por sufixo de location.file. cpu.gc_pressure tem Location vazio (RFC-0004 §5 R4), então o filtro nunca casa e a contagem é sempre 0, mesmo que o código volte a disparar em -fixed.

**💥 Impacto**

A prova PRJ-08 §3 (a versão corrigida não dispara o código) fica vazia para este exemplo; T7 não seria satisfeita se o defeito fosse plantado também em -fixed.

**🔁 Como reproduzir**

Fazer corrected() alocar em laço: o teste continua verde.

**✅ Exemplo de correção**

```
-	if exampletest.FindingsIn(got, "cpu.gc_pressure", "main.go") != 0 {
+	if exampletest.CountCode(got, "cpu.gc_pressure") != 0 {
```

**🧪 Testes de regressão**

TestFixedClean com CountCode; prova negativa: plantar make([]byte,256) em corrected() deve reprovar.

**🔎 Validação**

Lido o código de HasFinding/FindingsIn em tools/examples/exampletest/report.go e o location vazio em output/report.json. Correção aplicada em commit na branch; go test -race -count=1 do módulo passou.

---

### [M2] Blocos verify de -fixed com (?s).* em 4 exemplos de memória não provam nada  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: regex vazias demais no README
- **Área:** `examples/problem-mem-alloc-churn/README.md:16 · problem-mem-heap-escape/README.md:16 · problem-mem-read-all/README.md:16 · problem-mem-string-concat/README.md:16`

**📋 Descrição**

O bloco -fixed usa expect="(?s).*", que casa com qualquer saída, inclusive com o código do defeito. Nos 7 exemplos de CPU e em mem-leak o bloco usa ^$ (saída vazia), que é forte: o main imprime todo finding, então ^$ afirma ausência de qualquer problema. Nos 4 de memória a prova de T4 para -fixed só garante exit 0. A prova de ausência do código fica só em TestFixedClean (por código e arquivo).

**💥 Impacto**

R6/T4 passam sem verificar o que o README promete ("the report has no mem.X in this file"). T7 (mudar a regex para texto que não sai faz T4 falhar) não vale para esses blocos.

**🔁 Como reproduzir**

Rodar ./problem-mem-read-all -fixed com o defeito plantado: o bloco continua verde.

**✅ Exemplo de correção**

```
RE2 não tem lookahead. Opções: (a) corrigir o -fixed para sair limpo e usar ^$; (b) regex positiva do que o -fixed realmente imprime (ex.: ^(cpu\.busy_loop main\.corrected main\.go:[0-9]+\n)?$ para alloc-churn); (c) tirar o marcador verify do bloco -fixed e deixar a prova só no teste.
```

**🧪 Testes de regressão**

Teste que roda ./<nome> -fixed e falha se a saída contiver o código do defeito.

**🔎 Validação**

grep verify expect nos 14 READMEs; leitura de readme.go (regex compilada sem âncora; usa Match).

---

### [M3] O relatório corrigido de problem-mem-string-concat mostra mem.leak crítico, alloc_churn e gc_pressure  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: -fixed e README
- **Área:** `examples/problem-mem-string-concat/output-fixed/report.json · examples/problem-mem-string-concat/README.md:28-31`

**📋 Descrição**

output-fixed/report.json tem mem.leak (critical) em main.corrected:51, mem.alloc_churn e cpu.gc_pressure. O README só avisa de alloc_churn e gc_pressure e afirma "report of the corrected version, without this code". Também em output/report.json do defeito aparece mem.leak critical que o README e o commands.txt (gravado em outra rodada) não citam. No mem-read-all o -fixed traz mem.alloc_churn em main.prepare; em heap-escape traz cpu.hot_path em main.corrected; em alloc-churn traz cpu.busy_loop em main.corrected.

**💥 Impacto**

PRJ-08 §3 exige só a ausência do código do exemplo, então não reprova, mas o exemplo de correção mostra um vazamento crítico no código corrigido. Isso é falso positivo do mem.leak com dois heap em 500 ms sobre buffer que cresce e reinicia, ou um limiar do exemplo fraco, e treina o usuário a desconfiar da ferramenta.

**🔁 Como reproduzir**

make examples-record EXAMPLE=problem-mem-string-concat e ler output-fixed/report.json.

**✅ Exemplo de correção**

```
Subir mem.leak_min_growth_bytes no exemplo (como já é feito em read-all, 64 MiB) e documentar no README; ou tirar KindHeap/Pair da receita; e fazer o -fixed de cada exemplo sair limpo.
```

**🧪 Testes de regressão**

-fixed sem nenhum finding como invariante de exemplo; ou lista explícita dos códigos aceitos.

**🔎 Validação**

Leitura dos output-fixed/report.json de todos os exemplos (códigos listados no relatório).

---

## 🔵 Baixo (5)

### [B1] README promete "one finding" mas a saída e o report.json mostram vários, e as gravações divergem entre si  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: oscilação
- **Área:** `examples/problem-mem-alloc-churn/README.md · problem-mem-string-concat/README.md · */output/commands.txt vs */output/report.json`

**📋 Descrição**

Em string-concat, output/report.json tem mem.leak, mem.string_concat, cpu.gc_pressure e cpu.hot_path; commands.txt (outra rodada do mesmo record.sh) tem hot_path, string_concat e gc_pressure, sem o leak. alloc-churn imprime 2 linhas e o README diz "prints one finding". O README de read-all já admite ~1 em 3 execuções com só alloc_churn na linha.

**💥 Impacto**

O leitor compara o README com o que roda e vê diferença; achados secundários oscilam entre execuções.

**🔁 Como reproduzir**

Rodar ./bin/examples/problem-mem-string-concat algumas vezes.

**✅ Exemplo de correção**

```
Reescrever as frases para "the first line is ..." e listar os secundários possíveis.
```

**🧪 Testes de regressão**

Teste de README que exige o achado principal e tolera os secundários listados.

**🔎 Validação**

Comparação dos JSON e commands.txt versionados.

---

### [B2] README de gc-pressure chama o Location vazio de lacuna do detector; é exceção registrada, e a saída imprime ".:0"  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Lacuna 2
- **Área:** `examples/problem-cpu-gc-pressure/README.md:28-29 · example_test.go:19-21 · main.go (impressão)`

**📋 Descrição**

RFC-0004 §5 R4 e §10.1 (2026-11-26, BE-F1-007, M3) registram o local vazio com attribution=user como exceção a PRJ-04 §6 (DER-02 §3 não tem enum process; fica para BE-F3-007). O README cita AGENTS.md §3 e diz que o owner decide: não há lacuna, há decisão registrada. A linha impressa fica "cpu.gc_pressure  .:0".

**💥 Impacto**

Texto induz o leitor a achar que a ferramenta emite problema sem local por falha.

**🔁 Como reproduzir**

Ler ./problem-cpu-gc-pressure.

**✅ Exemplo de correção**

```
Trocar o parágrafo por: "cpu.gc_pressure is a process-wide finding: it has no location by design (RFC-0004 §5 R4, §10.1); the evidence names the largest allocator." E imprimir "(process)" quando Location.File for vazio.
```

**🧪 Testes de regressão**

Teste de que a evidência cita o alocador (já indicado no comentário, mas só CountCode é checado).

**🔎 Validação**

RFC-0004 linhas 47 e 127.

---

### [B3] Teste de mem-read-all aceita mem.read_all ou mem.alloc_churn na mesma linha  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Lacuna 3
- **Área:** `examples/problem-mem-read-all/example_test.go:22-26 · README.md:11 e 30`

**📋 Descrição**

O README admite que o vencedor da linha depende do momento dos snapshots (cerca de 1 em 3 execuções só alloc_churn). O teste e o verify aceitam os dois. O exemplo não prova mem.read_all, que é o código do nome do exemplo.

**💥 Impacto**

T3 (b) fica enfraquecido; ADR-0021 item 2 diz um exemplo por código.

**🔁 Como reproduzir**

Rodar o exemplo várias vezes.

**✅ Exemplo de correção**

```
Ver recomendação na lacuna 3 do relatório.
```

**🧪 Testes de regressão**

Teste que roda o detector sobre perfil fixo (dois heap gravados) e exige mem.read_all.

**🔎 Validação**

Leitura do teste e do README.

---

### [B4] exampletest vira pacote público do módulo raiz e tem 55,2% de cobertura  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: arquivos fora de Arquivos:
- **Área:** `tools/examples/exampletest/*.go · internal/archtest/examples_test.go`

**📋 Descrição**

Arquivos: da tarefa lista layout_test.go e record.sh, mas os 14 exemplos importam github.com/fsvxavier/gopherscope/tools/examples/exampletest, que não está listado nem justificado. O pacote importa testing em código não-teste e fica importável por usuários. internal/archtest/examples_test.go também não está listado (archtest_test.go está). O coverage-check passa (99,5% total), mas o pacote fica em 55,2%.

**💥 Impacto**

Superfície pública não pretendida e diferença não registrada na entrega (AGENTS.md §2).

**🔁 Como reproduzir**

go list ./tools/examples/exampletest; make coverage-check.

**✅ Exemplo de correção**

```
Registrar na entrega e no RFC-0016 §10.1; considerar internal/ não é possível (os exemplos são outros módulos), então documentar o pacote como ferramenta interna do repositório.
```

**🧪 Testes de regressão**

Teste de arquitetura que proíbe importar tools/examples/exampletest fora de examples/ e tools/.

**🔎 Validação**

git diff --stat contra Arquivos: da tarefa.

---

### [B5] Texto de entrega vazou para README e comentários dos exemplos  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: README
- **Área:** `examples/healthy/README.md:10-12 · examples/healthy/main.go:48-50 · problem-*/README.md (Gap) · example_test.go`

**📋 Descrição**

Frases como "registered in the delivery of BE-F1-017" e "a decision to register with the owner" ficam no README e no godoc dos exemplos, que são o primeiro contato do usuário (PRJ-01).

**💥 Impacto**

Texto de processo no material de divulgação; vira lixo depois que o owner decidir.

**🔁 Como reproduzir**

Ler os READMEs.

**✅ Exemplo de correção**

```
Remover o trecho depois da decisão do owner; manter só o motivo técnico.
```

**🧪 Testes de regressão**

-

**🔎 Validação**

grep -rn "delivery" examples/.

---


## ❌ Descartados (falsos-positivos)

### [D1] Caminho absoluto em output/

- **Área:** `examples/**/output*`

**Motivo:** grep -rn '/home\|/mnt' examples/ sem ocorrência; o relatório traz só main.go.

---

### [D2] Dependência nova no go.mod do raiz

- **Área:** `go.mod`

**Motivo:** go mod tidy && go mod verify sem diferença; git diff de go.mod e go.sum vazio.

---

### [D3] Quadro do defeito cai na autoexclusão (RFC-0016 I4)

- **Área:** `examples/*/go.mod`

**Motivo:** Módulo example.com/gopherscope-examples/<nome>; TestExampleLayout passa e as funções aparecem como main.<função> com origin user.

---

### [D4] Teste compara output/ byte a byte

- **Área:** `example_test.go`

**Motivo:** Nenhum teste lê output/ para comparar; só RunReadme grava commands.txt sob GS_EXAMPLE_RECORD.

---


---

## Veredito, verificações e lacunas (complemento do revisor)

**Veredito: aprovado com ressalvas.** Nenhum achado Crítico ou Alto. M1 foi corrigido neste review (commit na branch). M2 e M3 e as 5 lacunas pedem decisão do owner antes de a tarefa ser marcada como concluída.

**Revisado:** PR #37, branch `feat/BE-F1-017` (base `develop`), tarefa BE-F1-017, contra RFC-0016 (§10.1 lido primeiro), ADR-0020, ADR-0021 e o Foco de revisão da tarefa.

### Verificações executadas (saídas resumidas)

| Comando | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check` | todos exit 0; lint "0 issues"; doc-check "ok"; acervo: 60 IDs, 58/58 tarefas; cobertura 99,5% (limiar 98%) |
| `GOFLAGS=-count=1 make examples` (sem cache), duas vezes | exit 0 nas duas; nenhum exemplo falhou. Rodou com carga concorrente de outro worktree na mesma máquina |
| `bash tools/checktree.sh` | ok |
| `go vet ./...`; `gofmt -l .` | sem saída |
| `go mod tidy && go mod verify` (raiz, healthy, problem-mem-leak, problem-cpu-hot-path, analyze-offline) | "all modules verified"; `go.mod`/`go.sum` sem diferença |
| `grep -rn '/home\|/mnt' examples/` | sem ocorrência |

Flakiness: os testes não oscilaram em 2 rodadas, mas os achados secundários oscilam (B1, M3), e o README de read-all admite 1 em 3 execuções só com `mem.alloc_churn`.

### As 5 lacunas

1. **healthy sem heap.** Recomendo manter sem heap e registrar a revisão em RFC-0016 §10.1 e no ADR-0021 item 1 (novo ADR que substitui, pois ADR aceito não se edita): com um único retrato, `mem.leak` lista retentores como `info` (RFC-0005 §6), o que contradiz "findings vazio". A alternativa fiel ao ADR é dois heaps (`Pair`) e provar que o `healthy` fica limpo; isso depende de o limiar de crescimento não disparar e deve ser medido antes. O que não pode ficar é a divergência calada: hoje README e godoc dizem "decisão a registrar com o owner".
2. **cpu.gc_pressure sem local.** Não é lacuna: RFC-0004 §5 R4 e §10.1 (BE-F1-007, M3) registram a exceção a PRJ-04 §6, e ela vale sobre AGENTS.md §3 (o RFC detalha a regra do projeto). Recomendo corrigir o README (B2), imprimir "(process)" e manter a checagem por código e alocador na evidência. M1 corrigido.
3. **read_all vs alloc_churn.** Recomendo definir a ordem no RFC-0005 (reivindicação da mesma linha: `mem.read_all` é mais específico, deve ganhar) e voltar o teste a exigir `mem.read_all`; até lá o exemplo não prova o código que dá nome a ele. A ordem pertence ao detector, não ao exemplo.
4. **`main.go` e não `<nome>/main.go`.** Inalcançável: `relPath`/`inModule` (`analysis/path.go`) devolvem o caminho relativo à raiz do módulo, e a raiz do módulo do exemplo é a própria pasta. `MainPackageFromBuildInfo()` (`analysis/origin.go:43`) devolve `bi.Path`; com binário compilado é o caminho do módulo (`example.com/gopherscope-examples/<nome>`, dir `""`, resultado `main.go`) e com `go run` é `command-line-arguments`, que cai no atalho "última ocorrência de `/<nome>/`" e dá o mesmo `main.go`. Recomendo revisar RFC-0016 R4 b em §10.1 para "terminando em `main.go`" (o teste já faz isso).
5. **`input/cpu.pb.gz`.** Recomendo manter `.pb.gz`: é o formato que `pprof.StartCPUProfile` e `/debug/pprof/profile` gravam e o leitor aceita gzip; ignorar o `.gitignore` com exceção para `.pprof` serviria só a um nome. Registrar em RFC-0016 §3 (a tabela diz `.pprof`).

### Documentação (AGENTS.md §7)
`make doc-check` ok; godoc e cabeçalhos dos arquivos revisados estão em inglês, com cabeçalho separado de `package`.

### Não conferido
Provas negativas T7 (apagar README, plantar defeito em `-fixed`, laço no `healthy`, regex trocada) não foram executadas, exceto a análise estática de M1 e M2. Não rodei `-lang pt-BR`. O CI remoto foi ignorado, como pedido. Não verifiquei o HTML do relatório em `docs/` além do build do script.
