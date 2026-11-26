# Code Review — PR #10

**PR:** [BE-F0-007: contrato de detector, limiares, símbolos e fusão](https://github.com/fsvxavier/gopherscope/pull/10)
**Merge:** `feat/BE-F0-007` → `feat/BE-F0-006` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 13:33:43

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **6**.

---

## 🟡 Médio (1)

### [M1] Unidade e domínio do limiar não são expostos (sem listagem das declarações)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Sonnet 5.5 (revisão manual do contrato)
- **Área:** `detector/thresholds.go:29-55`

**📋 Descrição**

DeclareThreshold guarda unit e dom em thresholdDecl, mas nenhuma função exportada os devolve; DefaultThresholds só devolve nome e padrão. Report.thresholds (DER-02 §3), o apêndice da página (RFC-0003 §10.1, 2026-11-23) e a ajuda do CLI --thresholds precisam de nome, padrão, unidade e domínio.

**💥 Impacto**

Quem montar o apêndice (BE-F2-005) ou o relatório terá de alterar o contrato depois que os 19 detectores já o usarem, ou duplicar a tabela dos RFCs (número mágico fora do registro, ADR-0013 §4).

**🔁 Como reproduzir**

Declarar um limiar com unidade 'ratio' e tentar ler a unidade por API pública: não há.

**✅ Exemplo de correção**

```
// Info descreve um limiar declarado.
type Info struct{ Name string; Default float64; Unit string; Domain Domain }
// Declared devolve as declarações ordenadas por nome.
func Declared() []Info { ... }
```

**🧪 Testes de regressão**

TestDeclared: declara dois limiares fora de ordem e confere a lista ordenada com padrão, unidade e domínio.

**🔎 Validação**

Leitura de thresholds.go: o campo unit só é escrito (linha 55), nunca lido. Aditivo e barato agora; caro depois.

---

## 🔵 Baixo (5)

### [B1] Nome do limiar não é validado contra o formato <área>.<nome>  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Sonnet 5.5 (revisão manual do contrato)
- **Área:** `detector/thresholds.go:48`

**📋 Descrição**

RFC-0003 §10.1 (2026-11-23) fixa o nome como <área>.<nome>, mas DeclareThreshold aceita qualquer texto, inclusive 'hot_flat_share' sem área (colisão entre áreas, motivo da regra).

**💥 Impacto**

Um detector da F1 pode declarar nome curto e colidir com outro por pânico em init, ou divergir do nome aceito por WithThresholds.

**🔁 Como reproduzir**

DeclareThreshold("hot_share", 0.1, "ratio", Domain{0,1}) não dá pânico.

**✅ Exemplo de correção**

```
if i := strings.IndexByte(name, '.'); i <= 0 || i == len(name)-1 { panic(...) }
```

**🧪 Testes de regressão**

TestDeclarePanics: caso com nome sem ponto.

**🔎 Validação**

Comparação do código com a entrada de nome dos limiares em RFC-0003 §10.1.

---

### [B2] Code() e Needs() chamados fora do recover; b nulo derruba Run  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Sonnet 5.5 (revisão manual do contrato)
- **Área:** `detector/detector.go:55-80`

**📋 Descrição**

Run chama d.Code() no sort e no motivo, e missing() chama d.Needs() e b.View() fora de runOne; pânico nesses pontos (ou b == nil) derruba a sessão, contra RFC-0012 §5 R7. Dentro do pacote isso só ocorre por erro de programação.

**💥 Impacto**

Detector do usuário (BE-F4-002) com Needs() defeituoso derruba a análise inteira.

**🔁 Como reproduzir**

Detector cujo Needs() faz panic passado a Run.

**✅ Exemplo de correção**

```
Mover missing(d, b) para dentro de runOne, sob o mesmo defer/recover.
```

**🧪 Testes de regressão**

TestRunPanic com pânico em Needs().

**🔎 Validação**

Leitura de detector.go; RFC-0012 §5 R7 citado pelo próprio código.

---

### [B3] Erro de contexto devolvido por Detect é classificado como 'error:' e não como 'canceled'  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Sonnet 5.5 (revisão manual do contrato)
- **Área:** `detector/detector.go:68-92`

**📋 Descrição**

Se o contexto é cancelado durante um Detect e ele devolve ctx.Err(), o motivo é 'error: context canceled' e, se foi o último detector, Run devolve err == nil. Nos demais casos a verificação seguinte marca 'canceled'.

**💥 Impacto**

Inconsistência de texto no relatório; sem perda de dado.

**🔁 Como reproduzir**

Último detector devolve context.Canceled após cancelamento.

**✅ Exemplo de correção**

```
Em runOne: if errors.Is(err, ctx.Err()) && ctx.Err() != nil { reason = "canceled: " + ... }, e Run propaga err.
```

**🧪 Testes de regressão**

TestRunCanceled com cancelamento dentro do último Detect.

**🔎 Validação**

Leitura do laço de Run.

---

### [B4] Motivo de perfil ausente ignora Bundle.Skipped()  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Sonnet 5.5 (revisão manual do contrato)
- **Área:** `detector/detector.go:76-77`

**📋 Descrição**

O motivo é sempre 'profile <kind> not collected', mesmo quando b.Skipped() traz a razão real (perfil recusado ou pulado).

**💥 Impacto**

O relatório perde a causa; texto pouco útil para o usuário.

**🔁 Como reproduzir**

Bundle com Skipped[mutex] preenchido e detector que precisa de mutex.

**✅ Exemplo de correção**

```
if why, ok := b.Skipped()[kind]; ok { reason += ": " + why }
```

**🧪 Testes de regressão**

TestRunNotEvaluated com perfil em Skipped.

**🔎 Validação**

analysis/bundle.go:172 expõe Skipped(); detector não o consulta.

---

### [B5] Registros globais sem trava e mensagem de erro em pt-BR no código em inglês  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Sonnet 5.5 (revisão manual do contrato)
- **Área:** `detector/detector.go:28-35 · detector/thresholds.go:19,89-92`

**📋 Descrição**

detectors, thresholdDecls e symbolCatalogs são variáveis globais sem mutex: seguros só se Register/Declare* rodam em init (não está dito no godoc). ErrThreshold e suas mensagens estão em português, enquanto o resto do código e do godoc está em inglês.

**💥 Impacto**

Detector registrado depois do início da sessão corre risco de data race; mistura de idioma nas mensagens.

**🔁 Como reproduzir**

Chamar Register de duas goroutines com -race.

**✅ Exemplo de correção**

```
Documentar 'call from init only' em Register, DeclareThreshold e DeclareSymbols; decidir o idioma das mensagens de erro.
```

**🧪 Testes de regressão**

Nenhum (documentação).

**🔎 Validação**

Leitura do código; Register/Declare* panicam em duplicata, o que torna init() o uso natural.

---


## ❌ Descartados (falsos-positivos)

### [D1] Entradas de 2026-11-26 em RFC-0003 §10.1 ilegítimas

- **Área:** `Arch/RFC/RFC-0003-analise-e-atribuicao.md:136-141`

**Motivo:** Refutado: a revisão está em §10.1, datada, cita a tarefa e o motivo, segue o padrão das entradas BE-F0-004/005 e não altera o corpo nem ADR.

---

### [D2] Pânico em Declare*/Register duplicado inaceitável

- **Área:** `detector/*.go`

**Motivo:** Refutado: é erro de programação detectado em init, sem entrada de usuário; coerente com ADR-0013 §4 e ADR-0004 §1.

---

### [D3] Ordem de Run/Merge depende de map

- **Área:** `detector/merge.go; detector/detector.go`

**Motivo:** Refutado: índice por map só consulta; a saída é sort.SliceStable com desempate total por Code, Function, Line. TestRunDeterministic -count=5 passa com -race.

---


---

## Escopo, verificações e veredito (complemento do revisor)

**Revisado:** PR 10, branch `feat/BE-F0-007` (base `feat/BE-F0-006`), commits `5caaca3`, `4b4eff0`, `caa3f1c`, tarefa BE-F0-007. Fundamentos: ADR-0004, ADR-0013, RFC-0003 §4.1, §5 R6, R9, R10, §10.1.

**Verificações (saída real):**
- `make build test lint archtest doc-check acervo-check coverage-check` → `EXIT=0`; lint `0 issues`; archtest ok (detector não importa collector); doc-check ok; `check_ids` OK; `check_order` OK; `check_tarefas` 57/57.
- `go vet ./...` limpo; `gofmt -l .` vazio; `go mod tidy && go mod verify` sem diff, `all modules verified`; `go 1.26.0`.
- `go test -race -timeout 30s -run TestRunDeterministic -count=5 ./detector/` → ok. Cobertura `./detector/...` 100,0%.

**RFC-0003 §10.1:** as entradas de 2026-11-26 (contrato do detector, cinco pontos) são legítimas: datadas, citam a tarefa, não editam o corpo nem ADR.

**Contrato para a F1 (BE-F1-005, 008, 011):** suficiente e estável. `Bundle.View/Delta/Warmup/Meta().GoVersion` cobrem regime, dois retratos (mem.leak, goroutine_leak) e versão do Go para `Symbols(...).Matcher`. Lacunas aditivas: M1 (expor unidade/domínio dos limiares) e B1 (formato `<área>.<nome>`). Silenciamento fica para BE-F4-002 (`detector/suppress.go`), fora desta tarefa. Pânico em `Register`/`Declare*` duplicado é aceitável (erro de programação em `init`).

**Determinismo:** `Run` ordena por `Code`; `Merge` usa `sort.SliceStable` com desempate total; map só como índice.

**Documentação do código (§7, §7.2):** cabeçalhos de arquivo, godoc de todo exportado, exemplo numérico em `DeclareThreshold` e `before`; sem pendência além de B5.

**Veredito: APROVADO COM RESSALVAS** (M1 recomendado antes da F1; B1 a B5 podem ser tratados depois). Nenhum defeito corrigido neste PR pelo revisor.
