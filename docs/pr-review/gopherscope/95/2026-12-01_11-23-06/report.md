# Code Review — PR #95

**PR:** [BE-F5-007: dashboards de área gerados do catálogo, um painel por código](https://github.com/fsvxavier/gopherscope/pull/95)
**Merge:** `feat/BE-F5-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 11:23:06

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] TestMainGenerates sobrescreve os JSON versionados durante go test  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** QA / prova negativa
- **Área:** `tools/dashboards/gen/main_test.go:287 · tools/dashboards/gen/main.go:28`

**📋 Descrição**

TestMainGenerates chama main() com cwd em tools/dashboards, e main grava em ../../examples/dashboards/dashboards, ou seja, nos arquivos versionados. go test muda a árvore de trabalho.

**💥 Impacto**

Como go test ./... roda os pacotes em paralelo, o gen pode reescrever um JSON editado à mão antes de o pacote dashboards lê-lo, e a prova negativa do T4 oscila. Na prova negativa (catálogo sem cpu.busy_loop) o teste reescreveu gopherscope-cpu.json com 21 códigos e deixou o diff sujo.

**🔁 Como reproduzir**

Remover um código de report/catalog/en-US.json e rodar go test ./tools/dashboards/...; git status mostra gopherscope-cpu.json modificado.

**✅ Exemplo de correção**

```
outDir vira var; o teste a aponta para t.TempDir() e restaura no Cleanup. Aplicado no commit da revisão.
```

**🧪 Testes de regressão**

TestMainGenerates agora compara a saída de main em diretório temporário com generated(t); repetir a prova negativa deixa git status limpo (conferido).

**🔎 Validação**

Reproduzido e corrigido na branch; go test -race -cover verde (100,0% e 99,3%).

---

## 🔵 Baixo (4)

### [B1] M3 por unidade em vez de por gauge-consulta: desvio de R3 não registrado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão
- **Área:** `tools/dashboards/gen/main.go:298-306 · Arch/Plano/Backend/Tarefas/F5/BE-F5-007.md:3`

**📋 Descrição**

RFC-0017 R3 pede M3 com uma consulta por gauge. O gerador cria um painel por unidade, e cada unidade tem um gauge, então o conteúdo é equivalente e a unidade do painel fica correta. O texto de R3 não diz painel único.

**💥 Impacto**

Sem registro, a diferença confunde o próximo leitor (BE-F5-008, T4).

**🔁 Como reproduzir**

Ler R3 e o gerador.

**✅ Exemplo de correção**

```
Registrar na linha Concluída da tarefa (e, se o owner preferir, em RFC-0017 §10.1): M3 sai um painel por unidade porque o campo unit é do painel, e um gauge por painel mantém unidade única.
```

**🧪 Testes de regressão**

TestEvidencePanel já exige um painel por gauge, sem repetição.

**🔎 Validação**

Leitura de R3 (Arch/RFC/RFC-0017 linha 172) contra o gerador.

---

### [B2] Par da lista de evidência sem código no catálogo é ignorado em silêncio  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão
- **Área:** `tools/dashboards/gen/main.go:378-384`

**📋 Descrição**

render agrupa os pares por código sem checar se o código existe no catálogo. Par órfão (erro de digitação em evidence_names.go) não gera painel nem erro. O guarda de integrations/otel (archtest) cobre a lista contra os detectores, mas não contra o catálogo.

**💥 Impacto**

M3 de um par com código errado some sem aviso. Não dispara hoje: os 22 códigos têm cobertura conferida.

**🔁 Como reproduzir**

Acrescentar {"cpu.typo","x","count",false} à lista e rodar go generate: nada muda.

**✅ Exemplo de correção**

```
Em render, depois de montar byCode, falhar se um code de byCode não estiver em cs.
```

**🧪 Testes de regressão**

Caso em TestRenderErrors com par de código fora do catálogo.

**🔎 Validação**

Leitura de código.

---

### [B3] L1 sem transformação de colunas; links por nome de coluna dependem do quadro do Loki  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão (R3, R4)
- **Área:** `tools/dashboards/gen/main.go:247-266,313-317`

**📋 Descrição**

R3 lista colunas (título, severidade, confiança, função, arquivo, linha, traces) e R4 liga as colunas trace_id e gopherscope_finding_exemplar_trace_id. O gerador não emite transformations; os links são overrides byName. Se o quadro do Loki trouxer os campos em labels, o override não casa. O overview O10 (BE-F5-006) tem o mesmo formato.

**💥 Impacto**

Link do trace pode não aparecer na célula; o formato da URL do Explore também é [não verificado] e fica na BE-F5-008.

**🔁 Como reproduzir**

Abrir o painel L1 na stack e inspecionar as colunas (não feito: sem navegador).

**✅ Exemplo de correção**

```
Se a BE-F5-008 confirmar, acrescentar transformação extractFields/organize no gerador e no overview.
```

**🧪 Testes de regressão**

Teste ao vivo da BE-F5-008 sobre as colunas e o link.

**🔎 Validação**

Consultas L1 executam sem erro na /api/ds/query; colunas e link não conferidos.

---

### [B4] Parser de evidence_names.go duplicado no gerador e no teste T4  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão
- **Área:** `tools/dashboards/gen/main.go:97-169 · tools/dashboards/dashboards_test.go (evidenceList, catalogCodes, wantGauge)`

**📋 Descrição**

O teste relê o catálogo, a lista e a tabela de gauges por conta própria. Aceitável: o teste do pacote dashboards não pode importar um pacote main, e um oráculo que reusa o código do gerador não pegaria erro do gerador. Extrair para um pacote interno criaria arquivo fora de Arquivos: e acoplaria a prova ao objeto provado.

**💥 Impacto**

Custo de manutenção em dois pontos se o formato da lista mudar; o teste de formato (len 4) falha alto nos dois lados.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Manter. Se um terceiro consumidor aparecer, extrair para internal/.
```

**🧪 Testes de regressão**

TestEvidencePairsErrors (gen) e evidenceList (teste) falham em formato inesperado.

**🔎 Validação**

Leitura dos dois parsers; ambos rejeitam elemento fora do formato.

---


## ❌ Descartados (falsos-positivos)

### [D1] Lista de códigos fixa no gerador

- **Área:** `gen/main.go:78`

**Motivo:** codes lê o catálogo; T8 e a prova com catálogo reduzido falham como esperado.

---

### [D2] Saída não determinística

- **Área:** `gen/main.go:386`

**Motivo:** código e unidade ordenados; geração repetida confere (TestGenerateIsDeterministic) e go generate não deixa diff.

---

### [D3] Unidade percentunit em razão ou série threshold fora da lista

- **Área:** `gen/main.go:52-57,300`

**Motivo:** razão sai em none com 4 casas (prova negativa com percentunit falha em TestEvidencePanel); a série threshold vem do rótulo evidence_role e só existe em runtime para os pares com limiar.

---


## Veredito e verificações (tarefa BE-F5-007, branch feat/BE-F5-007)

**Veredito: aprovado com ressalvas.** O M1 foi corrigido no commit a6cb037; B1 a B3 ficam registradas.

- `go test -race -timeout 30s -cover ./tools/dashboards/...`: ok, 100,0% (dashboards) e 99,3% (gen).
- `go generate ./tools/dashboards/... && git diff --exit-code examples/dashboards/dashboards`: sem diferença.
- `make lint`, `make doc-check`, `make apicheck`, `make acervo-check`: verdes.
- Prova negativa: remover a row `mem.leak` falha TestEveryCodeHasPanels e TestAreaFilesAreGenerated; catálogo sem `cpu.busy_loop` falha TestCodesCount e TestAreaFilesAreGenerated; M3 de razão com `percentunit` falha TestEvidencePanel; L1 sem link para `${DS_TEMPO}` falha TestL1Links.
- Stack (projeto gs-f5-007-rev, derrubada com `down -v`): 6 dashboards na busca; 99 consultas de painel (primeiro alvo) pela /api/ds/query sem erro, 75 com dados após o demo otel.
- Ressalvas: registrar o desvio B1 na linha Concluída; formato do link do Explore e colunas do L1 seguem [não verificados] até a BE-F5-008.
