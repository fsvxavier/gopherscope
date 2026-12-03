# Code Review — PR #40

**PR:** [BE-F2-004: página HTML do relatório e CSP por hash](https://github.com/fsvxavier/gopherscope/pull/40)
**Merge:** `feat/BE-F2-004` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 05:13:25

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **6**.

---

## 🟠 Alto (1)

### [A1] Links de exportação quebram quando BasePath está definido  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Foco: BasePath da rota
- **Área:** `render/html/render.go:exportLinks · httpapi/routes_test.go:TestReportPage`

**📋 Descrição**

exportLinks prefixa o link com BasePath ("debug/gopherscope/report.json"). A página é servida em {BasePath}/sessions/{id}/report, então o link relativo resolve para {BasePath}/sessions/{id}/debug/gopherscope/report.json, que não existe. O link correto, relativo à página, é sempre "report.json" (a rota é GET /sessions/{id}/{file}). TestReportPage e TestHeaderBasePath fixam o comportamento errado (href="gs/report.json").

**💥 Impacto**

Com Config.BasePath (montagem sob prefixo, o caso dos adaptadores, RFC-0009 R3) os quatro links de exportação da página dão 404. Sem BasePath funciona.

**🔁 Como reproduzir**

Config{BasePath:"/debug/gopherscope"}, GET /sessions/{id}/report, resolver o href com url.ResolveReference contra http://x/debug/gopherscope/sessions/ID/report: dá .../sessions/ID/debug/gopherscope/report.json (verificado em teste descartável).

**✅ Exemplo de correção**

```
exportLinks devolve sempre "report."+ext (BasePath deixa de entrar nos links), ou o link vira absoluto com barra inicial e BasePath; decisão do owner porque o texto da tarefa pede links relativos sem barra inicial. Ajustar TestHeaderBasePath e TestReportPage.
```

**🧪 Testes de regressão**

Teste que resolve cada href do cabeçalho contra a URL da rota com BasePath definido e confere que o caminho resultante é {BasePath}/sessions/{id}/report.{ext}.

**🔎 Validação**

Reprodução empírica com httptest e net/url; leitura de render.go e RFC-0009 R3.

---

## 🟡 Médio (2)

### [M1] Idioma só vem do Scope; ?lang= e Accept-Language não são lidos  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Critérios da tarefa (Interfaces)
- **Área:** `httpapi/routes.go:reportPage`

**📋 Descrição**

A tarefa pede que a rota use o idioma de ?lang= ou de Accept-Language. A implementação usa só a.cfg.Lang. A divergência está registrada em RFC-0009 §10.1, mas o RFC não justifica o descarte do pedido da tarefa.

**💥 Impacto**

Quem abre a página não escolhe o idioma; RFC-0010 R6 fica atendida só por configuração.

**🔁 Como reproduzir**

GET /sessions/{id}/report?lang=en-US com Config.Lang vazio: resposta em pt-BR.

**✅ Exemplo de correção**

```
Em reportPage: lang := r.URL.Query().Get("lang"); se vazio, ler Accept-Language; se vazio, a.cfg.Lang. Render já cai em pt-BR para valor desconhecido.
```

**🧪 Testes de regressão**

TestReportPage com ?lang=en-US e com Accept-Language: en-US; lang inválido cai em pt-BR.

**🔎 Validação**

Leitura de routes.go e do bloco da tarefa.

---

### [M2] Links de exportação fixos: csv, docx e pdf aparecem mesmo sem exportador  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** TestHeader da tarefa
- **Área:** `render/html/render.go:exportLinks`

**📋 Descrição**

A tarefa diz que o link de exportador não registrado não aparece. A página lista sempre json, csv, docx e pdf. A lacuna está registrada em RFC-0010 §10.1 (não há registro de exportadores ainda), mas o httpapi já tem Config.Exporters.

**💥 Impacto**

Links que dão 404 quando só json está disponível.

**🔁 Como reproduzir**

Config sem Exporters: a página mostra CSV, DOCX e PDF.

**✅ Exemplo de correção**

```
Options ganha Formats []string, preenchido por httpapi a partir de Config.Exporters; json sempre presente.
```

**🧪 Testes de regressão**

TestHeader com Formats = json apenas: só um link.

**🔎 Validação**

Leitura de exportLinks e de httpapi/handler.go (Exporters).

---

## 🔵 Baixo (3)

### [B1] T7 sem parser HTML; golang.org/x/net/html ausente  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Passo 1 da tarefa, RFC-0010 §9 T7
- **Área:** `render/html/render_test.go:TestValidHTML`

**📋 Descrição**

A tarefa e T7 pedem parser golang.org/x/net/html em teste. O PR conta tags e registra a lacuna em §10.1. TestNoExternalResource usa regex em vez de parser. AGENTS §3 lista só duas dependências do módulo raiz, então há conflito entre tarefa e PRJ-05 §3 que pede decisão do owner.

**💥 Impacto**

Validação estrutural mais fraca; regex pode perder um atributo exótico.

**🔁 Como reproduzir**

Leitura do teste.

**✅ Exemplo de correção**

```
Decidir por ADR se x/net/html entra como dependência só de teste; senão, corrigir T7 no RFC.
```

**🧪 Testes de regressão**

Troca para parser quando decidido.

**🔎 Validação**

Leitura de RFC-0010 §9 e AGENTS §3.

---

### [B2] Rota de relatório: 500 de renderização sem teste; img-src data: sem uso  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: 500 e CSP
- **Área:** `httpapi/routes.go:reportPage · httpapi/handler.go:contentSecurityPolicy`

**📋 Descrição**

O ramo 500 de html.Render não é exercido (Render só falha por erro de template em tempo de execução). A página não usa imagem nem data: (style.css sem url()), então img-src data: não é necessário para ela; permanece da CSP anterior e vale para as demais respostas.

**💥 Impacto**

Superfície de CSP um pouco maior que o necessário; ramo de erro sem prova.

**🔁 Como reproduzir**

grep de url( e data: em render/html/assets: nenhum.

**✅ Exemplo de correção**

```
Remover img-src data: quando nenhuma página precisar; extrair a renderização para uma função substituível para testar o 500.
```

**🧪 Testes de regressão**

Teste do 500 com render injetado.

**🔎 Validação**

Leitura.

---

### [B3] Detalhes de página: guia sem link, nota de evidência não exibida, aria-label em span  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Acessibilidade e TestCard
- **Área:** `render/html/templates/finding.tmpl`

**📋 Descrição**

O guia aparece como <code> sem href (registrado em §10.1); Evidence.Note não é mostrada; o selo de severidade usa aria-label em <span> sem papel, que leitores de tela costumam ignorar (o texto visível já existe, então não há perda).

**💥 Impacto**

Pequeno.

**🔁 Como reproduzir**

Leitura do modelo.

**✅ Exemplo de correção**

```
Remover o aria-label redundante ou usar role="img"; exibir Note quando houver.
```

**🧪 Testes de regressão**

TestSeverityHasText ajustado.

**🔎 Validação**

Leitura.

---


## ❌ Descartados (falsos-positivos)

### [D1] CSP por hash pode não bater com o bloco servido

- **Área:** `render/html/assets.go`

**Motivo:** Refutado: o sha256 do conteúdo entre <script> e </script> e entre <style> e </style> da página servida pela rota foi recalculado em teste (TestReportPageInjectionAndDigest, novo) e bate com o cabeçalho, inclusive com Finding hostil.

---

### [D2] template.HTML/JS/CSS com dado do perfil

- **Área:** `render/html`

**Motivo:** Refutado: só assets.go usa template.CSS e template.JS, com o conteúdo embutido; TestNoUnsafeTypes cobre o resto.

---

### [D3] Injeção por campos além de função e arquivo

- **Área:** `render/html/templates`

**Motivo:** Refutado: o teste novo TestEscapeEverywhere planta marcação, quebra de atributo e javascript: em todos os campos de texto e na severidade; nada vira tag ou atributo e o script continua único.

---


## Complemento (AGENTS.md §5)

- **Revisado:** PR #40, branch `feat/BE-F2-004` (base `develop`), commit `ca1cb71`, tarefa BE-F2-004.
- **Veredito:** **aprovado com ressalvas**. A ressalva que precisa de decisão antes do merge é A1 (links de exportação com BasePath). M1 e M2 podem ser tratados ou registrados.
- **Verificações (todas com saída verde):** `make build test lint archtest doc-check acervo-check coverage-check integration` (cobertura total 99,4%, limiar 98%); `go test -race -timeout 30s -cover ./render/html/ ./httpapi/ ./report/` = 98,6% / 99,4% / 99,7%; `bash tools/checktree.sh` ok; `go vet`, `gofmt -l .` vazios; `go mod tidy && go mod verify` ok.
- **Segurança:** CSP sem `unsafe-inline`; sha256 do script e do estilo servidos pela rota recalculado e igual ao cabeçalho; nenhum recurso externo; `template.CSS` e `template.JS` só em `assets.go`; injeção plantada em todos os campos de texto sem efeito.
- **Testes acrescentados pela revisão (commit `8f0eafa`):** `TestEscapeEverywhere` (render/html) e `TestReportPageInjectionAndDigest` (httpapi).
- **Documentação do código:** godoc em inglês, com cabeçalho de arquivo; API nova de `report` (`FormatValue`, `FormatBytes`, `FormatDuration`, `FormatPercent`, `FormatCount`) documentada com exemplo.
- **Arquivos fora de `Arquivos:`:** `httpapi/*`, `gopherscope.go`, `report/format*.go`, `gopherscope_panic_test.go`, RFC-0009 e RFC-0010 §10.1; registrados em §10.1 (furo do acervo: a tarefa não listava `httpapi`).
- **Sem conferência:** renderização em navegador real (CSP aplicada pelo browser, contraste AA); prova negativa da troca por `template.HTML` (a mutação feita à mão não compilou e foi descartada).
