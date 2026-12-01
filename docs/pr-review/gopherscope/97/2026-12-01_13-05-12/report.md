# Code Review — PR #97

**PR:** [BE-F5-012: exemplos problem-* de conc.low_parallelism e rt.gc_latency](https://github.com/fsvxavier/gopherscope/pull/97)
**Merge:** `feat/BE-F5-012` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 13:05:12

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **3**.

---

## 🔵 Baixo (3)

### [B1] Variavel local work sombreia a funcao work no exemplo conc-low-parallelism  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** leitura de codigo
- **Área:** `examples/problem-conc-low-parallelism/main.go:93 · main.go:59`

**📋 Descrição**

Em scenario, `work := defect` declara uma variavel que sombreia a funcao de pacote `work(mu *sync.Mutex)`, que e o local que o relatorio nomeia. Compila e vet/lint passam, mas confunde o leitor que segue o README ate `main.work`. Os outros exemplos usam o mesmo nome sem colisao.

**💥 Impacto**

Apenas legibilidade do material didatico.

**🔁 Como reproduzir**

Ler main.go linhas 59 e 93.

**✅ Exemplo de correção**

```
-	work := defect
+	run := defect
 	if fixed {
-		work = corrected
+		run = corrected
 	}
 ...
-		work(ctx)
+		run(ctx)
```

**🧪 Testes de regressão**

Nenhum novo: TestProblemFound e o README (sed -n 60p) continuam validos, pois a linha 60 nao muda.

**🔎 Validação**

Leitura do arquivo; go vet e golangci-lint sem aviso.

---

### [B2] Marcador gopherscope:expect nao e verificado por nenhuma ferramenta  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** prova negativa
- **Área:** `examples/problem-conc-low-parallelism/main.go:60 · examples/problem-rt-gc-latency/main.go:47`

**📋 Descrição**

O comentario de marcador so existe nestes dois exemplos e nenhum teste ou script o le (grep em tools/ e Makefile sem resultado). Quem protege a linha e o `sed -n 'NNp' main.go` do README. Remover o marcador mantem tudo verde; deslocar a linha faz TestReadmeCommands falhar (provado).

**💥 Impacto**

O marcador pode apodrecer sem aviso; README e teste de achado seguram o comportamento real.

**🔁 Como reproduzir**

Apagar o comentario de marcador e rodar go test: passa.

**✅ Exemplo de correção**

```
Remover o marcador, ou fazer um teste comparar a linha do achado com a linha que tem gopherscope:expect.
```

**🧪 Testes de regressão**

Teste que le main.go, acha a linha com o marcador e compara com a linha do achado.

**🔎 Validação**

Prova negativa: linha deslocada falha em TestReadmeCommands (sed -n '60p'); marcador removido nao falha nada.

---

### [B3] RFC-0016 §10.1 item 4 e README descrevem o efeito da ordem de Kinds de forma mais estreita que a medicao  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** medicao
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md:198 · examples/problem-rt-gc-latency/README.md`

**📋 Descrição**

Com Kinds {allocs, trace}, em tres execucoes do binario (sem -race) o local saiu main.build main.go:32 em 1 e (process) em 2; no go test -race saiu (process). O texto cita so build:32. A decisao (trace antes de allocs) esta justificada: a ordem inversa e instavel e nunca chegou a main.defect.

**💥 Impacto**

Texto impreciso; a escolha do codigo esta correta.

**🔁 Como reproduzir**

Trocar a ordem em main.go:87 e rodar o binario 3 vezes ou go test -run TestProblemFound.

**✅ Exemplo de correção**

```
Acrescentar: com allocs antes, o local variou entre main.build e (process).
```

**🧪 Testes de regressão**

Nao se aplica (texto).

**🔎 Validação**

Execucoes na revisao: build:32, (process), (process); TestProblemFound falhou com (process).

---



---

## Complemento da revisao (AGENTS.md §5)

**Veredito: aprovado com ressalvas** (3 achados Baixos, nenhum bloqueia). Tarefa BE-F5-012 (entrega parcial: `rt.sched_latency` fica com BE-F5-013, registrado em RFC-0016 §10.1). Branch feat/BE-F5-012, commit revisado 0aac31b; commit de teste da revisao b240154.

**Skills lidas:** `.claude/skills/pr-review/SKILL.md`, `golang-testing`, `go-pprof-profiling`, `golang-profile-heap`, `go-concurrency-safety`, `go-context-lifecycle` (todas em `.claude/skills/`). Anti-hallucination invocada primeiro. `go-concurrency-safety`/`go-context-lifecycle`: cada carga tem dono (scenario), condicao de parada (cancel) e espera (`<-done`); sem goroutine sobrando. `golang-testing`: invariantes por teste, `-race` sempre; teste de restauracao acrescentado. `go-pprof-profiling`/`golang-profile-heap`: usadas so para conferir que a localizacao vem de `alloc_space` e que a ordem trace/allocs altera o local.

**Medicoes (processos separados, binario -race, 5 por modo):** conc defeito 5/5 `conc.low_parallelism main.work main.go:60`; conc -fixed 5/5 vazio; gc defeito 5/5 `rt.gc_latency main.defect main.go:47`; gc -fixed 5/5 vazio. `go test -race -timeout 30s`: conc 16,3 s, gc 16,2 s (limite 30 s). Host com Docker da BE-F5-008 ativo (grafana/tempo): tempos podem estar inflados; a margem de 14 s e o ponto de atencao.

**Provas negativas:** (1) conc com carga sem lock global: TestProblemFound falha (0 achados). (2) conc com uma linha a mais antes de `work`: TestReadmeCommands falha em `sed -n '60p'`. (3) gc sem a alocacao: TestProblemFound falha. (4) pasta problem-rt-sched-latency criada: TestAllProblemCodes falha ("remove it from schedExceptions"). (5) gc sem restaurar GC percent: novo TestFixedClean falha ("GC percent 100 -> 10"). (6) Kinds invertido: local instavel (B3).

**Gates:** `make lint` ok (0 issues em todos os modulos); `make doc-check` ok; `make acervo-check` ok; `go vet`, `go mod tidy -diff`, `go mod verify` ok nos dois exemplos; `go test -race ./tools/examples/...` ok; gofmt vazio.

**Teste acrescentado:** `assertRestored` em `TestFixedClean` dos dois exemplos (GOMAXPROCS, GC percent, goroutines).

**Nota:** uma pasta de relatorio indevida `docs/pr-review/gopherscope/95/2026-12-01_13-03-12/` foi gerada por engano na revisao (untracked, nao commitada); remover.
