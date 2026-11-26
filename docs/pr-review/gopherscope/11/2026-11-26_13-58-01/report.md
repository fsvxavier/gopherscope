# Code Review — PR #11

**PR:** [BE-F0-008: banco de ensaio dos detectores](https://github.com/fsvxavier/gopherscope/pull/11)
**Merge:** `feat/BE-F0-008` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 13:58:01

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] Retrato de heap sem GC antes: inuse reflete o último GC, o par de retratos pode não mostrar crescimento  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `internal/testprog/harness.go:168-171`

**📋 Descrição**

snapshots chama pprof.Lookup(kind).WriteTo sem runtime.GC(). A documentação de runtime/pprof diz que o perfil de heap reporta estatísticas do último GC concluído e omite alocações mais recentes.

**💥 Impacto**

BE-F1-008 (mem.leak, dois retratos com Pair) pode ter um cobaia que vaza de fato e dois retratos iguais ou sem crescimento, tornando o teste ao vivo instável. Hoje nenhum teste usa heap.

**🔁 Como reproduzir**

Capture{Kinds:[heap], Window:1s, Pair:true, PairGap:300ms} com um cobaia que acumula memória; comparar inuse_space dos dois retratos.

**✅ Exemplo de correção**

```
No ramo de snapshots, antes do WriteTo de heap/allocs: runtime.GC() (não altera MemProfileRate, ADR-0006).
```

**🧪 Testes de regressão**

TestCollectPairHeap: cobaia que retém 4 MiB por 100 ms; os dois retratos devem ter inuse_space crescente.

**🔎 Validação**

Leitura de go doc -all runtime/pprof (linhas 164-167) e do código; não executado com heap porque nenhum cobaia de heap existe nesta tarefa.

---

## 🔵 Baixo (4)

### [B1] Collect espera done sem limite e deixa o cobaia rodando após t.Fatalf  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `internal/testprog/harness.go:133-147`

**📋 Descrição**

O laço aguarda <-done; um Run que ignora ctx trava o teste até o -timeout 30s. Um t.Fatalf dentro de pprof.Do (snapshots) encerra a goroutine do teste e as taxas de block/mutex são restauradas enquanto o cobaia ainda roda.

**💥 Impacto**

Diagnóstico ruim (timeout genérico) e contaminação possível do teste seguinte, só em caso de cobaia mal escrito.

**🔁 Como reproduzir**

Registrar Program{Run: func(ctx){ for {} }} e chamar Collect.

**✅ Exemplo de correção**

```
select { case <-done: case <-time.After(c.Window + time.Second): t.Fatalf("programa %s ignorou o contexto", p.Name) }
```

**🧪 Testes de regressão**

TestCollectIgnoresCtx com Run que ignora ctx deve falhar em até Window+1s.

**🔎 Validação**

Leitura do código; não reproduzido.

---

### [B2] Perfil gravado leva /tmp/go-build.../exe/record como nome de mapeamento  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `analysis/testdata/hotpath.cpu.go1.26.pprof · analysis/testdata/hotpath.cpu.go1.27.pprof`

**📋 Descrição**

strings nos dois perfis: não há /mnt/, /home/ nem usuário (o -trimpath funcionou: caminhos são github.com/fsvxavier/gopherscope/...). Resta o nome do mapeamento '/tmp/go-build<N>/b001/exe/record' e o build-id, que mudam a cada go run.

**💥 Impacto**

Não vaza dado da máquina, mas torna a regravação sempre diferente (make record em 1.27 deu diff no arquivo versionado); ruído em PRs futuros.

**🔁 Como reproduzir**

make record; git status mostra o perfil da versão ativa modificada sem mudança de código.

**✅ Exemplo de correção**

```
Aceitar e documentar no Runbook, ou compilar o recorder (go build -trimpath -o ...) antes de rodar. Não corrigido aqui.
```

**🧪 Testes de regressão**

Teste que roda strings sobre os .pprof e falha em /mnt/, /home/ (útil e barato).

**🔎 Validação**

Conferido com strings nos dois arquivos; make record rodado e o arquivo regravado foi revertido com git checkout.

---

### [B3] Taxa de block restaurada para 0 sem ler o valor anterior (ADR-0006)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `internal/testprog/harness.go:107-110`

**📋 Descrição**

runtime não tem getter para SetBlockProfileRate; o harness volta a 0 e documenta o atalho. Aceitável para ferramenta de teste: o processo de teste não liga block por conta própria, e mutex usa o valor devolvido por SetMutexProfileFraction. Estado global: dois Collect com block/mutex em t.Parallel interferem.

**💥 Impacto**

Se um teste futuro de sessão ligar block antes de chamar Collect, perde a taxa. Sem efeito hoje.

**🔁 Como reproduzir**

Teste que chama runtime.SetBlockProfileRate(5) e depois Collect([block]).

**✅ Exemplo de correção**

```
Registrar no godoc de Collect que não é seguro com t.Parallel nem com block ligado por quem chama.
```

**🧪 Testes de regressão**

TestCollectRestores já cobre mutex e CPU; acrescentar a nota de não paralelismo.

**🔎 Validação**

Leitura do código e do TestCollectRestores.

---

### [B4] AssertFinding só confere código e linha; BE-F1-011 pede severidade e confiança  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `internal/testprog/expect.go:60-70`

**📋 Descrição**

Expect{Code,File,Line} é a interface da tarefa e atende BE-F1-005 e BE-F1-008. BE-F1-011 pede 'high no Go 1.27, medium, não passa de low': o teste terá de inspecionar fs à mão. Além disso Line é única: no hotpath a CPU se divide entre as linhas 26 (33%) e 27 (67%), então BE-F1-005 deve apontar a linha 27 (decisão a registrar no RFC-0004).

**💥 Impacto**

Sem bloqueio; só repetição de código nos 19 detectores.

**🔁 Como reproduzir**

-

**✅ Exemplo de correção**

```
Opcional na BE-F1-011: helper AssertFindingLevel ou campo Level em Expect.
```

**🧪 Testes de regressão**

-

**🔎 Validação**

Leitura dos blocos BE-F1-005, 008 e 011 de next_steps/F1.md.

---


## ❌ Descartados (falsos-positivos)

### [D1] Nota de cobertura em BE-F1-015 (exclusões tools/**, internal/testprog/**, archtest)

- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-015.md`

**Motivo:** Aceita: coerente com PRJ-08 §2 (gate mede a biblioteca); tools/coverage/check.sh ainda não tem exclusões, mas o limiar é 0 até BE-F1-015, e a nota diz que thresholds.yaml as lista. Cobertura medida: total 94.1%, analysis 99.2%, testprog 85.6%.

---

### [D2] Asserção de topo de CPU pulada sob -race com cobertura atômica

- **Área:** `internal/testprog/harness_test.go:75-104`

**Motivo:** Aceita: pulo restrito a testing.CoverMode()==atomic, make test mantém a asserção e o atalho está documentado.

---


---

## Escopo, verificações e veredito (BE-F0-008, commit d6c336a)

- **Escopo:** PR 11, branch feat/BE-F0-008 sobre develop; tarefa BE-F0-008; papel de revisão e testes.
- **Comandos:** `make build test lint archtest doc-check acervo-check coverage-check` EXIT=0 (lint "0 issues"; cobertura total 94.1% com limiar 0; analysis 99.2%, testprog 85.6%); `go vet`, `gofmt -l .` vazios; `go mod tidy && go mod verify` sem diff (`go 1.26.0`); `tools/checktree.sh` ok; `go test -race -timeout 30s ./internal/testprog/... -count=5` ok (sem flake); `make record` (Go 1.27.4) regrava só o perfil go1.27, revertido.
- **Aceite:** perfis go1.26 e go1.27 existem; `Expectations` devolve a linha do comentário; harness restaura mutex e CPU; janela limitada a 2 s; sem /mnt/ nem /home/ nos perfis (strings).
- **Documentação do código (AGENTS.md §7, inglês):** cabeçalho em todo .go, doc.go nos pacotes novos, exportados documentados; `make doc-check` ok.
- **ADR-0003:** `go tool pprof` não aparece no caminho de execução; o harness usa runtime/pprof. **RFC-0003 §5 R7:** a carga roda de context.Background sem o rótulo, o harness sob gopherscope=1.
- **Diferenças do PR:** todas aceitas (arquivos extras de apoio, `package hotpath`, pulo sob cobertura atômica, nota em BE-F1-015, 67%/33% das linhas 27/26 como dado para BE-F1-005). `CollectPair` não existe: o par é `Capture.Pair` (conforme o texto da tarefa).
- **Suficiência da API para a F1:** adequada para BE-F1-005; para BE-F1-008 falta GC antes do retrato de heap (M1); BE-F1-011 precisará checar severidade à mão (B4).
- **Sem conferência:** Go 1.26 não reexecutado (só o 1.27 ativo); CI (matriz e checagem de perfil faltando) não existe fora de ci.yml e não foi avaliado; heap/goroutine/block ao vivo não têm teste.

**Veredito: aprovado com ressalvas** (M1 a tratar na BE-F1-008 ou antes; B1 a B4 opcionais).
