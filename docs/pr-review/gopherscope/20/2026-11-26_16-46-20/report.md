# Code Review — PR #20

**PR:** [BE-F1-010: analisador do dump de goroutines](https://github.com/fsvxavier/gopherscope/pull/20)
**Merge:** `feat/BE-F1-010` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 16:46:20

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (1)

### [M1] R3 depende de WaitMinutes, que fica 0 sem ciclo de GC: o RFC não tem regra para 'sem minutos' diferente de 'espera curta'  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão (achado do implementador) + RFC-0006 §5 R3
- **Área:** `analysis/goroutinedump.go:38-42 · analysis/goroutinedump.go:140-147 · Arch/RFC/RFC-0006-detectores-de-concorrencia.md:58`

**📋 Descrição**

Confirmado na fonte do Go 1.27.4: runtime/mgcmark.go:271-274 grava gp.waitsince só quando o marcador de GC varre a pilha da goroutine, e runtime/traceback.go:1296-1298,1324-1326 só imprime ', N minutes' quando waitfor >= 1. Um processo sem GC durante a espera (ou com espera menor que 1 min) mostra a goroutine presa sem minutos. O parser devolve WaitMinutes=0 nos dois casos, indistinguíveis. R3 exige 'há pelo menos stuck_min_minutes' (padrão 1).

**💥 Impacto**

Um deadlock real em processo com pouca alocação pode não disparar conc.deadlock (falso negativo) quando o detector comparar WaitMinutes >= 1. O §10.1 registra o fato, mas R3 não diz o que fazer.

**🔁 Como reproduzir**

Dump com 'goroutine 5 [sync.Mutex.Lock]:' e sem minutos: WaitMinutes = 0.

**✅ Exemplo de correção**

```
Opções de desenho (decisão do owner/RFC): (a) R3 trata 'sem minutos' como desconhecido e usa o par de retratos (a goroutine presa nos dois dumps, com o mesmo ID, no mesmo estado) como prova de espera; (b) a coleta força runtime.GC antes do dump em sessão; (c) aceitar o falso negativo e rebaixar a confiança. Em qualquer caso, registrar a regra em RFC-0006 §5 R3 / §10.1 antes de BE-F1-011+.
```

**🧪 Testes de regressão**

Caso do detector R3 com dump sem minutos e dois retratos com o mesmo ID.

**🔎 Validação**

Leitura da fonte do runtime (linhas citadas) e do RFC. Não é defeito do parser desta tarefa; é furo de regra a tratar na tarefa do detector.

---

## 🔵 Baixo (3)

### [B1] Sufixos '(scan)' e '(leaked)' ficam no State e fazem IsSyncWait falhar  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Leitura de traceback.go:1306-1313 + sondagem
- **Área:** `analysis/goroutinedump.go:140-147`

**📋 Descrição**

goroutineheader imprime ' (leaked)' e ' (scan)' logo após o estado, antes da vírgula. Sondagem: '[chan receive (scan), 2 minutes]' dá State='chan receive (scan)', e IsSyncWait devolve false. O RFC §10.1 documenta o cabeçalho com esses sufixos, mas o parser não os normaliza.

**💥 Impacto**

Raro (scan ocorre durante GC; leaked só com o perfil goroutineleak), mas uma goroutine presa pode ser ignorada pelo R3.

**🔁 Como reproduzir**

ParseGoroutineDump('goroutine 4 [chan receive (scan), 2 minutes]:') e IsSyncWait(State).

**✅ Exemplo de correção**

```
Opção: guardar o sufixo em campo próprio (ou comparar com strings.TrimSuffix de ' (scan)' e ' (leaked)' em IsSyncWait). É decisão de desenho, pois '(durable)' faz parte do nome do motivo.
```

**🧪 Testes de regressão**

Linha de TestHeaderLine e de TestIsSyncWait com '(scan)'.

**🔎 Validação**

Leitura da fonte e sondagem executada.

---

### [B2] IsSyncWait inclui 'semacquire', que não está na lista de R3 do RFC  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Comparação código x RFC
- **Área:** `analysis/goroutinedump.go:38-42 · RFC-0006:58`

**📋 Descrição**

O comentário diz 'closed list of RFC-0006 §5 R3', mas R3 lista sete estados e o código tem nove (acrescenta semacquire e sync.RWMutex.RLock explícito, este coberto por 'sync.RWMutex.*').

**💥 Impacto**

Divergência pequena entre ADR > RFC > código; semacquire cobre o mutex interno do runtime e pode aumentar falsos positivos.

**🔁 Como reproduzir**

Comparar o mapa com o texto de R3.

**✅ Exemplo de correção**

```
Remover semacquire ou registrar a inclusão em RFC-0006 §10.1.
```

**🧪 Testes de regressão**

TestIsSyncWait espelhando a lista do RFC.

**🔎 Validação**

Leitura.

---

### [B3] Arquivo com espaço no nome descarta o frame (contado em Unparsed)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Sondagem
- **Área:** `analysis/goroutinedump.go:195-205`

**📋 Descrição**

parseLocation corta no primeiro espaço; '/a b/c.go:1' vira '/a' sem ':' e o par é contado em Unparsed (2). Não vaza dado. É o atalho já documentado no godoc de ParseGoroutineDump.

**💥 Impacto**

Frame perdido, mas visível em Unparsed.

**🔁 Como reproduzir**

'goroutine 5 [x]:\nmain.x()\n\t/a b/c.go:1'.

**✅ Exemplo de correção**

```
Cortar no último ' +0x' ou ' fp=' em vez do primeiro espaço.
```

**🧪 Testes de regressão**

Caso em TestMalformed.

**🔎 Validação**

Sondagem executada; atalho documentado.

---


## ❌ Descartados (falsos-positivos)

### [D1] Argumentos vazam em Function/CreatedBy/File

- **Área:** `analysis/goroutinedump.go:150-165`

**Motivo:** Refutado: sondagem e o novo TestNameForms cobrem receptor com chaves, genéricos [...], func1.2, tipos com espaço e created by; nenhum 0x/{ nos campos, e File nunca tem diretório.

---

### [D2] Minutos lidos como segundos

- **Área:** `analysis/goroutinedump.go:140-147`

**Motivo:** Refutado: traceback.go imprime (nanotime-waitsince)/60e9 e o parser guarda o número; TestWaitMinutes cobre.

---

### [D3] Regressão em analysis/bundle.go

- **Área:** `analysis/bundle.go:85-95`

**Motivo:** Refutado: Load só lê o Text de KindGoroutine, escolhe o retrato mais novo e atribui com as Options da sessão; parse(x) segue igual; suíte completa e cobertura 100% de analysis verdes. Observação: o PR descreve 'Dump() refaz a atribuição', mas o código atribui no Load (equivalente).

---


---

## Veredito

**Aprovado com ressalvas.** Nenhum defeito do analisador. M1 é furo de regra do RFC-0006 R3 (decidir antes do detector); B1 a B3 são baixos.

## Verificações (worktree feat/BE-F1-010, Go 1.27.4)

- `make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?` -> `0 issues.`, `OK: 59 IDs...`, `OK: 57/57 arquivos de tarefa conferidos`, `EXIT=0` (cobertura total 93,9%, limiar 0%).
- `go test -race -timeout 60s -run '^$' -fuzz FuzzParseGoroutineDump -fuzztime 30s ./analysis` -> `PASS`, 30 s, sem falha. Observação: com `-race` o contador de execuções ficou parado (0/sec) por trechos; sem `-race` o fuzz rodou a ~22 mil exec/s, e a entrada patológica de 1 MiB leva menos de 200 ms. Sem corpus novo commitado.
- `go vet ./...` EXIT=0; `gofmt -l .` vazio; `go mod tidy && go mod verify` -> `all modules verified`, sem diff.
- Cobertura `./analysis/...`: analysis 100,0%; analysistest 94,7%.
- Fonte conferida: `runtime/mgcmark.go:271-274` (`waitsince`), `runtime/traceback.go:1296-1326` (cabeçalho, minutos só se >= 1), `:843-860` (`created by`).

## QA

Commit `BE-F1-010: teste de formas de nome (genéricos, closures) e caminho absoluto (revisão do PR #20)`: `TestNameForms` (genéricos, receptor `(*T[...])`, `func1.2`, tipo com espaço, `created by`, sem diretório em `File`). Documentação em inglês conferida (AGENTS §7).

## Sem conferência

Dumps gravados não regravados (`make record` não faz parte do programa-cobaia); Go 1.26.5 não instalado, só a fonte 1.27.4 foi lida (a tabela de 1.26 consta apenas no §10.1 do RFC); comportamento de `(leaked)` não observado em execução real.
