# Code Review — PR #32

**PR:** [BE-F1-015: API de topo, autoexclusão, fusão io×conc e gate de cobertura 98%](https://github.com/fsvxavier/gopherscope/pull/32)
**Merge:** `feat/BE-F1-015` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 01:05:50

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (2)

### [M1] TestSelfExcluded nao discrimina: passa com a autoexclusao inteira removida  ·  🟡 Médio · P2

- **Estado:** Confirmado (corrigido neste review)
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `integration_test.go:62-98 · gopherscope.go:65 · analysis/self.go:19-26`

**📋 Descrição**

A janela de CPU da sessao quase nao amostra a propria sessao, entao o teste passa mesmo sem pprof.Do, sem o laco de quadros, sem o rotulo e sem Options.Exclude. A prova negativa registrada em RFC-0003 §10.1 (c) so cobre pprof.Do.

**💥 Impacto**

R7/T8 pareciam provados sem estar: uma regressao que devolvesse quadros da sessao ao relatorio passaria no CI.

**🔁 Como reproduzir**

Aplicar as quatro mutacoes (sem pprof.Do; sem filtro por quadro; sem os dois; sem Exclude no Load) e rodar go test -tags=integration -run TestSelfExcluded . : todas verdes.

**✅ Exemplo de correção**

```
Novo TestSelfExcludedDiscriminates: colhe heap e goroutine sob o rotulo com o cobaia busyloop ativo, exige quadro da sessao nos retratos carregados sem exclusao (controle positivo), nenhum com SelfMatcher e a goroutine do cobaia preservada.
```

**🧪 Testes de regressão**

TestSelfExcludedDiscriminates. Mutacoes confirmadas: sem filtro por quadro -> '1 session stacks left after the exclusion'; isencao de testprog desligada -> 'the cobaia goroutine was dropped'.

**🔎 Validação**

Mutacoes executadas em /tmp (scratchpad), codigo restaurado; novo teste verde na versao correta. Limite: o rotulo gopherscope=1 continua sem prova negativa propria (o filtro por quadro cobre os mesmos quadros).

---

### [M2] WithService nunca chega a Report.Session.Service  ·  🟡 Médio · P2

- **Estado:** Confirmado (corrigido neste review)
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `gopherscope.go:162-178 (sessionOf) · options.go:38`

**📋 Descrição**

sessionOf nao recebia o servico; so Meta.Service era preenchido. RFC-0001 §10.1 (a) afirma 'nome do servico no Session.Service e no Meta' e DER-02 §2/§5 usa session.service na coluna service do CSV.

**💥 Impacto**

Relatorio e CSV saem com service vazio mesmo com WithService configurado.

**🔁 Como reproduzir**

New(WithService("checkout")); Analyze(...); ler r.Session.Service -> vazio.

**✅ Exemplo de correção**

```
sessionOf(started, service, recipe, window, trigger) com Service: service; chamadas passam s.cfg.service.
```

**🧪 Testes de regressão**

TestSessionCarriesService (gopherscope_test.go).

**🔎 Validação**

Leitura do codigo e execucao do teste; correcao no commit desta revisao.

---

## 🔵 Baixo (3)

### [B1] thresholds.yaml exclui pacotes alem do que a nota da tarefa autoriza, sem efeito no gate  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `tools/coverage/thresholds.yaml:9-15`

**📋 Descrição**

A nota BE-F0-008 lista tools/**, internal/testprog/** e internal/archtest. O arquivo acrescenta internal/cpulive/**, conclive/**, iolive/** (0% de cobertura, helpers de teste ao vivo com build tag) e analysis/analysistest (95,3%, pacote publico de apoio a testes).

**💥 Impacto**

Sem efeito pratico: sem esses quatro o total e 99,3% (com eles 99,4%) e o pacote raiz sozinho tem 100%. Mas a lista de exclusao cresce sem registro de RFC/ADR.

**🔁 Como reproduzir**

Calcular a cobertura de coverage.out filtrando so os tres pacotes da nota.

**✅ Exemplo de correção**

```
Remover as quatro entradas, ou registrar a justificativa em PRJ-08 §2 / nota da tarefa.
```

**🧪 Testes de regressão**

Teste do check.sh com a lista reduzida.

**🔎 Validação**

Medicao em coverage.out (-covermode=atomic).

---

### [B2] Erro de report.Message descartado em silencio no aviso goroutineleak_empty  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `gopherscope.go:129-133`

**📋 Descrição**

if msg, err := report.Message(...); err == nil descarta a falha; se a chave sumir do catalogo o aviso desaparece sem sinal. O logger configurado nao e usado em nenhum ponto.

**💥 Impacto**

Hoje a chave existe nas duas linguas, entao nao dispara. WithLogger (RFC-0001 §5 R5) e aceito mas nao tem efeito ate o registro por sessao (RFC-0012 §8).

**🔁 Como reproduzir**

Remover goroutineleak_empty do catalogo.

**✅ Exemplo de correção**

```
Registrar em s.cfg.logger.Warn quando err != nil.
```

**🧪 Testes de regressão**

Teste do catalogo que exige a chave nas duas linguas.

**🔎 Validação**

Leitura do codigo.

---

### [B3] Fusao io x conc descarta a evidencia do conc.goroutine_leak  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `fusion.go:13-30 · RFC-0003 §5 R9`

**📋 Descrição**

R9 manda fundir 'somando evidencias'; a fusao io x conc remove o leak inteiro. A decisao esta registrada em RFC-0003 §10.1 (d) e o criterio e Location identico (inclui Line).

**💥 Impacto**

Perde-se a evidencia de crescimento de goroutines; duas linhas diferentes da mesma funcao nao fundem.

**🔁 Como reproduzir**

Dois achados no mesmo Function com Line diferente: ambos ficam.

**✅ Exemplo de correção**

```
Anexar a evidencia do leak ao io.* (decisao do owner).
```

**🧪 Testes de regressão**

TestFuse* ja cobrem o caso exato.

**🔎 Validação**

Leitura do codigo e do RFC.

---


## ❌ Descartados (falsos-positivos)

### [D1] Regressao de tempo do make integration nesta branch

- **Área:** `detector/mem`

**Motivo:** detector/mem leva 23,3-25,8 s tanto na develop (23,9 e 24,0 s) quanto na branch (24,9 e 23,4 s); nenhum arquivo de detector/ mudou. Preexistente, mas a 6 s do timeout de 30 s.

---

### [D2] Dependencia nova no modulo raiz

- **Área:** `go.mod`

**Motivo:** go.mod/go.sum do raiz sem diff; go mod tidy e verify limpos; examples/library tem go.mod proprio com replace.

---


---

## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** Revisado: PR #32, branch `feat/BE-F1-015`, tarefa BE-F1-015, base `develop`. O CI remoto foi ignorado (decisão do owner). M1 e M2 foram corrigidos na própria branch; B1 a B3 ficam como ressalvas.

| Comando | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check` | todos com saída 0; lint `0 issues.`; acervo `OK: 58/58 arquivos de tarefa conferidos`; `cobertura 99.4% (limiar 98%)` |
| `make integration` | saída 0, 3m38s; `detector/conc` 20,2 s, `detector/mem` 25,8 s, `internal/archtest` 16,4 s |
| `bash tools/checktree.sh`, `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify` | `ok`; sem saída; sem saída; `all modules verified` |
| `(cd examples/library && go run .)` | `cpu.busy_loop main.go:23` |

- Cobertura do pacote raiz por conta própria: 100% das declarações. Total sem nenhuma exclusão: 83,4%; só com as três exclusões da nota BE-F0-008: 99,3%.
- Tempo de `detector/mem`: 23,9 e 24,0 s na `develop`; 24,9 e 23,4 s nesta branch (`go test -tags=integration -race -count=1`). Não é regressão desta branch (nenhum arquivo de `detector/` mudou); já estava a cerca de 6 s do timeout de 30 s e pode oscilar acima dele em máquina mais lenta.
- Registros em `§10.1` de RFC-0001, RFC-0003 e RFC-0015: uma linha acrescentada em cada, datada de 2026-11-27, sem edição de corpo. Esta revisão acrescentou uma linha em RFC-0003 §10.1 sobre a prova negativa de R7.
- Nenhuma dependência nova no módulo raiz (`go.mod` e `go.sum` sem diff); `examples/library` tem `go.mod` próprio com `replace`.
- Godoc em inglês e cabeçalho de arquivo presentes (`make doc-check` verde).
- Sem conferência: Go 1.26.5 (toolchain ausente, já declarado no RFC-0003 §10.1), o rótulo `gopherscope=1` isolado, e a regra do "valor padrão" do `top_flat` (a branch a marca como atalho com conferência do owner aberta).
