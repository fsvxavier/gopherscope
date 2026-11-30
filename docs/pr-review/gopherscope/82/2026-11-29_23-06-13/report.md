# Code Review — PR #82

**PR:** [docs: ADR-0026, RFC-0017 e fase F5 (dashboards Grafana)](https://github.com/fsvxavier/gopherscope/pull/82)
**Merge:** `docs/F5-dashboards` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 23:06:13

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 10 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] BE-F5-010 não cobre a variação de CPU por sessão entre rodadas  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** rodada 2 (reviewer)
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-010.md:37 (Aceite) · Arch/Plano/Backend/next_steps/F5.md (bloco BE-F5-010, Critérios de aceite) · docs/overhead.md:171`

**📋 Descrição**

A tarefa só tem como aceite o Δ p99 e a causa do p99. A BE-F4-008 registrou em docs/overhead.md §7.1 um valor atípico de CPU por sessão (uso-trace 2 719 ms na r1 contra 262 e 269 ms na r2 e r3; uso-cpu de 64 a 1 593 ms) sem causa encontrada, e a mediana de CPU é a leitura adotada. Cinco novas rodadas de uso-trace são a oportunidade de medir isso, e a tarefa não pede.

**💥 Impacto**

A v1.0.0 sai com a dispersão de CPU por sessão sem explicação nem registro de que as novas rodadas a mediram.

**🔁 Como reproduzir**

Ler o Aceite de BE-F5-010 e comparar com docs/overhead.md §7.1 (parágrafo 'Outlier in CPU per session').

**✅ Exemplo de correção**

```
Aceite: acrescentar '; CPU por sessão de uso-trace e de uso-cpu registrada por rodada nas cinco rodadas, com mínimo e máximo, e o valor atípico da BE-F4-008 com a causa confirmada por perfil ou declarada sem causa conhecida'. Passo 4: registrar a CPU por sessão de cada rodada.
```

**🧪 Testes de regressão**

Verificação manual: os cinco JSON uso-trace-r<n> trazem a CPU por sessão; o texto de PRJ-09 §2 cita mínimo e máximo.

**🔎 Validação**

Corrigido nesta rodada, no mesmo commit do relatório, nos dois lugares (arquivo da tarefa e bloco de next_steps/F5.md). check_tarefas.py segue verde.

---

## 🔵 Baixo (2)

### [B1] BE-F5-011 Passo 3 com contagem velha da fila (68 tarefas, 121,5 pd) e git add sem PRD.md  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** rodada 2 (reviewer)
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-011.md:30`

**📋 Descrição**

O Passo 3 manda gravar nos README e no PRD.md a contagem '68 tarefas, 121,5 pd', mas a fila agora tem 71 tarefas e 127 pd (next_steps.md:22, roadmap.md:31). O comando git add do mesmo passo não inclui PRD.md, que está em Arquivos.

**💥 Impacto**

O agente da BE-F5-011 copiaria um número errado para a documentação pública, e o PRD.md ficaria fora do commit.

**🔁 Como reproduzir**

grep -n '68 tarefas' Arch/Plano/Backend/Tarefas/F5/BE-F5-011.md; soma de next_steps.md = 71 tarefas, 127 pd (conferida por script).

**✅ Exemplo de correção**

```
Trocar por '(71 tarefas, 127 pd)' e 'git add CHANGELOG.md README*.md PRD.md docs internal'.
```

**🧪 Testes de regressão**

TestChangelogHasV1WithF5 e conferência de contagem na entrega da BE-F5-011.

**🔎 Validação**

Corrigido nesta rodada. Soma por script sobre next_steps.md: 71 / 127,0.

---

### [B2] README.md:7 (vindo do PR #81) diz que a v1.0.0 espera só o owner, o que contradiz o plano da F5  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** rodada 2 (reviewer)
- **Área:** `README.md:7 · README.md:140 · PRD.md:124 · PRD.md:126`

**📋 Descrição**

Os README e o PRD vindos de develop ainda dizem 'F4 Maturity (v1.0.0)', 'Phases F0 to F4 are complete' e '60 tarefas, 110 pd'. O texto é do PR #81, fora do diff deste PR, e a BE-F5-011 Passo 3 já manda atualizar linha de fases e contagem.

**💥 Impacto**

Documento público desatualizado até a BE-F5-011; sem efeito sobre o acervo.

**🔁 Como reproduzir**

Ler README.md:7 e :140.

**✅ Exemplo de correção**

```
Nada neste PR; a BE-F5-011 cobre. Opcional: o Passo 3 citar também o aviso de status de README.md:7.
```

**🧪 Testes de regressão**

TestNoTODOInPublicDocs e conferência manual na BE-F5-011.

**🔎 Validação**

Registrado, não corrigido: fora do escopo do PR (a F5 nunca teve a v1.0.0 como entrega até este PR).

---


## ❌ Descartados (falsos-positivos)

### [R1-A1] Rodada 1 A1 resolvido

- **Área:** `RFC-0014 R14 regra 1`

**Motivo:** Constante do pacote e parâmetro resolvido pelas chamadas; contagem 58 usos (52 literais, 5 constantes, 1 parâmetro) conferida por grep em detector/**; BE-F5-002 testa as três formas e a recusa.

---

### [R1-A2] Rodada 1 A2 resolvido

- **Área:** `RFC-0014 R14 regra 5 · RFC-0017 M3/T14`

**Motivo:** Série threshold só para par com chave Threshold: no literal (delay de mutex.go:116 não tem a chave); M3, T14 e BE-F5-007/008 alinhados.

---

### [R1-A3] Rodada 1 A3 resolvido

- **Área:** `RFC-0014 R14 regra 2`

**Motivo:** Primeiro problema na ordem de RFC-0003 §5 R9 (severidade, confiança, valor); direção do limiar registrada como lacuna em §10 com dono; BE-F5-002 tem TestEvidenceFirstInReport e prova negativa.

---

### [R1-M1] Rodada 1 M1 resolvido

- **Área:** `RFC-0017 M3`

**Motivo:** Razão em none com quatro casas, citando DER-01 §1; BE-F5-007 proíbe percentunit.

---

### [R1-M2] Rodada 1 M2 resolvido

- **Área:** `RFC-0017 R9 · RFC-0006 §10.1`

**Motivo:** Deadlock em select com ctx.Done() (R3 conta select); exceção removida de R9 e de BE-F5-005; nota de stuck_min_minutes=0 em RFC-0006 §10.1 (linha 149).

---

### [R1-M3] Rodada 1 M3 resolvido

- **Área:** `Tarefas/F4/BE-F4-008.md`

**Motivo:** Merge 9a33900 conferido: sem marcadores de conflito, todos os passos [x], status Concluída do #81 preservado, título e Passo 7/8 da F5 (congelar, sem tag), Aceite sem tag. Nada perdido.

---

### [R1-B1] Rodada 1 B1

- **Área:** `Plano/README §8`

**Motivo:** Sem ação pedida na rodada 1; renumeração segue registrada em RFC-0017 §10.1.

---

### [R1-B2] Rodada 1 B2 resolvido na parte do PR

- **Área:** `Arch/Plano/README.md:30 · PRJ-03`

**Motivo:** F4 Maturidade em Plano/README e PRJ-03; README/PRD de develop viram o item B2 desta rodada.

---

### [R1-B3] Rodada 1 B3 resolvido

- **Área:** `RFC-0014 T13/T14 · RFC-0017`

**Motivo:** Testes citados com prefixo do RFC nas tarefas 002, 007, 008, 009; nota de prefixo em RFC-0014 e RFC-0017; PRJ-03 F5 com rastreio.

---

### [R2-OK] BE-F5-010 e BE-F5-011 no modelo de AGENTS §4

- **Área:** `Tarefas/F5/BE-F5-010.md · next_steps/F5.md`

**Motivo:** Bloco com Depende de, Marco, Referências, Objetivo, Arquivos, Especificação, Critérios de aceite verificáveis, Testes, Fora de escopo e Estimativa; 010 depende de 009 e 011 de 010 (só para trás); MS-04 em 011; roadmap, ADR-0026, RFC-0017 e totais (71 tarefas, 127 pd) coerentes.

---

