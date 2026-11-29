# Code Review — PR #72

**PR:** [BE-F4-001: comparação entre duas sessões](https://github.com/fsvxavier/gopherscope/pull/72)
**Merge:** `feat/BE-F4-001` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 02:40:44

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

### [M1] Upload de 8 MiB de problemas mínimos amplifica memória e resposta (DoS autenticado)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: fronteira de confiança do POST /compare
- **Área:** `httpapi/routes.go:compareUpload · report/compare.go:Compare · render/html/compare.go:previousValue`

**📋 Descrição**

O limite de 8 MiB e a validação de enums não limitam a quantidade de problemas. Cerca de 36 mil problemas mínimos cabem em 8 MiB; todos viram Resolved (copiados) e linhas da página.

**💥 Impacto**

Medido: um POST de 8,3 MB alocou 688 MB, levou 1,1 s e devolveu página de 12,8 MB. Requisições concorrentes multiplicam. Atrás do authorizer, mas o operador autorizado não deveria derrubar o processo hospedeiro.

**🔁 Como reproduzir**

Enviar relatório válido com ~36 mil findings {code,severity,confidence,attribution,location,profile} distintos e profile cpu; a cabeça tem perfil cpu.

**✅ Exemplo de correção**

```
maxCompareFindings = 2000; len(base.Findings)+len(base.Suppressed) > maxCompareFindings -> 400 invalid_compare. Registrado em RFC-0009 §10.1 (6).
```

**🧪 Testes de regressão**

TestUploadTooManyFindings (limite aceito, limite+1 recusado). Mutação (teto elevado) faz o teste falhar.

**🔎 Validação**

Corrigido no commit da revisão; medição feita com teste temporário removido.

---

## 🔵 Baixo (3)

### [B1] RFC-0010 §10.1 (5) diz que a página traduz o nome do perfil, mas a lista mostra o Kind cru  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: textos nos 3 idiomas
- **Área:** `render/html/compare.go:compareData · templates/summary.tmpl`

**📋 Descrição**

MissingProfiles vai para a página como string(k) em <code>. O texto do RFC promete tradução. O valor vem do campo livre Finding.Profile da referência enviada (escapado, sem risco de XSS, mas sem tamanho máximo).

**💥 Impacto**

Divergência entre registro e código; cosmético.

**🔁 Como reproduzir**

Comparar com referência cujo perfil a cabeça não coletou; ler o aviso.

**✅ Exemplo de correção**

```
Ajustar o RFC para dizer que o nome do perfil é mostrado como identificador, ou traduzir com T(lang, "profile."+kind) para kinds válidos.
```

**🧪 Testes de regressão**

Asserção da página com perfil ausente.

**🔎 Validação**

Leitura de compare.go e do template; não corrigido (decisão do owner).

---

### [B2] Limiar report.compare_tolerance é declarado em render/html com prefixo report.; domínio não está no RFC  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: ADR-0013
- **Área:** `render/html/compare.go:24 · Arch/RFC/RFC-0010 §10.1 (3)(4)`

**📋 Descrição**

É configurável (DeclareThreshold, domínio [0,1], lido de head.Thresholds, padrão 0,10) e o ciclo report<->detector está justificado no RFC. Os limiares do html usam prefixo html.; este usa report.. O domínio [0,1] não é citado no RFC.

**💥 Impacto**

Nome que não diz onde mora; nada quebra.

**🔁 Como reproduzir**

Ler a lista de DeclareThreshold.

**✅ Exemplo de correção**

```
Citar o domínio no RFC-0010 §10.1; manter o nome por vir do RFC §5 R8 e da tarefa.
```

**🧪 Testes de regressão**

TestCompareTolerance já cobre o valor lido do relatório.

**🔎 Validação**

grep de DeclareThreshold; leitura do RFC.

---

### [B3] Passo 7 (ver falhar) e cobertura de httpapi abaixo de 98% ficaram a cargo da revisão  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Processo
- **Área:** `httpapi (96,8%) · Tarefas/F4/BE-F4-001.md Passo 7`

**📋 Descrição**

httpapi estava em 96,8% (compareWith, compareUpload, reportPage sem ramos de 404/409/erro de leitura). Sem teste de duplicatas na cabeça nem de não persistência.

**💥 Impacto**

Gate de 98% por pacote não atendido na entrega.

**🔁 Como reproduzir**

go test -cover ./httpapi/

**✅ Exemplo de correção**

```
Testes adicionados.
```

**🧪 Testes de regressão**

TestCompareReferenceWithoutReport, TestUploadSessionStates, TestUploadReadError, TestUploadDoesNotChangeState, TestReportPageUnknownSession, TestDuplicatesInHead.

**🔎 Validação**

httpapi 98,1%; raiz 98,6%.

---


## ❌ Descartados (falsos-positivos)

### [D1] Renomear report.Compare (tipo) para report.Mark sem Deprecated

- **Área:** `report/finding.go`

**Motivo:** Alias é impossível: func Compare e type Compare colidem no mesmo pacote. Nenhum uso externo (grep em todos os módulos). Registrado em RFC-0010 §10.1 (1); a tag JSON compare de DER-02 §3 não mudou, então DER-02 não precisa de nota.

---

### [D2] invalid_compare fora de RFC-0009 §6

- **Área:** `RFC-0009 §6/§10.1`

**Motivo:** Há precedente (§10.1, 2026-11-27 acrescenta method_not_allowed). §10.1 (3)(4) registra 400 e 413; coerente.

---

### [D3] XSS, reflexo e CSRF no POST /compare

- **Área:** `httpapi/routes.go`

**Motivo:** MaxBytesReader antes de ReadAll; Decode valida enums; textos só por html/template (TestUploadEscaped); mensagens de erro fixas (TestUploadReadError); authorize e checkOrigin envolvem o mux (TestUploadNeedsAuthAndOrigin 403); sem escrita no Store (TestUploadDoesNotChangeState).

---

