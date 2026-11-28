# Code Review — PR #62

**PR:** [BE-F2-012: exemplos de worker e gRPC e READMEs para júnior](https://github.com/fsvxavier/gopherscope/pull/62)
**Merge:** `feat/BE-F2-012` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 00:03:48

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Caminho sem token (loopback) da porta de diagnóstico não tem teste  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: ADR-0011 / TestForbiddenWithoutToken
- **Área:** `examples/worker/example_test.go:57-79 · examples/grpc/example_test.go:111-137`

**📋 Descrição**

TestForbiddenWithoutToken só exercita newDiag/newService com token ("s3cret"): sem cabeçalho 403, com cabeçalho 200. O ramo sem token do authorizer (só 127.0.0.1 passa; outro endereço recebe 403), que o README descreve, não tem teste.

**💥 Impacto**

Uma regressão no ramo de loopback (por exemplo aceitar qualquer origem sem token) deixaria a porta aberta por padrão (ADR-0011) sem que o teste falhe. O código atual está correto (host != "127.0.0.1" recusa).

**🔁 Como reproduzir**

Trocar o ramo sem token de authorizer() por return nil: todos os testes dos dois exemplos continuam verdes.

**✅ Exemplo de correção**

```
Chamar authorizer("") com *http.Request{RemoteAddr: "10.0.0.5:1234"} (espera erro) e RemoteAddr "127.0.0.1:1234" (espera nil).
```

**🧪 Testes de regressão**

TestAuthorizerLoopback com os dois endereços, nos dois exemplos.

**🔎 Validação**

Leitura de main.go (worker 121-135, grpc 88-103) e dos testes; o ramo não é coberto por nenhum teste.

---

### [B2] Margem estreita do timeout de 30 s nos testes dos exemplos worker e grpc  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: testes estáveis, -count=5
- **Área:** `examples/worker/example_test.go:108 · examples/grpc/example_test.go:139`

**📋 Descrição**

TestReadmeCommands roda sessões de 2 s e vários comandos do README; o pacote leva 19 a 24 s sob -race (medido em 10 execuções: worker 20,8 a 24,0 s; grpc 19,0 a 20,6 s). Com -count=5 o binário estoura os 30 s por soma, não por defeito.

**💥 Impacto**

Em CI mais lento o pacote pode passar de 30 s e falhar de forma intermitente. Fora do CI atual (make examples verde, 35 pacotes).

**🔁 Como reproduzir**

go test -race -timeout 30s -count=5 em examples/worker: panic de timeout aos 30 s; com -count=1 passa.

**✅ Exemplo de correção**

```
Reduzir o número de sessões de 2 s no README (reaproveitar uma) ou registrar a medição na entrega; o padrão dos demais exemplos (echov4 20,8 s) é parecido.
```

**🧪 Testes de regressão**

Rodar o pacote 5 vezes com -count=1 e acompanhar o tempo.

**🔎 Validação**

Tempos medidos acima; o mesmo perfil já existe nos exemplos anteriores, então fica como ressalva, não como bloqueio.

---


## ❌ Descartados (falsos-positivos)

### [D1] Integração em helper (newDiag/newService) e não em main()

- **Área:** `examples/worker/main.go:127-145 · examples/grpc/main.go:106-126`

**Motivo:** O helper está no próprio main.go, com comentários Step 1..3 que o README cita; é o mesmo padrão do nethttp (newService, linhas 55-72). ADR-0024 item 6 pede integração visível em main.go, sem helper escondido em outro arquivo ou pacote: atendido.

---

### [D2] healthy e analyze-offline fora de Integrate in 3 steps

- **Área:** `tools/examples/layout_test.go:30-34`

**Motivo:** RFC-0016 §10.1 (ADR-0024) lista os exemplos de integração como frameworks, library, worker e grpc; healthy e analyze-offline não integram serviço, e os problem-* só ganham Read the report. Coerente.

---


## Complemento do revisor (AGENTS.md §5)

**Revisado:** PR #62, branch `feat/BE-F2-012`, commit `6ec927b`, tarefa BE-F2-012. Skills: `.claude/skills/anti-hallucination/SKILL.md`, `.claude/skills/pr-review/SKILL.md`.

**Veredito: aprovado com ressalvas** (B1 e B2, ambas Baixo, não bloqueiam).

**Verificações (todas com exit 0):**
- `GOFLAGS=-count=1 make examples`: 35 pacotes ok, incluindo worker (23,5 s) e grpc (20,6 s).
- `go test -race -timeout 30s -count=1` em worker e em grpc, 5 vezes cada: 5/5 ok. Com `-count=5` o binário passa de 30 s por soma (B2).
- `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check`: verdes; cobertura 99,3% (limiar 98%).
- `go list -deps ./... | grep -c grpc` na raiz: 0. `go mod tidy && git diff --exit-code go.mod go.sum`: sem diferença. `google.golang.org/grpc v1.85.0` só em `examples/grpc/go.mod`; `go vet`, `gofmt -l` e `go mod verify` limpos nos dois módulos.
- Prova negativa: sem `## Read the report` no README do worker, `TestReadmeSections/worker` falha com `section "## Read the report" missing or out of order (R2)`.
- `output*/`: sem `/home/`, `/mnt/`, hostname nem binário versionado; `.gitignore` (`/examples/*/*`) cobre os binários.

**Conferências do foco:**
- README `## Read the report` bate com `output/report.json`: worker, `cpu.regex_compile` em `main.compileRule`, `main.go:51`, share 0,7233 e limiar 0,02; grpc, `main.compileService`, `main.go:55`, share 0,1208 e limiar 0,02; `output-fixed/` com 0 findings nos dois. As linhas 51 e 55 do código são as chamadas `regexp.MustCompile`.
- 403 sem token e 200 com token: `TestForbiddenWithoutToken` verde nos dois. O README descreve o comportamento sem token como "só 127.0.0.1", igual ao authorizer (ADR-0011); esse ramo não tem teste (B1).
- Encerramento: worker espera os workers por `wait()` depois de cancelar o contexto, e grpc usa `Shutdown` e `GracefulStop` (`Stop` no record), com os clientes fechados antes; nenhum vazamento visto.
- godoc e cabeçalho (§7): `make doc-check` ok; todo identificador tem comentário.
