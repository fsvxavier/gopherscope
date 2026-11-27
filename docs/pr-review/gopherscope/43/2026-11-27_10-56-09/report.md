# Code Review — PR #43

**PR:** [BE-F1-018: oito exemplos problem-* de concorrência e I/O (rodada 2)](https://github.com/fsvxavier/gopherscope/pull/43)
**Merge:** `feat/BE-F1-018` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort low) · **Data:** 2026-11-27 10:56:09

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **1**.

---

## 🔵 Baixo (1)

### [N1] M2 (spinner por núcleo em examples/library) não tinha registro em RFC (corrigido na revisão)  ·  🔵 Baixo · P3

- **Estado:** Corrigido na revisão
- **Origem:** Ponto aberto do orquestrador / AGENTS.md §3 (RFC muda por §10.1)
- **Área:** `examples/library/main.go:39-46 · Arch/RFC/RFC-0016-exemplos-de-uso.md:212`

**📋 Descrição**

O commit 283e986 muda o cenário do exemplo library (BE-F1-017) de um spinner para um por núcleo, para a soma das amostras de spin ficar acima de busy_core_fraction (0,9, RFC-0004 §5 R6). É ajuste do exemplo, sem mudança de regra, limiar ou biblioteca. Mesmo assim o exemplo pertence a RFC-0016, cujas decisões e divergências dos exemplos ficam em §10.1, e o item não constava.

**💥 Impacto**

Quem lê RFC-0016 §10.1 não encontra por que library lança N goroutines nem que a sensibilidade de R6 à carga do host ficou sem tarefa. Sem efeito em execução.

**🔁 Como reproduzir**

grep -n 'spinner' Arch/RFC/RFC-0016-exemplos-de-uso.md antes do commit da revisão: sem ocorrência.

**✅ Exemplo de correção**

```
Item 6 acrescentado em RFC-0016 §10.1 (BE-F1-018, rodada 2): motivo, valor 0,9 de R6, nota de que o valor da fração pode passar de 1 e de que o RFC-0004 não muda.
```

**🧪 Testes de regressão**

python3 Arch/_tools/check_ids.py Arch e check_tarefas.py verdes depois da edição. Para o comportamento: 5 rodadas isoladas de examples/library, todas ok.

**🔎 Validação**

Resposta ao ponto aberto: RFC-0004 não precisa de revisão (nenhuma regra mudou); RFC-0016 §10.1 precisa de uma linha, e ela entrou neste commit de revisão.

---


## ❌ Descartados (falsos-positivos)

### [D1] tracex integration estoura 30 s em uma rodada de make integration

- **Área:** `tracex/summary_integration_test.go:139`

**Motivo:** Fora do diff (tracex não é tocado pela PR). Reexecutado duas vezes isolado: ok em 17,4 s e 19,5 s. Teste perto do limite de 30 s, sensível à carga; registrar como débito, não conta contra a PR.

---

### [D2] Processo filho do deadlock (os.Args[0] -test.run) frágil

- **Área:** `examples/problem-conc-deadlock/example_test.go:42-60`

**Motivo:** Padrão usual de teste de re-execução; o filho sai com as goroutines presas ao fim do teste, sem vazamento. Passa com -count=2 -shuffle=on e com -race.

---

### [D3] M3 (mutex) ainda aberto

- **Área:** `Arch/RFC/RFC-0006-detectores-de-concorrencia.md`

**Motivo:** A rodada 1 já dizia que a hipótese não foi medida; b4d86c3 a registra em RFC-0006 §10.1 como hipótese para tarefa de biblioteca. Tratado como pediu o Plano: registrado, não corrigido.

---


## Veredito (rodada 2): aprovado

Todos os achados da rodada 1 foram tratados ou registrados. O único item novo (N1) é baixo e foi corrigido nesta revisão.

| Achado da rodada 1 | Commit | Resultado |
|---|---|---|
| M1 thread-creation | a5c4527 | Corrigido: `readers = max(200, 25*GOMAXPROCS)`; passa com GOMAXPROCS 4, 32 e 64 |
| B1 deadlock | f0ea6e6 | Corrigido: defeito em processo filho; passa com `-count=2 -shuffle=on`; desvio do Foco registrado em RFC-0016 §10.1 item 5 |
| B2 README goroutine-leak | ea58207 | Corrigido |
| B3 n-plus-one | 98fcc32 | Corrigido: `commands.txt` e `output-fixed/report.json` trazem `cpu.busy_loop main.process main.go:93` |
| M2 library | 283e986 | Corrigido: 5 de 5 rodadas isoladas ok; registro em RFC-0016 §10.1 item 6 (N1, este commit) |
| M3 mutex | b4d86c3 | Registrado como hipótese em RFC-0006 §10.1; tarefa de biblioteca |

## Verificações (rodada 2, Go 1.27.4)

- `make build test lint archtest doc-check acervo-check coverage-check`: ok; cobertura 99,4% (limiar 98%).
- `make examples`: exit 0.
- `go test -race -timeout 30s -count=1` em cada `examples/problem-conc-*`, `problem-io-*` e `library`: ok.
- `make integration`: todos ok exceto `tracex` (estouro de 30 s, fora do diff); `tracex` isolado, com a tag `integration`, passou duas vezes (17,4 s e 19,5 s). Ver D1.
- Validadores do acervo (`check_ids`, `check_order`, `check_tarefas`): verdes.

## Não conferido

Go 1.26.5 não reexecutado nesta rodada; GOMAXPROCS maior que 64 e hosts com carga alta além do uso normal não testados.
