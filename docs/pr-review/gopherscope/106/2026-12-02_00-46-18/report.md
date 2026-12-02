# Code Review — PR #106

**PR:** [docs: exceção HTTP de tests/live/pkg/stack no AGENTS.md e decisões de 2026-11-29 em api-stability](https://github.com/fsvxavier/gopherscope/pull/106)
**Merge:** `docs/agents-api-stability` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 00:46:18

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] "helpers de disparo" nomeados como WithTrigger e Trigger sem que a fonte os nomeie  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência de fonte (foco do pedido)
- **Área:** `docs/api-stability.md:104 · docs/api-stability.pt-BR.md:104 · docs/api-stability.es-ES.md:104`

**📋 Descrição**

A linha de status de BE-F4-008 diz apenas "Event.Parent, ActorFrom/WithActor e helpers de disparo ficam dentro". Não há nome de símbolo para os helpers. Os docs afirmavam, como fato com fonte, que são `WithTrigger` e o tipo `Trigger`. Em api/gopherscope.txt esses dois existem no pacote raiz (WithTrigger(t Trigger) Option, linha 34; type Trigger struct, linha 86), e a leitura é plausível, mas é inferência do implementador: o pacote report também tem um `Trigger` (string, com TriggerAuto/CLI/Manual) e Event.Trigger é campo.

**💥 Impacto**

Promessa de compatibilidade (semver) atribuída ao owner com nomes que ele não escreveu. Efeito prático nulo hoje, porque nenhum desses símbolos está na tabela da seção 6 e a seção 2 já os cobre; o risco é de rastreabilidade (ADR-0015).

**🔁 Como reproduzir**

grep -n 'disparo' Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md (linha 5) e comparar com o parágrafo final de cada docs/api-stability*.md.

**✅ Exemplo de correção**

```
Corrigido nesta rodada nos três idiomas: 'os "helpers de disparo" (a fonte não os nomeia; no pacote raiz, api/gopherscope.txt traz WithTrigger e o tipo Trigger)'.
```

**🧪 Testes de regressão**

Não há teste para texto de doc; a revisão confere fonte a fonte. make acervo-check segue verde.

**🔎 Validação**

Leitura de BE-F4-008 linha 5 e de api/gopherscope.txt linhas 34, 49, 86, 474, 647-651, 857. Corrigido por este revisor.

---

### [B2] AGENTS.md: "único HTTP externo" convive agora com a exceção de tests/live/pkg/stack  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** conferência de coerência do AGENTS.md
- **Área:** `AGENTS.md:64`

**📋 Descrição**

A frase seguinte à exceção mantém "o único HTTP externo é o do gopherscope collect". O stack faz HTTP só em testes, para backends locais subidos pelo teste, então não contradiz de fato, mas a leitura literal pode confundir. A exceção também não cita que r6 isenta examples/ (archtest_test.go:469), o que já era assim antes do PR.

**💥 Impacto**

Ambiguidade de leitura; nenhuma regra quebrada.

**🔁 Como reproduzir**

Ler AGENTS.md:64 inteiro.

**✅ Exemplo de correção**

```
Opcional: trocar "o único HTTP externo" por "o único HTTP externo da biblioteca e do CLI". Não aplicado: decisão de redação do owner.
```

**🧪 Testes de regressão**

Não se aplica.

**🔎 Validação**

Leitura de AGENTS.md:64 e de internal/archtest/archtest_test.go:450-492.

---


## ❌ Descartados (falsos-positivos)

### [D1] Divergência de data 2026-11-25 x 2026-11-29 (licença e módulo)

- **Área:** `docs/api-stability*.md:5-9`

**Motivo:** Não é erro. Fato: RFC-0001 §10.1 (linha 130) registra em 2026-11-25 o owner confirmando o caminho do módulo e a Apache-2.0 já presente no LICENSE; BE-F4-008 (status, linha 5) registra em 2026-11-29 a confirmação do owner de promessa, Apache-2.0 e caminho no fechamento da API. São dois eventos distintos. O texto do PR diz 2026-11-29 como estado e cita 2026-11-25 como registro no RFC, o que confere. Ressalva do acervo: a lacuna 3 de BE-F4-008 (linha 28) ainda fala em lacuna aberta, texto anterior à confirmação; o RFC-0001 linha 119 a marca resolvida em 2026-11-25. Não é defeito do PR.

---

### [D2] Fonte da exceção em AGENTS.md:64

- **Área:** `AGENTS.md:64`

**Motivo:** Confere: RFC-0017 §10.1 linha 347 (2026-12-01) registra o wrapper tests/live/pkg/stack/ como único HTTP dos testes ao vivo dos dashboards (BE-F5-008); checkHTTPClient (internal/archtest/archtest_test.go:450-492) emite r6 e isenta tests/live/pkg/stack/. Mudança mínima e correta.

---

### [D3] Paridade e naturalidade nos três idiomas

- **Área:** `docs/api-stability*.md`

**Motivo:** Os três blocos (fontes no cabeçalho, fonte da seção 6, itens dentro da promessa) têm o mesmo conteúdo, nomes e datas. pt-BR e es-ES naturais; "helpers" mantido em es-ES como anglicismo técnico usual, aceitável.

---


---

## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** B1 foi corrigido nesta rodada (commit na branch); B2 fica para decisão do owner.

- PR 106, branch `docs/agents-api-stability`, tarefa de apoio: BE-F4-008 (decisões de 2026-11-29) e BE-F5-008 (exceção HTTP).
- `make acervo-check`: verde (65 IDs, 74 tarefas, 74/74 arquivos de tarefa). `make doc-check`: `ok`.
- `go test -count=1 -race -timeout 30s ./internal/archtest/ ./tools/apicheck/...`: ok (19,5 s e 5,3 s).
- Documentação do código (§7): sem `.go` alterado; não se aplica.
- Fontes conferidas: RFC-0001 §10.1, RFC-0017 §10.1 (linha 347), BE-F4-008 (status, linhas 5, 24, 28), `api/gopherscope.txt`, `internal/archtest/archtest_test.go:450-492`.
- Sem conferência: se a intenção do owner por "helpers de disparo" são mesmo `WithTrigger` e `Trigger` (a fonte não diz); `make lint` e a suíte completa não foram rodados (só docs mudaram).
