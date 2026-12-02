# Code Review — PR #104

**PR:** [docs: F5 nos documentos da raiz e next steps só em Arch](https://github.com/fsvxavier/gopherscope/pull/104)
**Merge:** `docs/f5-root-docs` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 22:20:44

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🔵 Baixo (4)

### [B1] Grafia 'catalogue' em README.md e CHANGELOG.md, fora do padrão 'catalog' do restante do acervo em inglês  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência de redação (en)
- **Área:** `README.md · CHANGELOG.md`

**📋 Descrição**

As linhas novas usavam 'catalogue'; Architecture.md, PRD.md e o resto do CHANGELOG usam 'catalog'.

**💥 Impacto**

Inconsistência de grafia; sem efeito funcional.

**🔁 Como reproduzir**

grep -n catalogue README.md CHANGELOG.md

**✅ Exemplo de correção**

```
s/catalogue/catalog/ nas duas linhas novas.
```

**🧪 Testes de regressão**

grep -rn catalogue README.md CHANGELOG.md devolve vazio.

**🔎 Validação**

Corrigido pelo revisor nesta rodada (commit na branch do PR); grep vazio depois da correção.

---

### [B2] es-ES mistura 'stack local' e 'pila local' para o mesmo conceito  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência de redação (es-ES)
- **Área:** `PRD.es-ES.md (linha da fase F5 e linha M8)`

**📋 Descrição**

O texto novo usa 'pila local' em todos os arquivos es-ES, mas a linha da F5 do PRD.es-ES.md mantinha 'stack local de observabilidad'.

**💥 Impacto**

Termo inconsistente dentro do mesmo arquivo.

**🔁 Como reproduzir**

grep -n 'stack local\|pila local' PRD.es-ES.md

**✅ Exemplo de correção**

```
Trocar 'stack local de observabilidad' por 'pila local de observabilidad'.
```

**🧪 Testes de regressão**

grep 'stack local' *.es-ES.md devolve vazio.

**🔎 Validação**

Corrigido pelo revisor nesta rodada.

---

### [B3] BE-F5-011 diz 'nada a acrescentar' em next_steps.md sem mencionar a nova seção 'Pendências fora da fila'  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco de revisão do owner
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-011.md:27`

**📋 Descrição**

O Passo 3 passou a dizer 'em next_steps.md, nada a acrescentar', mas next_steps.md agora tem a seção de pendências (dívida técnica, fora da v1, melhorias). Quem executa a tarefa poderia ficar na dúvida se deve revisá-la na release.

**💥 Impacto**

Ambiguidade para o executor; sem efeito no produto.

**🔁 Como reproduzir**

Ler o Passo 3 e a seção 'Pendências fora da fila'.

**✅ Exemplo de correção**

```
Acrescentar: nada a acrescentar (a seção 'Pendências fora da fila' não muda com a release).
```

**🧪 Testes de regressão**

make acervo-check continua verde (check_tarefas confere consistência entre o arquivo de tarefa e next_steps/F5.md).

**🔎 Validação**

Corrigido pelo revisor; make acervo-check verde depois. O bloco de next_steps/F5.md não repete o Passo 3, então não diverge.

---

### [B4] Decisões e lista de gates antes da tag deixaram de existir em documento voltado ao leitor  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** comparação do NEXT_STEPS.pt-BR.md removido com o que ficou
- **Área:** `NEXT_STEPS*.md (removidos) · docs/api-stability*.md §5`

**📋 Descrição**

Os §1 (passos de release), §2 (decisões do owner de 2026-11-29: Event.Parent, ActorFrom/WithActor, auxiliares de disparo e ScopeVersion 1.0.0 dentro da promessa) e §3 (p99 do trace) foram removidos e não migraram para next_steps.md (correto: não são pendências). Os passos de release estão em docs/api-stability §5. As decisões do §2 e a lista de gates (make test lint archtest ... record-check) só sobrevivem em Tarefas/F4/BE-F4-008.md, RFC-0014 e BE-F5-011, não em docs/.

**💥 Impacto**

Quem lê só docs/ não encontra a lista dos gates nem o registro dessas decisões; o owner decidiu remover os arquivos, então é consequência aceita.

**🔁 Como reproduzir**

grep -rn 'Event.Parent' docs/ README.md devolve vazio.

**✅ Exemplo de correção**

```
Opcional: registrar as decisões do §2 em docs/api-stability*.md §1 ou §6, em outra tarefa.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Leitura do NEXT_STEPS.pt-BR.md em origin/develop contra docs/api-stability.md; não corrigido por não ser de redação.

---


## ❌ Descartados (falsos-positivos)

### [D1] Seções movidas para next_steps.md diferem do original

- **Área:** `Arch/Plano/Backend/next_steps.md:134-170`

**Motivo:** Comparado trecho a trecho com NEXT_STEPS.pt-BR.md de origin/develop: dívida técnica, fora da v1 e melhorias são idênticas.

---

### [D2] Contagens 74 tarefas, 133,5 pd, 70 de 74, 10 de 14

- **Área:** `README, PRD, CHANGELOG`

**Motivo:** Conferido: 9+19+13+11+8+14 = 74 tarefas; estimativas de F5 somam 133,5 com as demais fases conforme o cabeçalho; PLANO_STATUS lista BE-F5-001..008, 012 e 013 (10); abertas 009, 010, 014 e 011 conferem com next_steps/F5.md.

---

### [D3] Links quebrados ou NEXT_STEPS vivo

- **Área:** `24 arquivos do diff`

**Motivo:** Script de verificação dos links relativos dos .md alterados: nenhum quebrado. Referências a NEXT_STEPS só em F4.md, F5.md, BE-F4-008.md, BE-F5-011.md, next_steps.md (registros históricos) e docs/pr-review.

---


## Complemento da revisão (AGENTS.md §5)

- **Revisado:** PR 104, branch `docs/f5-root-docs`, tarefa de documentação da raiz (relacionada à BE-F5-011), base `develop`.
- **Veredito: aprovado com ressalvas.** B1 a B3 (redação) foram corrigidos pelo revisor na própria branch; B4 é observação latente, sem correção.
- **Fatos conferidos na fonte:** PLANO_STATUS.md (BE-F5-001 a 008, 012 e 013 concluídas), next_steps/F5.md (14 tarefas; abertas 009, 010, 014 e 011), contagem 74 tarefas, ADR-0026 (aceito, `Arch/ADR/backend/`), RFC-0017 §10.1, `examples/dashboards` (seis dashboards, `compose.yaml`, sem `go.mod`), `examples/otel` (`-otlp`), `examples/otel-demo`, alvo `make live-dashboards`, `docs/opentelemetry*.md`, `docs/api-stability*.md` §5. Nenhuma pendência dada como pronta.
- **Paridade en / pt-BR / es-ES:** mesmo conteúdo nos 4 pares de arquivos e nos 3 de `docs/`; pt-BR e es-ES soam naturais.
- **Links e NEXT_STEPS:** nenhum link relativo quebrado; nenhuma referência viva a NEXT_STEPS fora de histórico.
- **Testes e validadores:** `make acervo-check` verde (74/74 tarefas); `make doc-check` ok; `go test -race -timeout 30s ./internal/archtest/ ./tools/...`: `tools/*` ok; `internal/archtest` falha só em `TestRules` r6 (`tests/live/pkg/stack/client.go`), falha já existente em develop e corrigida pelo #102, não conta contra este PR. Em uma rodada anterior o pacote estourou os 30 s (disco `/mnt/e` do WSL com a suíte rodando junto); na repetição isolada terminou em 14 s.
- **Sem conferência:** conteúdo dos detalhes das tarefas BE-F5-001 a 007 e 012/013 (só os títulos e o status); `ScopeVersion` 1.0.0; nenhum teste manual dos dashboards.
