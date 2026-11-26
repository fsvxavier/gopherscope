# Code Review — PR #15

**PR:** [BE-F1-002: CPU por janela, sessão única e cancelamento](https://github.com/fsvxavier/gopherscope/pull/15)
**Merge:** `feat/BE-F1-002` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 14:56:18

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **4**.

---

## 🔵 Baixo (4)

### [B1] stopCPU não é adiado com defer: pânico entre startCPU e stopCPU deixaria o perfilador ligado  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco de revisão: pânico/cancelamento
- **Área:** `collector/cpu.go:28-40`

**📋 Descrição**

collectCPU chama startCPU e só depois stopCPU em linha. Hoje entre os dois só há NewTimer e select, que não entram em pânico; runStep recupera pânicos, mas não pararia o perfilador. Se o corpo crescer (BE-F1-003 em diante) ou um seam de teste entrar em pânico, o perfil fica ativo e a próxima sessão vira Skipped para sempre.

**💥 Impacto**

Nenhum hoje. Latente: perfilador de CPU preso ligado após pânico (ADR-0006: nada sobrevive à sessão).

**🔁 Como reproduzir**

Não dispara no código atual. Exigiria pânico entre as linhas 28 e 40.

**✅ Exemplo de correção**

```
after startCPU ok: stopped := false; defer func(){ if !stopped { stopCPU() } }(); ... stopCPU(); stopped = true; (ou um único defer que pare e preencha Duration/Data)
```

**🧪 Testes de regressão**

Teste com a janela cancelada por ctx cujo select é substituído por um seam que entra em pânico; depois pprof.StartCPUProfile(io.Discard) deve funcionar.

**🔎 Validação**

Leitura do código; go doc runtime/pprof.StopCPUProfile (retorna só após todas as escritas, então a leitura de buf depois dele é segura, confirmado). Não corrigido: o pânico não é alcançável hoje e a mudança exigiria teste novo para manter 100%.

---

### [B2] Seams startCPU, stopCPU e lookup são variáveis de pacote: seguros só sem t.Parallel  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco de revisão: seams
- **Área:** `collector/cpu.go:16-19 · collector/cpu_test.go:34-43 · collector/session_test.go:76-79`

**📋 Descrição**

Os testes trocam variáveis globais e as restauram (t.Cleanup em countStopCPU; restauração em linha em TestBusyReleased, sem t.Cleanup). Não há t.Parallel hoje (grep), e -race -count=10 passou. Se alguém paralelizar testes do pacote, haverá corrida de dados.

**💥 Impacto**

Corrida em testes futuros; nada em produção.

**🔁 Como reproduzir**

Adicionar t.Parallel() a TestBusyReleased e TestCancelStopsCPU e rodar com -race.

**✅ Exemplo de correção**

```
Em TestBusyReleased: saved := lookup; t.Cleanup(func(){ lookup = saved }) em vez de restaurar em linha; documentar no doc do pacote que os testes não são paralelizáveis.
```

**🧪 Testes de regressão**

Teste de arquitetura/lint que proíba t.Parallel em collector (opcional).

**🔎 Validação**

grep Parallel collector/*_test.go sem resultado; go test -race -count=10 verde.

---

### [B3] Skipped fixo 'cpu profile already in use' para qualquer erro de startCPU  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco de revisão: R1
- **Área:** `collector/cpu.go:28-31`

**📋 Descrição**

O texto fixo vale porque go doc StartCPUProfile só documenta esse erro (já ativo). Se uma versão futura do Go devolver outro erro, o motivo mostrado seria enganoso e o erro real se perderia.

**💥 Impacto**

Diagnóstico impreciso, hipotético.

**🔁 Como reproduzir**

Substituir startCPU por seam que devolve outro erro.

**✅ Exemplo de correção**

```
Skipped = "cpu profile already in use" só quando o erro for o do runtime; senão "cpu profile not started: " + err.Error().
```

**🧪 Testes de regressão**

Teste com seam devolvendo erro distinto verificando o texto.

**🔎 Validação**

go doc runtime/pprof.StartCPUProfile na versão do go.mod. O RFC-0002 R1 prescreve o texto; não alterado.

---

### [B4] Faltava teste de dois Runner (semáforo é global do processo)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco de revisão: ADR-0006
- **Área:** `collector/session_test.go`

**📋 Descrição**

TestBusy usava a mesma instância. A garantia 'uma sessão por processo' com dois Runner não tinha teste. O design está correto (slot de pacote), apenas sem prova.

**💥 Impacto**

Regressão silenciosa se o semáforo virasse campo de Runner.

**🔁 Como reproduzir**

Mover slot para dentro de Runner: todos os testes antigos continuam verdes.

**✅ Exemplo de correção**

```
Corrigido: TestBusyTwoRunners adicionado (commit próprio).
```

**🧪 Testes de regressão**

TestBusyTwoRunners.

**🔎 Validação**

go test -race -run TestBusy -count=5 verde; golangci-lint 0 issues.

---


## ❌ Descartados (falsos-positivos)

### [D1] Semáforo global quebra com dois Runner

- **Área:** `collector/session.go:19`

**Motivo:** Refutado: slot é variável de pacote; dois Runner compartilham a mesma exclusão (agora provado por teste).

---

### [D2] Goroutine vaza no cancelamento ou pânico

- **Área:** `collector/cpu.go · session.go`

**Motivo:** Refutado: o código não cria goroutine; timer.Stop em defer; slot liberado em defer; TestCancel confere NumGoroutine.

---

### [D3] Leitura de buf depois de StopCPUProfile é corrida

- **Área:** `collector/cpu.go:39-42`

**Motivo:** Refutado: go doc diz que StopCPUProfile só retorna após todas as escritas.

---

### [D4] StartCPUProfile falhando derruba perfil de terceiros

- **Área:** `collector/cpu.go:28`

**Motivo:** Refutado: em erro retorna antes de chamar stopCPU; TestCPUInUse confere que o de fora continua e que stopCPU não é chamado.

---


## Escopo, verificação e veredito (complemento do revisor)

- **Revisado:** PR #15, branch `feat/BE-F1-002` (base `develop`), tarefa BE-F1-002; RFC-0002 §5 R1, R8, §6, §9 T4, T5, T7; ADR-0006. Skills: `/pr-review`, `go-concurrency-safety`, `go-context-lifecycle`, `go-race-debugging` (`.claude/skills/*/SKILL.md`).
- **Testes:** `go test -race -timeout 30s -cover ./collector/... -count=1` ok, 100,0%. `-run 'TestBusy|TestCancel' -count=20` ok (26,8 s). `-count=10` do pacote inteiro: ok com `-timeout 120s` (45 s); com `-timeout 30s` estoura, pois o limite vale para o binário inteiro (10 repetições de ~4,5 s), não há falha de teste.
- **QA:** `make build test lint archtest doc-check acervo-check coverage-check` EXIT=0; `go vet ./...`, `gofmt -l .` limpos; `go mod tidy && go mod verify` sem diff ("all modules verified"); `golangci-lint run ./collector/...` 0 issues; cobertura global 94,6% (limiar 0% nesta fase).
- **Documentação (AGENTS.md §7, inglês):** cabeçalhos de arquivo, godoc dos exportados e RFC/ADR citados conferidos; sem pendência.
- **Respostas ao foco:** semáforo global de pacote é o correto (dois Runner compartilham; agora com teste); nenhuma goroutine criada; timer parado por defer; slot liberado por defer e pânico recuperado em `runStep`; leitura do buffer após `StopCPUProfile` é segura (go doc); seams sem `t.Parallel` hoje (B2).
- **Commit do revisor:** teste `TestBusyTwoRunners` (B4).
- **Veredito: APROVADO COM RESSALVAS** (apenas B1 a B3, Baixos e latentes; podem ser tratados ou registrados na entrega).
