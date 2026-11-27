# Code Review — PR #52

**PR:** [BE-F2-008: guias ligados ao catálogo, idioma por ?lang= e exemplos compilados](https://github.com/fsvxavier/gopherscope/pull/52)
**Merge:** `feat/BE-F2-008` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 13:29:38

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **5**.

---

## 🔵 Baixo (5)

### [B1] Nenhum bloco dos guias é compilado de fato: os 12 são trechos só com análise sintática  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão: exemplo de guia que não compila
- **Área:** `tools/rbcheck/main.go:73-80 · tools/rbcheck/main.go:104-117`

**📋 Descrição**

rbcheck compila só bloco ```go que começa com package. Nos 22 guias há 12 blocos go e nenhum tem package, então todos passam só por go/format (sintaxe). Erro de tipo, símbolo inexistente ou import faltando em um exemplo não é pego. O pipeline de compilação é exercido apenas por TestCompileOK/TestCompileFail em testdata.

**💥 Impacto**

O aceite 'todos os exemplos compilam' vale pela convenção da Lacuna da tarefa (compilar só com package; o resto, gofmt -e), mas não prova compilação dos exemplos reais. Um exemplo com API inventada passa no CI.

**🔁 Como reproduzir**

make rbcheck imprime '12 blocos de código'; grep -n '^package ' Arch/Runbooks/Backend/*.md não acha nada.

**✅ Exemplo de correção**

```
Opção futura: envolver o trecho em 'package main' + 'func _() { ... }' com imports inferidos por go/types, ou marcar nos guias os trechos que devem virar programas completos. Fora do escopo desta PR por decisão da Lacuna; registrar como pendência em Arch/Runbooks/README.md §10.
```

**🧪 Testes de regressão**

TestRealRunbooks já cobre a execução; um teste que conte blocos Program>0 nos guias reais tornaria a lacuna visível.

**🔎 Validação**

Leitura do código e make rbcheck (saída: 'rbcheck: ok: 22 códigos, 22 guias, 12 blocos de código').

---

### [B2] Arquivo Arch/Runbooks/Backend/README.md citado na tarefa não existe; convenção registrada em Arch/Runbooks/README.md  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Critérios de aceite / Arquivos da tarefa
- **Área:** `Arch/Runbooks/README.md:101-110 · Makefile:63`

**📋 Descrição**

A tarefa manda alterar Arch/Runbooks/Backend/README.md, que não existe; o README real dos guias é Arch/Runbooks/README.md, onde a convenção (§9.1) foi escrita. O comentário do Makefile cita '§9' em vez de '§9.1'.

**💥 Impacto**

Nenhum funcional. Diferença de arquivo precisa constar na entrega; a escolha é a única coerente com o acervo (o rbcheck ignora README.md em Backend/ justamente porque o diretório só tem guias).

**🔁 Como reproduzir**

ls Arch/Runbooks/Backend/README.md

**✅ Exemplo de correção**

```
Makefile: trocar 'Convenção em Arch/Runbooks/README.md §9' por '§9.1'. Corrigir a tarefa para apontar Arch/Runbooks/README.md na entrega.
```

**🧪 Testes de regressão**

make acervo-check.

**🔎 Validação**

ls Arch/Runbooks mostra README.md e Backend/ (22 guias, sem README).

---

### [B3] Exportações da página relocalizada continuam no idioma do Scope  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** RFC-0010 §5 R6
- **Área:** `httpapi/routes.go:247-259 · httpapi/routes.go:460`

**📋 Descrição**

Só as rotas HTML leem ?lang= (routes.go:96 e 247). A página em ?lang=en-US oferece links de exportação relativos que servem o relatório no idioma do Scope.

**💥 Impacto**

Quem lê a página em inglês e baixa o CSV/JSON recebe pt-BR. Comportamento coerente com 'Lang fica vazio nas exportações' (RFC-0011 na F3), mas passa a ser visível agora; registrado na entrada de §10.1 que acrescentei.

**🔁 Como reproduzir**

GET /sessions/{id}/report?lang=en-US e seguir o link de report.json.

**✅ Exemplo de correção**

```
Decidir na BE-F3 (RFC-0011): propagar ?lang= nos links de exportação ou manter o idioma do Scope e documentar.
```

**🧪 Testes de regressão**

Teste de rota de exportação com ?lang= quando a decisão sair.

**🔎 Validação**

grep de a.lang( em httpapi/*.go: só 2 chamadas, ambas de página.

---

### [B4] Lista de idiomas em três fontes (html.Langs, report.resolveLang, WithLang); es-ES (ADR-0025) toca as três  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** ADR-0025 / BE-F2-013
- **Área:** `render/html/render.go:53 · report/catalog.go:140-145 · options.go:58-65`

**📋 Descrição**

httpapi usa uma fonte só (html.Langs() em routes.go:296), sem lista própria, e isso não piora nada nesta PR. Mas report.resolveLang devolve en-US ou pt-BR e WithLang compara strings literais. Depois de BE-F2-013, ?lang=es-ES passaria em html.Langs() e Localize cairia em pt-BR sem erro: página es-ES com textos pt-BR, se resolveLang e o catálogo não forem tocados.

**💥 Impacto**

Nenhum hoje. A lista do implementador (resolveLang, catalogs(), html.Langs(), WithLang) está correta e completa; nada na PR a dificulta.

**🔁 Como reproduzir**

Após BE-F2-013 incompleta: GET ...report?lang=es-ES.

**✅ Exemplo de correção**

```
Em BE-F2-013, fazer html.Langs() ou um tipo único de report ser a fonte de WithLang e resolveLang; teste que percorra Langs() e exija texto do catálogo em cada um.
```

**🧪 Testes de regressão**

Estender TestReportLang para iterar html.Langs().

**🔎 Validação**

Leitura das três funções; grep dos usos.

---

### [B5] TestEveryEmittedCodeHasText aceita o código se qualquer das quatro unidades renderizar  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão: código emitido sem entrada
- **Área:** `gopherscope_catalog_test.go:27-44 · httpapi/routes_lang_test.go:62-93`

**📋 Descrição**

O teste tenta ratio, nanoseconds, bytes e count e passa no primeiro que renderiza; o comentário declara a limitação e remete aos goldens de report. A presença nos dois idiomas é conferida por Lookup, que é o que o Passo 1 pede. TestReportLang confere status, lang e título, mas não os cabeçalhos (AGENTS.md §7.3); Content-Type e demais cabeçalhos seguem cobertos pelos testes de rota existentes, não por este.

**💥 Impacto**

Baixo: o teste pega entrada ausente, não unidade errada.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Opcional: em TestReportLang acrescentar a asserção de Content-Type text/html; charset=utf-8 nos três casos.
```

**🧪 Testes de regressão**

O próprio TestReportLang.

**🔎 Validação**

Leitura dos dois testes.

---


## ❌ Descartados (falsos-positivos)

### [D1] ?lang= desconhecido deveria devolver erro (Foco de revisão)

- **Área:** `httpapi/routes.go:293-300`

**Motivo:** O Foco está invertido em relação ao Passo 1, RFC-0015 §6 e RFC-0010 §10.1, que mandam cair no idioma do Scope. A autoridade é ADR > RFC > DER > Projeto > Plano: o implementador seguiu o RFC corretamente. Corrigir o texto do Foco na tarefa.

---

### [D2] Exclusão do forbidigo em .golangci.yml é ampla demais

- **Área:** `.golangci.yml:110-113`

**Motivo:** O padrão (^|/)tools/rbcheck/ casa só o diretório da ferramenta e só o linter forbidigo; os demais linters continuam ativos. Escopo estreito, igual ao de cmd/.

---

### [D3] ?lang= relocalizando altera a sessão guardada

- **Área:** `httpapi/routes.go:269-292`

**Motivo:** localized copia o Report (struct, Findings, Suppressed e Warnings clonados); TestReportLang prova que a sessão guardada mantém os textos do Scope. Nenhum nome real de cliente ou serviço nos 12 blocos.

---

