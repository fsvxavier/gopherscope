# Code Review — PR #55

**PR:** [BE-F2-013: idioma es-ES](https://github.com/fsvxavier/gopherscope/pull/55)
**Merge:** `feat/BE-F2-013` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 16:40:28

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **4**.

---

## 🔵 Baixo (4)

### [B1] Novo exportado report.Langs sem registro no RFC-0015 §10.1  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** API pública / RFC
- **Área:** `report/catalog.go:43 · Arch/RFC/RFC-0015-texto-humanizado-dos-problemas.md:177`

**📋 Descrição**

report.Langs() virou a fonte única da lista de idiomas (resolveLang, html.Langs, WithLang). Tem godoc, mas a entrada de §10.1 do RFC-0015 não citava o novo símbolo exportado.

**💥 Impacto**

Quem lê só o RFC não sabe que a lista de idiomas tem uma fonte única nem onde acrescentar um quarto idioma (ADR-0025, gatilho a).

**🔁 Como reproduzir**

grep -n Langs Arch/RFC/RFC-0015*.md antes da correção: nenhum resultado.

**✅ Exemplo de correção**

```
Acrescentar à entrada de 2026-11-27 de §10.1: a lista é report.Langs(), lida por resolveLang, html.Langs() e WithLang. (Aplicado nesta rodada.)
```

**🧪 Testes de regressão**

TestLangs (report) e TestCatalogsEqual (render/html) já travam a igualdade das listas.

**🔎 Validação**

Leitura de report/catalog.go:36-43, render/html/render.go:53, options.go:62. Corrigido no commit da rodada 1.

---

### [B2] Espanhol: 'colecta', 'tablas de arriba' e artigo faltando  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Leitura integral dos catálogos
- **Área:** `report/catalog/es-ES.json:173 · render/html/i18n/es-ES.json:101 · report/catalog/es-ES.json:38`

**📋 Descrição**

messages.warmup usava 'colecta' (em espanhol, coleta de doações), enquanto o resto usa 'recolección/recolectar'. limits.reduced traduzia 'tabelas de topo' como 'tablas de arriba' (perde o sentido de 'principais'). O título de conc.mutex_contention/runtime_lock dizia 'en lock interno' sem artigo.

**💥 Impacto**

Termo inconsistente e frase menos natural no texto voltado ao usuário; sem efeito funcional.

**🔁 Como reproduzir**

grep -n 'colecta\|tablas de arriba' report/catalog/es-ES.json render/html/i18n/es-ES.json

**✅ Exemplo de correção**

```
'recolección se descartó'; 'las tablas principales se recortaron'; 'en un lock interno'. (Aplicado; 3 goldens es-ES de runtime_lock regerados.)
```

**🧪 Testes de regressão**

TestCatalogGolden e TestSubtypeGolden cobrem o título; as mensagens são conferidas por TestMessages (chaves e placeholders).

**🔎 Validação**

Leitura dos 107 textos do catálogo e das 115 chaves da página lado a lado com pt-BR; testes verdes após a correção.

---

### [B3] Testes de detector e da raiz com lista fixa pt-BR/en-US  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: completude nos três idiomas
- **Área:** `gopherscope_catalog_test.go:24 · warnings_test.go:19 · detector/conc/chanblock_test.go:160, leak_test.go:353, mutex_test.go:213 · detector/ioint/render_test.go:37 · detector/mem/leak_test.go:369`

**📋 Descrição**

Sete testes percorriam só dois idiomas; es-ES ficava sem prova de texto por detector, e as listas de palavras de crescimento (PRJ-04 §6 regra 2) não tinham termos em espanhol.

**💥 Impacto**

Um texto es-ES de retrato único com verbo de crescimento passaria sem aviso; códigos de detector sem texto es-ES só seriam notados pelo teste de catálogo.

**🔁 Como reproduzir**

Trocar 'revise' por 'crece' no es-ES de mem.leak/retainers: nenhum teste de detector reprovava.

**✅ Exemplo de correção**

```
Trocar []string{"pt-BR","en-US"} por report.Langs() (só testes) e acrescentar 'crec', 'de más', 'sube', 'subió' às listas growthWords. (Aplicado.)
```

**🧪 Testes de regressão**

Os próprios testes alterados, agora nos três idiomas; passam.

**🔎 Validação**

go test -race -timeout 30s ./detector/... . verde; troca é só de testes, sem código de produção.

---

### [B4] Milhar com quatro dígitos em es-ES ('1.234') e tabela R3 sem coluna es-ES  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** ADR-0025 §3 / RFC-0015 R3
- **Área:** `report/format.go:36-40,225-235 · Arch/RFC/RFC-0015-texto-humanizado-dos-problemas.md:120-130`

**📋 Descrição**

O ADR-0025 §3 manda vírgula decimal e ponto de milhar, como pt-BR, e a implementação cumpre (12345 -> '12.345', 1,7 núcleos). Em ortografia da RAE, números de quatro dígitos costumam ir sem separador ('1234'); o ADR escolheu agrupar sempre. A tabela de R3 só tem colunas pt-BR e en-US; a regra es-ES está só em §10.1.

**💥 Impacto**

Divergência estilística mínima; não é defeito frente ao ADR. Plural 'núcleos' após 1 (inclusive 1,7) está correto em espanhol e coberto por TestFormatSpanish.

**🔁 Como reproduzir**

es.count(1234) = '1.234'.

**✅ Exemplo de correção**

```
Nenhuma mudança de código; se o owner quiser a regra da RAE, novo ADR. Opcional: coluna es-ES na tabela de R3 na revisão linguística pré-v1.0.0.
```

**🧪 Testes de regressão**

TestFormatSpanish já fixa 12.345 e -12.345; acrescentar 1234 se a decisão for registrada.

**🔎 Validação**

ADR-0025 §3; leitura de group() em report/format.go.

---


## ❌ Descartados (falsos-positivos)

### [D1] es-ES não aparece em RFC-0009 §10.1

- **Área:** `Arch/RFC/RFC-0009`

**Motivo:** RFC-0009 §10.1 define que ?lang= vale se o valor está em html.Langs(); a lista é dinâmica, então es-ES entra sem nova revisão. Teste de rota cobre.

---

### [D2] Goldens pt-BR/en-US alterados

- **Área:** `report/testdata, render/html/testdata`

**Motivo:** git diff --name-status develop...HEAD mostra só A (es-ES) e M em código/teste/tarefa; nenhum golden pt-BR ou en-US modificado.

---


---

## Veredito: aprovado com ressalvas (rodada 1)

Tarefa BE-F2-013, branch `feat/BE-F2-013`, base `develop`. Todos os achados são Baixos e foram corrigidos ou registrados nesta rodada; a ressalva é a revisão linguística por nativo antes da v1.0.0 (ADR-0025, consequências).

**Conferências**
- Fonte única: `report.Langs()` lida por `resolveLang`, `html.Langs()` e `WithLang`; godoc presente; registrada em RFC-0015 §10.1 (B1).
- Chaves e placeholders: es-ES tem as mesmas 107 chaves do catálogo e 115 da página que pt-BR (comparação programática); `TestCatalogsEqual`, `TestMessages`, `TestLength` (título ≤ 80) rodam nos três idiomas.
- Espanhol: 107 textos e 115 rótulos lidos por inteiro ao lado de pt-BR; sentido de `why` e `fix` preservado; nomes técnicos intactos; sem nome real de cliente. Corrigidos: "colecta", "tablas de arriba", "en lock interno" (B2).
- Números: `esLocale` com vírgula decimal e ponto de milhar conforme ADR-0025 §3; "1,7 núcleos" e "1 núcleo" corretos (B4, latente).
- Goldens: nenhum golden pt-BR/en-US alterado (`git diff --name-status develop...HEAD` só tem A para es-ES); 3 goldens es-ES regerados pelo título corrigido.
- Prova negativa: apagar `findings.empty` de `render/html/i18n/es-ES.json` reprova `TestCatalogsEqual` ("catalog sizes differ: pt-BR 115, es-ES 114"); apagar `cpu.serialization` e `messages.warmup` de `report/catalog/es-ES.json` reprova `TestCatalogsEqual` ("cpu.serialization: missing in es-ES"), `TestMessages`, `TestLength`, `TestCatalogGolden`, `TestDeterministic`. Arquivos restaurados.
- Rota: `?lang=es-ES` relocaliza página e textos (`TestReportLang`, verde).
- Testes com lista fixa trocados por `report.Langs()` (B3).

**Comandos (worktree BE-F2-013):** `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check` verdes (cobertura 99,3%, limiar 98%; rbcheck: 22 códigos, 22 guias); `go test -race -timeout 30s ./report/... ./detector/... ./render/... ./httpapi/... .` verde; `gofmt -l .` vazio.
