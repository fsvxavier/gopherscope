# Code Review — PR #71

**PR:** [BE-F3-011: v0.3.0 com exportação em todos os formatos pela página](https://github.com/fsvxavier/gopherscope/pull/71)
**Merge:** `feat/BE-F3-011` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 01:35:53

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **6**.

---

## 🟡 Médio (2)

### [M1] E2E não exercitava o exit 3 do CLI (--fail-on)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** QA contra os critérios de aceite
- **Área:** `tools/e2e/cli_test.go`

**📋 Descrição**

O código de saída 3 (RFC-0013 §4), base do exemplo de pipeline em docs/cli.md, só tinha teste unitário (cmd/gopherscope TestExitCodes); nenhum teste ponta a ponta rodava o binário real sobre um perfil real com --fail-on.

**💥 Impacto**

Uma regressão na ligação entre flag, severidade e os.Exit passaria no e2e e quebraria os pipelines que a documentação ensina.

**🔁 Como reproduzir**

Remover o os.Exit(3) do CLI: make e2e continuava verde.

**✅ Exemplo de correção**

```
TestCLIFailOnExitCode: analyze --fail-on info --out <arquivo> sobre o perfil baixado de uma sessão; exige ExitCode()==3 e o arquivo de --out gravado. CORRIGIDO neste PR.
```

**🧪 Testes de regressão**

TestCLIFailOnExitCode (tag e2e).

**🔎 Validação**

Correção aplicada; passa 3 vezes seguidas com -race.

---

### [M2] docs/opentelemetry.md não documenta as opções do otelscope  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: documentação para júnior, opções conferidas com go doc
- **Área:** `docs/opentelemetry.md`

**📋 Descrição**

O guia só mostrava WithTracerProvider, WithMeterProvider e WithLoggerProvider. WithoutTraces, WithoutMetrics, WithoutLogs, WithMinSeverity e WithAllSpans (go doc) não apareciam, nem o comportamento padrão de Observer() com os provedores globais.

**💥 Impacto**

Quem integra não descobre como desligar um sinal nem reduzir o volume de logs sem ler o código.

**🔁 Como reproduzir**

go doc ./integrations/otel (no módulo) lista 8 opções; o guia cobria 3.

**✅ Exemplo de correção**

```
Seção 'Opções' com tabela (opção, vale para, o que faz), copiada do go doc. CORRIGIDO neste PR.
```

**🧪 Testes de regressão**

Sem teste de código; conferência manual com go doc.

**🔎 Validação**

Cada linha da tabela conferida com go doc WithMinSeverity, WithAllSpans, WithoutTraces, WithoutLogs.

---

## 🔵 Baixo (4)

### [B1] checkCSV indexa rows[0] no próprio erro de 'sem linhas'  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** leitura do teste
- **Área:** `tools/e2e/export_test.go (checkCSV)`

**📋 Descrição**

A condição len(rows)==0 || len(rows[0])!=N chamava t.Fatalf com len(rows[0]) nos argumentos; com zero linhas o teste entrava em pânico em vez de reportar.

**💥 Impacto**

Mensagem de falha ruim; só em CSV vazio.

**🔁 Como reproduzir**

Servir CSV só com o BOM.

**✅ Exemplo de correção**

```
Separar o caso len(rows)==0 e usar len(rcsv.Columns) na mensagem. CORRIGIDO.
```

**🧪 Testes de regressão**

Cobertura pelo próprio TestExportAllFrameworks.

**🔎 Validação**

Leitura do código; correção aplicada.

---

### [B2] Carga de startLoad vaza se cpuSession falhar com Fatal  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco: limpeza de processos/portas
- **Área:** `tools/e2e/export_test.go (startLoad) · cli_test.go · TestFlameInPage`

**📋 Descrição**

stop() só era chamado no caminho feliz; um t.Fatal em cpuSession deixava 4 goroutines martelando o servidor até o fim do pacote.

**💥 Impacto**

Falha de um teste contamina o seguinte (CPU ocupada, janelas de 2s).

**🔁 Como reproduzir**

Forçar falha em POST /sessions.

**✅ Exemplo de correção**

```
t.Cleanup(stop) e stop idempotente com sync.Once. CORRIGIDO.
```

**🧪 Testes de regressão**

make e2e 2x verde; nenhum processo bin/examples sobra (pgrep).

**🔎 Validação**

Aplicado e rodado.

---

### [B3] READMEs dos exemplos prendem a linha por sed -n 'Np' (29 arquivos)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco 4 do pedido
- **Área:** `examples/*/README.md (ex.: examples/chi/README.md:58)`

**📋 Descrição**

Toda mudança que desloca main.go (aqui, o import do pdf) obriga a editar o número na prosa e no sed; o <!-- verify expect=... --> pega o desvio, então não é silencioso, mas o conserto é manual e se repete a cada PR.

**💥 Impacto**

Atrito e risco de README desatualizado quando o verify não cobre a prosa ('line 90').

**🔁 Como reproduzir**

Adicionar uma linha de import em qualquer main.go.

**✅ Exemplo de correção**

```
Trocar `sed -n '90p' main.go` por `grep -n 'regexp.MustCompile(slugPattern)' main.go` (mostra o número e a linha, e o júnior compara com location.line). NÃO aplicado: mexe em 29 READMEs e regrava commands.txt de todos, fora do escopo de BE-F3-011 (Arquivos).
```

**🧪 Testes de regressão**

verify expect já existente.

**🔎 Validação**

Leitura de tools/examples e dos READMEs.

---

### [B4] Passo 7 pendente: PLANO_STATUS.md e status do arquivo da tarefa  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Definition of Done
- **Área:** `PLANO_STATUS.md · Arch/Plano/Backend/Tarefas/F3/BE-F3-011.md:3`

**📋 Descrição**

A linha da BE-F3-011 e do marco MS-03 não foram acrescentadas e o status da tarefa segue 'pendente'. O orquestrador marca depois da revisão (AGENTS.md §5); tag fora de escopo por decisão do owner.

**💥 Impacto**

Gate documental incompleto até o orquestrador fechar.

**🔁 Como reproduzir**

grep BE-F3-011 PLANO_STATUS.md

**✅ Exemplo de correção**

```
Acrescentar a linha com o PR e a data; trocar o status.
```

**🧪 Testes de regressão**

make acervo-check.

**🔎 Validação**

Leitura do arquivo.

---


## ❌ Descartados (falsos-positivos)

### [D1] Goldens com diff gigante

- **Área:** `examples/*/output*/report.json`

**Motivo:** Conferido: (code, function) dos findings são idênticos antes e depois em todos os exemplos; o diff é indentação da árvore do relatório, ids, portas e linhas deslocadas pelo import do pdf. Regravação esperada.

---

### [D2] nolint:forbidigo em tools/e2e/pdfref/main.go

- **Área:** `tools/e2e/pdfref/main.go:47`

**Motivo:** Justificado: o helper é um comando cujo contrato é escrever o PDF na saída padrão; golangci-lint --build-tags=e2e: 0 issues.

---

### [D3] Afirmação de desempenho em docs

- **Área:** `docs/export.md, cli.md, opentelemetry.md`

**Motivo:** grep por termos de desempenho: nenhuma ocorrência.

---


## Verificação e veredito (AGENTS.md §5)

- Revisado: PR #71, branch `feat/BE-F3-011`, tarefa BE-F3-011, com 2 commits de correção da revisão (sem push).
- Resultados: `make build test lint archtest doc-check acervo-check tidy-check rbcheck coverage-check examples e2e` verdes; cobertura 98.6% (limiar 98%); `make e2e` rodado 6 vezes (~12 a 15 s), sem falha e sem processo remanescente; loop de módulos (adapters, exporters/pdf, integrations/otel, cmd/gopherscope, examples) com `-race` verde; `go list -m all | grep -cE 'gin|echo|fiber|fasthttp'` = 0 e `grep -cE 'gin-gonic|labstack|gofiber|valyala|gopdf|maroto|opentelemetry'` = 0 na raiz.
- Documentação conferida: cada flag e código de saída de `docs/cli.md` rodado no binário; colunas do CSV contra DER-02 §5 e `render/csv`; nomes OTel contra `integrations/otel/catalog.go` e `metrics.go`; opções contra `go doc`; trace e gravador de voo contra `collector` e `options.go`.
- Gate da F3: quatro formatos por HTTP validados (TestExportAllFrameworks, 8 exemplos); DOCX e PDF manuais registrados em RFC-0011 §10.1 (2026-11-28); raiz sem PDF/OTel; telemetria contra RFC-0014 §3. Pendentes: B4 (PLANO_STATUS) e a tag (decisão do owner).
- Não conferido: prova negativa (retirar `pdf.New()` de um exemplo) não foi reexecutada.

**Veredito: aprovado com ressalvas** (M1 e M2 corrigidos; B3 recomendado; B4 do orquestrador).
