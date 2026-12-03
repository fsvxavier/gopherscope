# Code Review — PR #91

**PR:** [BE-F5-004: examples/otel envia OTLP](https://github.com/fsvxavier/gopherscope/pull/91)
**Merge:** `feat/BE-F5-004` → `develop` _(branch requisitada → base)_
**Agente:** `reviewer` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-30 20:53:26

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] Shutdown dos provedores sem prazo e exportação síncrona com retry de 1 min: -otlp com endpoint mudo trava por mais de 2 min  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão: provedores não encerrados / endpoint inacessível
- **Área:** `examples/otel/main.go:49-70 · examples/otel/main.go:150`

**📋 Descrição**

tel.shutdown(context.Background()) não tem prazo, os exportadores OTLP usam o retry padrão (até 1 min por lote) e o tracer usa WithSyncer, então cada span que termina dentro da sessão exporta na hora e bloqueia pelo retry. Porta fechada (127.0.0.1:1) sai em 2,1 s com exit 1; endpoint que não responde (10.255.255.1:4318) não saiu em 120 s (morto por timeout, exit 124, 15 min de CPU dos spinners).

**💥 Impacto**

Quem roda ./otel -otlp contra um coletor fora do ar (firewall, host errado) fica com o processo preso por minutos, com os spinners queimando CPU.

**🔁 Como reproduzir**

go build -o otel . && time ./otel -otlp 10.255.255.1:4318 (antes do commit de correção)

**✅ Exemplo de correção**

```
exportTimeout = 500ms com WithTimeout e WithRetry(RetryConfig{}) nos três exportadores; context.WithTimeout(5s) no shutdown. Aplicado no commit desta revisão: endpoint mudo sai em 5,1 s (exit 1), porta fechada em 2,1 s (exit 1).
```

**🧪 Testes de regressão**

TestOTLPUnreachable (casos refused e silent, prazo 10 s). Vermelho antes da correção (estourou os 30 s do go test), verde depois.

**🔎 Validação**

Medido com binário real e com o teste: refused 2,1 s; silent 5,07 s; antes, >120 s.

---

## 🔵 Baixo (2)

### [B1] Falha de exportação descarta o relatório: findings não são impressos e o exit é 1  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão: shutdown
- **Área:** `examples/otel/main.go:150-155 · examples/otel/main.go:172-176`

**📋 Descrição**

Se o shutdown falha e runErr é nil, runScenario devolve nil e o erro; main sai sem imprimir os achados, embora a análise tenha terminado.

**💥 Impacto**

Com coletor fora do ar o usuário perde o resultado da análise, só por causa da telemetria. Comportamento herdado do desenho da tarefa, sem teste que o proíba.

**🔁 Como reproduzir**

./otel -otlp 127.0.0.1:1 -> sem linhas de findings, exit 1

**✅ Exemplo de correção**

```
Em main, registrar o erro de exportação em stderr e ainda imprimir os achados (devolver r e err juntos). Decisão do owner: não alterado aqui.
```

**🧪 Testes de regressão**

Ajustar TestOTLPUnreachable para exigir report não nulo, se o owner decidir.

**🔎 Validação**

Saída medida com -otlp 127.0.0.1:1: stdout vazio, exit 1.

---

### [B2] Suíte do examples/otel com 23,8 s sob -race, perto do limite de 30 s  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** AGENTS.md §2 (-timeout 30s)
- **Área:** `examples/otel/example_test.go:60-100`

**📋 Descrição**

Os testes novos somam cerca de 9 s (TestOTLPMode 2,3 s; TestOTLPUnreachable 7,2 s) sobre o TestReadmeCommands de 11 s, que já existia. Sessões não rodam em paralelo (session already running), então não dá para paralelizar.

**💥 Impacto**

Máquina de CI lenta pode estourar o -timeout 30s e dar falha intermitente.

**🔁 Como reproduzir**

cd examples/otel && go test -race -timeout 30s ./... -count=1 -v

**✅ Exemplo de correção**

```
Reduzir a janela do cenário nos testes de falha, ou unir os casos refused e silent; ou acompanhar no CI.
```

**🧪 Testes de regressão**

Medir de novo no CI.

**🔎 Validação**

23,8 s medidos (18,9 s antes da correção do prazo).

---


## ❌ Descartados (falsos-positivos)

### [D1] Opção sem TLS e assinaturas dos exportadores

- **Área:** `examples/otel/main.go:49-68`

**Motivo:** go doc na versão do go.mod confirma WithEndpoint (host:porta, sem esquema) e WithInsecure nos três pacotes; uso correto.

---

### [D2] go.mod raiz ou integrations/otel alterados

- **Área:** `go.mod`

**Motivo:** git diff origin/develop...HEAD não toca nenhum dos dois; SDK e exportadores só em examples/otel (ADR-0016).

---


---

## Verificação da revisão (BE-F5-004, PR 91, branch feat/BE-F5-004)

**Veredito: aprovado com ressalvas.** M1 foi corrigido nesta rodada (commit na branch, teste vermelho para verde); B1 e B2 ficam para decisão do owner.

Skills: `/anti-hallucination` (primeiro), `.claude/skills/pr-review/SKILL.md`, `.claude/skills/golang-observability-opentelemetry/SKILL.md`. `/code-review` não foi invocado como subagente separado: a leitura do diff foi feita direto pelo revisor.

| Verificação | Resultado |
|---|---|
| `go test -race -timeout 30s ./... -count=1` em examples/otel | ok, 23,8 s (limite 30 s; ver B2) |
| `TestOTLPMode` | prova `/v1/traces`, `/v1/metrics` e `/v1/logs` com corpo e saída padrão vazia |
| `go vet`, `gofmt -l`, `go mod tidy -diff` em examples/otel | limpos |
| `make lint`, `make apicheck`, `make doc-check`, `make acervo-check`, `make tidy-check`, `make examples` | verdes |
| go.mod raiz e integrations/otel | não alterados |
| `go doc` de WithEndpoint, WithInsecure, WithTimeout, WithRetry (3 pacotes, v1.47.0 e v0.23.0) | conferidos |
| output/ | regravado com `make examples-record EXAMPLE=otel`; só mudam trace ids, timestamps e a linha `main.go` (103 antes da correção, 110 depois) |
| README en, pt-BR, es-ES | seção `-otlp` equivalente nos três |

Endpoint que não responde (medido com o binário e com `TestOTLPUnreachable`):

| Caso | Antes da correção | Depois |
|---|---|---|
| Porta fechada (`127.0.0.1:1`) | 2,1 s, exit 1 | 2,1 s, exit 1 |
| Aceita a conexão e não responde (`10.255.255.1:4318`, teste com listener TCP mudo) | mais de 120 s (morto por timeout), teste estoura 30 s | 5,1 s, exit 1 |

Prazo do teste: 10 s, que é a janela de 2 s mais seis exportações de 500 ms (medido 5,1 s) com folga para `-race`. Stack Docker (Loki, Prometheus, Tempo): não executada nesta rodada.
