# Code Review — PR #70

**PR:** [BE-F3-008: CLI gopherscope analyze](https://github.com/fsvxavier/gopherscope/pull/70)
**Merge:** `feat/BE-F3-008` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort low) · **Data:** 2026-11-29 00:01:12

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **3**.

---

## 🟠 Alto (1)

### [A1] Relatorio do CLI trazia instance = hostname da maquina do CLI (CORRIGIDO no commit 88efc01)  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** privacidade PRJ-07/ADR-0011
- **Área:** `cmd/gopherscope/analyze.go:124 · gopherscope.go:399`

**📋 Descrição**

Scope.Analyze usa sessionOf, que preenche Session.Instance com 'hostname pid N' da maquina que roda o CLI. Na analise offline o dado e errado e vaza o host.

**💥 Impacto**

JSON e HTML compartilhados pos-incidente expoem o nome da maquina do analista.

**🔁 Como reproduzir**

gopherscope analyze --format json arquivo.pprof | grep instance

**✅ Exemplo de correção**

```
rep.Session.Instance = "" logo apos Analyze, junto de Trigger=cli.
```

**🧪 Testes de regressão**

TestNoHostInReport: JSON e HTML sem os.Hostname(), home e cwd; instance vazio. Prova negativa feita (falha sem a correcao).

**🔎 Validação**

Repro empirico: HTML continha o hostname antes da correcao; verde depois.

---

## 🔵 Baixo (2)

### [B1] Demais campos de Session descrevem a maquina do CLI (go_version, gomaxprocs, num_cpu, uptime_ns)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** privacidade/correcao
- **Área:** `gopherscope.go:398-412`

**📋 Descrição**

Valores nao identificadores mas enganosos na analise offline; nao corrigidos (fora de Arquivos: e de escopo).

**💥 Impacto**

Informacao enganosa, sem vazamento de identidade.

**🔁 Como reproduzir**

analyze --format json e ler session.

**✅ Exemplo de correção**

```
Zerar no CLI ou tratar em RFC-0013 §10.1; decisao do owner.
```

**🧪 Testes de regressão**

Teste de session do CLI com os campos vazios, se decidido.

**🔎 Validação**

Leitura de sessionOf.

---

### [B2] TestExitCodes aceita 0 ou 3 para --fail-on critical  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** QA
- **Área:** `cmd/gopherscope/analyze_test.go:~243`

**📋 Descrição**

A tarefa pede 0 (e high=>3). Assercao frouxa. Verificado manualmente: hotpath high=3, critical=0.

**💥 Impacto**

Regressao de severidade nao seria detectada.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Exigir c == 0.
```

**🧪 Testes de regressão**

Apertar a assercao.

**🔎 Validação**

Execucao do binario: high=3, crit=0.

---



## Verificação e veredito (AGENTS.md §5)

- Revisado: PR #70, branch feat/BE-F3-008, tarefa BE-F3-008. Correção aplicada em 88efc01 (sem push).
- `make build test lint archtest doc-check acervo-check coverage-check tidy-check`: rc=0; cobertura raiz 98.6%, módulo cmd/gopherscope 98.5%.
- `analyze --fail-on high` sobre hotpath: 3; `--fail-on critical`: 0; `go list -m all | grep -cE 'gopdf|maroto'` na raiz: 0.
- analysis (TimeNanos): TakenAt explícito prevalece (TestExplicitTakenAtPrevails) e TimeNanos zero mantém a ordem de entrada; sem regressão no modo embutido.
- Linha de comando/cwd: TestNoCommandLineInReport; paths só nome-base. RFC-0003/0013 §10.1 registrados.
- Documentação godoc do código (§7): conferida nos arquivos novos, sem pendência.
- **Veredito: aprovado com ressalvas** (A1 corrigido; B1 e B2 registrados).
