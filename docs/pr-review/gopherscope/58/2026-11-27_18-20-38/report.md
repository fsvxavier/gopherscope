# Code Review — PR #58

**PR:** [fix: pista de onde olhar em cpu.gc_pressure; conc.thread_creation sem pista](https://github.com/fsvxavier/gopherscope/pull/58)
**Merge:** `fix/process-findings-hint` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 18:20:38

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (2)

### [M1] RFC-0006 §10.1 atribui o handoff de syscall a reentersyscall; o código citado está em entersyscallblock  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Conferência na fonte do Go 1.27.4 (item 4)
- **Área:** `Arch/RFC/RFC-0006-detectores-de-concorrencia.md (§10.1, entrada de 2026-11-27)`

**📋 Descrição**

A entrada diz que reentersyscall faz systemstack(... handoffp(releasep())) nas linhas ~4865-4869. Em /usr/local/go/src/runtime/proc.go (go1.27.4) essas linhas estão em entersyscallblock (func na linha 4830); reentersyscall (4642) só usa systemstack para runSafePointFn, tracer e entersyscallWakeSysmon. O caminho comum de um syscall bloqueante é retake (6681) chamado pelo sysmon, com handoffp na linha 6766; o sysmon nasce em systemstack(newm(sysmon)) (linha 179). A conclusão (M criado a partir do g0, mcommoninit só chama callers fora do g0, linhas 1011-1016, allocm chama mcommoninit) está correta.

**💥 Impacto**

Registro de RFC com função errada: o próximo leitor que conferir na fonte não acha o que a entrada diz.

**🔁 Como reproduzir**

sed -n 4830,4870p /usr/local/go/src/runtime/proc.go; awk para achar a função que contém a linha 4865.

**✅ Exemplo de correção**

```
Trocar 'reentersyscall' por 'entersyscallblock' e acrescentar 'retake (sysmon, linha ~6766)'. Aplicado no commit desta rodada.
```

**🧪 Testes de regressão**

Não se aplica (documento); check_ids.py e check_tarefas.py continuam verdes.

**🔎 Validação**

Leitura da fonte do runtime do Go 1.27.4. Não foi verificado que todo caminho de criação de M por cgo caia no g0 (cgocall -> entersyscall, handoff por retake); a generalização 'estrutural' para todas as threads fica sem prova exaustiva.

---

### [M2] Exemplo problem-cpu-regex-compile: achado cpu.gc_pressure instável e arquivos gravados incoerentes  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Item 5 do pedido
- **Área:** `examples/problem-cpu-regex-compile/output/commands.txt:2 · output/report.json · README.md:25`

**📋 Descrição**

commands.txt (execução 1 do binário) listava cpu.gc_pressure, mas report.json (outra execução) não tinha o achado; o README afirmava que a mesma execução imprime cpu.gc_pressure. Em 4 regravações seguidas: gc_share 0,2584 (com achado), ausente, 0,282 (com achado), ausente; a mediana fica na borda de 0,25 (RFC-0004 §5 R4), então o achado aparece e some por execução, também entre commands.txt e report.json da mesma regravação.

**💥 Impacto**

Fixture e documentação se contradizem; o teste verify do README só exige cpu.regex_compile, então o CI não pegaria a diferença, mas o leitor vê uma saída que não reproduz.

**🔁 Como reproduzir**

make examples-record EXAMPLE=problem-cpu-regex-compile, repetir 4 vezes e comparar commands.txt e report.json.

**✅ Exemplo de correção**

```
README: 'Some runs also print cpu.gc_pressure (process) ... near the 25% limit ... comes and goes between runs. The recorded files below are of a run without it.' Regravar até output/commands.txt, output/report.json e output-fixed/report.json ficarem sem o achado. Aplicado.
```

**🧪 Testes de regressão**

O verify do README continua exigindo só cpu.regex_compile (estável). Sugestão fora desta PR: um exemplo estável para gc_pressure já existe em problem-cpu-gc-pressure (gc_share 0,51).

**🔎 Validação**

Repro empírico (4 regravações, resultados alternados).

---

## 🔵 Baixo (1)

### [B1] Texto do fix diz '100% do alocado' para fração 0,996  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Leitura do report.json de problem-cpu-gc-pressure
- **Área:** `report/catalog/pt-BR.json (cpu.gc_pressure.fix) · examples/problem-cpu-gc-pressure/output/report.json`

**📋 Descrição**

alloc_space_top_share = 0,996 sai como '100%' pela função pct (arredondamento só na apresentação, RFC-0015 §5 R3). Correto pela regra, mas 100% afirma mais do que a evidência (os outros dois sítios somam 0,35%).

**💥 Impacto**

Cosmético; a evidência no JSON está certa (0,996).

**🔁 Como reproduzir**

Ler o campo fix do achado cpu.gc_pressure no report.json do exemplo.

**✅ Exemplo de correção**

```
Nenhuma mudança exigida; se o owner quiser, 'mais de 99%' exige regra de arredondamento nova em RFC-0015 R3.
```

**🧪 Testes de regressão**

Não se aplica.

**🔎 Validação**

Leitura do exemplo regravado.

---


## ❌ Descartados (falsos-positivos)

### [D1] Texto não cita função: leitura do implementador errada?

- **Área:** `Arch/RFC/RFC-0015 R2 e §7`

**Motivo:** Leitura correta. R2 não trata de IA: diz que o local não é escrito no catálogo, 'para o nome da função nunca passar pelo modelo' (modelo = text/template), e §7 diz que nome de função, arquivo e rótulo vêm do perfil como dado não confiável (PRJ-07). A seção do modelo (linha 102) lista os dados 'sem Location'. Citar função e linha no fix exige revisão registrada de RFC-0015 R2/§7 (e decisão de PRJ-07); com o escape do formato (R1) o risco de injeção cai, mas a regra atual proíbe. Alternativa sem revisão: a página e os exportadores já montam o local a partir da evidência (nota 'função arquivo:linha' de alloc_space_top_share).

---

### [D2] es-ES no catálogo

- **Área:** `report/catalog`

**Motivo:** Só existem pt-BR.json, en-US.json e evidence.json; nada a apontar.

---


## Verificação e veredito (rodada 1)

**Veredito: aprovado com ressalvas.** Os dois achados Médios foram corrigidos nesta rodada (commit `4dec419`); resta uma ressalva de ambiente e uma decisão do owner.

- Skills: `/anti-hallucination` (`.claude/skills/anti-hallucination/SKILL.md`) e `/pr-review` (`.claude/skills/pr-review/SKILL.md`). Apoio de pprof (`golang-profile-heap`, `go-pprof-profiling`) não foi necessário além da leitura de `alloc_space` no código.
- Comandos verdes: `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check` (cobertura 99,3%, limiar 98%; rbcheck 22 códigos, 22 guias), `make integration` (saída 0), `GOFLAGS=-count=1 make examples` (saída 0, depois da regravação).
- **Não verificado:** `make mutation PKG=./detector/cpu/` falha com `panic: error, this is temporary` em `gremlins@v0.6.0/internal/engine/executor.go:165` (`wdDealer.Get`, cópia do módulo para o diretório de trabalho). Falha igual no checkout principal em `develop`, então não é causada por esta PR; o gate de mutação fica sem conferência local.
- Item 1 (`detector/cpu/gc.go`): limiar `cpu.gc_pressure_hint_top` declarado com padrão 3 e domínio `[1,+Inf)` (ADR-0013), registrado na tabela de RFC-0004 §5 e em §10.1; fonte `allocs` e, sem ele, `heap` com `alloc_space`; `allocProfile` descarta total zero e `allocHint` também; `alloc_space_top_share` é fração do total da fonte; local continua vazio. Godoc cita RFC, limiar e exemplo numérico (5 MB de 15 MB, 0,3333). Três casos: dispara (`TestHintShare`), não dispara (`TestGCIdle`), limiar exato (`TestGCIdleBoundary`), mais `TestHintTopThreshold`, `TestHintFromHeap`, `TestNoAllocsNote`, `TestZeroAllocsNoHint`, `TestAllocHintZeroTotal`.
- Item 2 (texto): catálogo só tem pt-BR e en-US (sem es-ES). Guarda por `index .Ev "alloc_space_top_share"` com `.Metric` correta para `missingkey=error`. **Parecer sobre citar a função:** a leitura do implementador está certa. RFC-0015 R2 não trata de IA: diz que o local não é escrito no catálogo "para o nome da função nunca passar pelo modelo" (o `text/template`), e §7 trata nome de função, arquivo e rótulo como dado não confiável do perfil (PRJ-07); a lista de dados do modelo é "sem `Location`". Pôr função e linha no `fix` exige revisão registrada de RFC-0015 R2 e §7 (e decisão sobre PRJ-07). O escape do formato (R1) mitiga o risco de injeção, mas não torna a regra atual permissiva. Caminho sem revisão: a página e os exportadores já têm a nota `função arquivo:linha` da evidência e podem exibi-la junto do `fix`.
- Item 3 (DER-02): nota de 2026-11-27 registra a métrica nova `alloc_space_top_share` e a nota de `gc_share`; nenhum campo foi renomeado.
- Item 4 (Go 1.27.4): `mcommoninit` só chama `callers(1, mp.createstack[:])` fora do g0 (proc.go 1011-1016) e `allocm` chama `mcommoninit` (linha ~2344). Correção M1: o handoff está em `entersyscallblock` (4830) e em `retake` (6681, `handoffp` na linha 6766), não em `reentersyscall`. A conclusão vale para o handoff de syscall; que toda thread de cgo nasça no g0 não foi provado de forma exaustiva.
- Item 5: ver M2. Quatro regravações alternaram o achado (gc_share 0,2584, ausente, 0,282, ausente); o README foi reescrito e as saídas regravadas sem o achado, coerentes entre `commands.txt`, `report.json` e `output-fixed/report.json`. Se o owner quiser `gc_pressure` determinístico, o exemplo `problem-cpu-gc-pressure` já o mostra (gc_share 0,51).
- Item 6: `grep -E "/home|/mnt|<hostname>"` nas saídas dos 5 exemplos regravados (`problem-conc-thread-creation`, `problem-cpu-gc-pressure`, `problem-cpu-regex-compile`, `problem-mem-alloc-churn`, `problem-mem-string-concat`): nenhuma ocorrência.
- Conferência da documentação do código (AGENTS §7): `make doc-check` ok; godoc das funções novas começa pelo nome.
