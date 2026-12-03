# Code Review — PR #4

**PR:** [BE-F0-003: modelo do relatório e JSON determinístico](https://github.com/fsvxavier/gopherscope/pull/4)
**Merge:** `feat/BE-F0-003` → `feat/BE-F0-002` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 12:03:34

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **7**.

---

## 🟡 Médio (2)

### [M1] MarshalJSON com receptor ponteiro: json.Marshal(Report) por valor ignora Validate e a normalização UTC  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `report/json.go:107`

**📋 Descrição**

MarshalJSON é método de *Report. Quando o chamador faz json.Marshal(r) com r do tipo Report (valor, não endereçável) ou embute Report por valor em outra struct, o encoding/json não usa o método e serializa a struct direta: nenhum Validate, nenhum UTC.

**💥 Impacto**

O aceite da tarefa diz 'enum inválido é erro' e DER-01 §1.4 exige UTC. Quem serializar por valor grava severity inválida e instantes com fuso local, sem erro, quebrando o determinismo (mesmo Report, bytes diferentes por fuso).

**🔁 Como reproduzir**

Probe: r := validReport(); r.Findings[0].Severity = "urgent"; _, err := json.Marshal(*r) retorna err == nil. Com StartedAt em FixedZone(+5h) o JSON sai com offset.

**✅ Exemplo de correção**

```
func (r Report) MarshalJSON() ([]byte, error) // receptor por valor; Validate passa a ser chamado em copia
// ou documentar no godoc que só *Report é suportado e cobrir com teste.
```

**🧪 Testes de regressão**

Teste: json.Marshal(*r) com severity inválida deve retornar erro; com StartedAt fora de UTC deve sair em Z.

**🔎 Validação**

Probe executado e removido (resultado: err=<nil> nos dois casos). Lacuna do contrato, não afeta o Passo 1 literal (testes usam ponteiro).

---

### [M2] Evidence.Unit não é validada contra nanoseconds/bytes/count/ratio  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `report/json.go:83-102 · report/finding.go:157`

**📋 Descrição**

DER-01 §1.3 fixa as quatro unidades e o godoc de Evidence as lista, mas Validate não confere Unit. O arredondamento de ratio depende de Unit == "ratio" (json.go:142): um erro de digitação em um detector ('Ratio', 'percent') passa sem erro e deixa de arredondar a quatro casas.

**💥 Impacto**

Detector com unidade errada escapa do Validate e viola DER-01 §1.5 (ratio com mais de quatro casas) em silêncio, o mesmo risco que TestValidateEnums quer evitar.

**🔁 Como reproduzir**

Probe: Evidence[0].Unit = "bananas"; r.MarshalJSON() retorna err == nil.

**✅ Exemplo de correção**

```
case !validUnit(e.Unit): return invalid("unit", e.Unit) // em Finding.validate, iterando f.Evidence
```

**🧪 Testes de regressão**

Teste: Unit inválida => errors.Is(err, ErrInvalidEnum) e mensagem com "unit"; as quatro válidas passam.

**🔎 Validação**

Probe executado e removido. Nota: DER-02 não chama Unit de enum, mas DER-01 §1.3 enumera os valores; decisão do owner se vira erro ou aviso.

---

## 🔵 Baixo (5)

### [B1] Ratio pequeno negativo é escrito como -0  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `report/json.go:133-135`

**📋 Descrição**

math.Round(-0.00001*1e4)/1e4 devolve -0 e encoding/json escreve "-0". Ratio é fração de 0 a 1, então só ocorre com dado inválido, mas o token '-0' difere de '0' byte a byte.

**💥 Impacto**

Baixo: ratio negativo não deve existir; sem validação de faixa de 0 a 1 (DER-02 §3 Exemplar.share diz 0 a 1), o valor ruim passa.

**🔁 Como reproduzir**

json.Marshal(Ratio(-0.00001)) => -0 (probe).

**✅ Exemplo de correção**

```
v := math.Round(...)/1e4; if v == 0 { v = 0 } // normaliza -0
// e, se o owner quiser, Validate rejeita Ratio fora de [0,1]
```

**🧪 Testes de regressão**

Teste: Ratio(-0.00001) escreve 0; Ratio(1.5) é erro se a faixa for validada.

**🔎 Validação**

Probe executado e removido.

---

### [B2] nil vira null no JSON (declarado)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `report/report.go:16-21 · report/finding.go:142-143`

**📋 Descrição**

Slices e mapas nil saem como null (steps, findings, suppressed, profiles, not_evaluated, warnings, thresholds, counts, evidence, stack). Report zero produz null em tudo (probe). DER-02 não fixa se lista vazia é [] ou null.

**💥 Impacto**

Consumidores JS/CSV precisam tratar null e [] como equivalentes; Decode(Marshal(r)) mantém DeepEqual (nil volta nil), mas um [] decodificado difere de nil.

**🔁 Como reproduzir**

(&Report{SchemaVersion:1, Session: ...}).MarshalJSON() => "findings":null.

**✅ Exemplo de correção**

```
Decidir no DER-01 e normalizar na saída (nil => []) com teste de golden; sem inventar solução aqui.
```

**🧪 Testes de regressão**

Teste: Report zero => listas como [] (se a decisão for essa).

**🔎 Validação**

Lacuna já declarada; gravidade avaliada como Baixa por ser decisão de contrato, não defeito.

---

### [B3] Campos fora do texto de DER-02 (Summary, Rates, NotEvaluated, FuncStat, SampleType) com forma inventada pelo implementador  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `report/report.go:24-28,103-115,130-140`

**📋 Descrição**

DER-02 chama summary de 'objeto', rates de 'objeto', not_evaluated de 'lista', top_flat/top_cum de 'lista' e sample_types de 'lista' sem fixar campos. O código escolheu: summary{counts map[string]int64, max_severity}, rates{block_rate_ns, mutex_fraction, mem_profile_rate_bytes}, not_evaluated[{code,reason}], FuncStat{function,value}, SampleType{name,unit}. Totals usa chave 'name/unit' (godoc de SampleType). O godoc cita a lacuna em Evidence mas não em Summary/Rates/FuncStat.

**💥 Impacto**

O JSON é contrato (DER-02 §5): o CSV e a página (F3, BE-F0-004/009) vão depender desses nomes. Mudar depois exige subir schema_version. Os nomes são plausíveis e seguem DER-01 §1.1/§1.3, mas não têm fonte.

**🔁 Como reproduzir**

Comparar report/report.go com Arch/DER/DER-02-entidades-do-relatorio.md §1, §2, §4.

**✅ Exemplo de correção**

```
Registrar os campos em DER-02 (revisão do acervo antes de BE-F0-004) em vez de deixar só no código.
```

**🧪 Testes de regressão**

Golden já fixa a forma; falta o DER.

**🔎 Validação**

Lacuna declarada pelo implementador; avaliada aqui. Não há fonte no acervo para decidir diferente.

---

### [B4] Evidence.Value/Threshold em float64 diante de DER-01 §1.5 (declarado)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `report/finding.go:152-164`

**📋 Descrição**

DER-01 §1.5 proíbe ponto flutuante para contagem e bytes; DER-02 §3 só diz 'número'. float64 é exato até 2^53 (~9 PB como bytes, ou 9e15 ns = 104 dias). O godoc documenta a escolha. O JSON de um valor inteiro grande sai sem expoente até 1e21.

**💥 Impacto**

Latente: só perde precisão acima de 2^53; ratio e contagens reais cabem. Troca posterior (int64 + float64 por unidade) é mudança de contrato.

**🔁 Como reproduzir**

n/a (não dispara com valores realistas).

**✅ Exemplo de correção**

```
Decisão do owner: manter float64 e registrar em DER-02 §3, ou usar json.Number/par int64+ratio.
```

**🧪 Testes de regressão**

Teste: Value = 1<<53 + 1 documenta a perda, se mantido.

**🔎 Validação**

Lacuna declarada; classificação Latente.

---

### [B5] Justificativa de suppressed sem campo (declarado)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `report/report.go:17`

**📋 Descrição**

DER-02 §1 diz que suppressed leva 'a justificativa', mas Finding não tem campo para ela e a tabela de Finding não define um. Suppressed é []Finding comum.

**💥 Impacto**

A razão do silenciamento (configuração) não chega ao relatório até que o DER defina onde mora (Note de Evidence? campo novo?). Campo novo opcional não muda schema_version (DER-01 §1.7), então não bloqueia.

**🔁 Como reproduzir**

Inspecionar Finding: nenhum campo suppress_reason.

**✅ Exemplo de correção**

```
Definir no DER-02 (ex.: campo opcional em Finding) numa revisão do acervo; não inventado aqui.
```

**🧪 Testes de regressão**

Teste de golden cobrindo o campo, após a decisão.

**🔎 Validação**

Lacuna declarada; custo de adiar é baixo.

---


## ❌ Descartados (falsos-positivos)

### [D1] Decode não rejeita campos desconhecidos

- **Área:** `report/json.go:120`

**Motivo:** Campo novo opcional não muda a versão (DER-01 §1.7); tolerância é intencional.

---

### [D2] Decode não normaliza fuso de instantes

- **Área:** `report/json.go:120`

**Motivo:** A saída é sempre UTC; a entrada com offset é RFC 3339 válido e MarshalJSON normaliza.

---


---

## Escopo, verificação e veredito (BE-F0-003)

- **Revisado:** PR #4, branch `feat/BE-F0-003` (base `feat/BE-F0-002`), commit `9038e45`, tarefa BE-F0-003 (DER-01, DER-02, RFC-0011 §4.1).
- **Contrato JSON:** nomes de campo, enums (severity, confidence, state, trigger, origin, attribution, compare, kind) e tipos conferidos contra DER-02 §1-§4: sem divergência. Contagens, bytes e durações em `int64`; instantes em UTC; ratio com 4 casas (golden). Chaves de mapa em ordem (determinismo).
- **Comandos (todos exit 0):** `make build test lint archtest doc-check acervo-check coverage-check` (lint: 0 issues; check_ids OK; check_order OK 54 tarefas; check_tarefas OK 54/54); `go vet ./...`; `gofmt -l .` (vazio); `go mod tidy && go mod verify` (sem diff, `go 1.26`, "all modules verified"); `go test -race -timeout 30s -cover ./report/... -count=1` = 100,0%; `TestJSONDeterministic -count=5` ok.
- **Documentação do código (AGENTS.md §7, inglês):** cabeçalho em todo `.go` (doc-check ok), exportados documentados, `Rank` com exemplo numérico. Sem ressalva.
- **Testes complementares:** probes de borda (marshal por valor, unit inválida, -0, nil) executados e removidos; viram os achados M1, M2, B1, B2. Nenhum teste adicionado, pois cobririam comportamento que ainda é decisão de contrato.
- **Correções de código commitadas por mim:** nenhuma.

**Veredito: aprovado com ressalvas.** M1 e M2 devem ser tratados ou registrados antes de BE-F0-004/009 consumirem o contrato; B2-B5 são lacunas de DER a decidir pelo owner (registrar no acervo).
