# Code Review — PR #19

**PR:** [BE-F1-006: detectores cpu.serialization, cpu.regex_compile e cpu.logging](https://github.com/fsvxavier/gopherscope/pull/19)
**Merge:** `feat/BE-F1-006` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 16:52:41

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 7 | —                             |

Total de achados confirmados: **2**.

---

## 🟡 Médio (1)

### [M1] Teste de integração de detector/cpu usa 25,6 a 27,5 s dos 30 s de timeout, com -race  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** tempo do teste de integração (AGENTS §2, PRJ-08 §2)
- **Área:** `detector/cpu/live_integration_test.go:30-31 · detector/cpu/live_integration_test.go:51-82`

**📋 Descrição**

Cinco cobaias, cada uma coletada duas vezes (defeituosa e corrigida) por liveWindow = 2 s, somam 20 s; os demais testes do pacote, com -race, somam ~5 s. Três execuções de `go test -tags=integration -race -timeout 30s ./detector/cpu/... -count=1` deram 25,63 s, 27,47 s e 26,56 s. A margem é de 2,5 a 4,4 s num runner de CI mais lento.

**💥 Impacto**

Em CI mais lento o pacote passa de 30 s e o job falha por timeout, sem defeito no código. Cada cobaia nova (BE-F1-007) soma mais 4 s e estoura o limite.

**🔁 Como reproduzir**

go test -tags=integration -race -timeout 30s ./detector/cpu/... -count=1 (três vezes).

**✅ Exemplo de correção**

```
Reduzir liveWindow para 1,5 s NÃO serve: em 5 execuções, 1 falhou (TestBusyLoopLive: busy_loop não reportado, fração de núcleo abaixo de cpu.busy_core_fraction = 0,9). Opções: (a) mover as quatro cobaias de categoria e a de hot_path para um arquivo de teste por detector, rodados em pacotes de teste separados (cada pacote tem o seu timeout de 30 s e `go test ./...` os roda em paralelo); (b) manter 2 s só na coleta defeituosa e coletar a versão corrigida com 1 s, já que a prova negativa só precisa de CPU acima de cpu.min_cpu_total para ser avaliada; (c) cobrir hot_path/busy_loop pelo perfil gravado (já existe: TestRecorded, TestRecordedBusyLoop) e deixar ao vivo só as cobaias novas. É decisão de desenho; não alterei.
```

**🧪 Testes de regressão**

Medir o tempo do pacote com -race nas três execuções e exigir menos de 20 s; manter TestBusyLoopLive estável em 10 execuções seguidas.

**🔎 Validação**

Medido neste relatório: 25,63 s, 27,47 s e 26,56 s (tempo do pacote). Com liveWindow = 1,5 s: 25,28 s, 23,97 s, 26,06 s numa série e 1 falha de TestBusyLoopLive em 5 execuções. Latente: passa hoje, no limite.

---

## 🔵 Baixo (1)

### [B1] Entradas dos catálogos sem teste próprio: tirar encoding/json ou zap não derrubava teste de disparo  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** prova negativa de catálogo (QA)
- **Área:** `detector/symbols.go:154-176 · detector/cpu/category_test.go:67-83`

**📋 Descrição**

TestSerializationFires usa uma pilha com reflect.Value.Field, que o catálogo também casa. Retirar `encoding/json` do catálogo `serialization` só derrubava TestReflectSplit, TestNoDoubleCount e TestRecordedCategories; entradas como encoding/xml, encoding/gob, sonic, protobuf, zerolog e logrus não tinham teste de disparo algum.

**💥 Impacto**

Uma entrada apagada ou digitada errada num catálogo passaria na maioria dos testes e deixaria a biblioteca sem detectar o problema.

**🔁 Como reproduzir**

Remover SymbolEntry{PkgPrefix: "encoding/json"} de detector/symbols.go e rodar go test ./detector/cpu/.

**✅ Exemplo de correção**

```
Corrigido no commit desta revisão: TestCatalogEntries, uma tabela com uma pilha por entrada (18 casos, com 3 negativos: encoding/csv, regexp.(*Regexp).MatchString, logrusx.Do).
```

**🧪 Testes de regressão**

TestCatalogEntries. Prova negativa: sem encoding/json e sem go.uber.org/zap, os subtestes de json.Marshal e zap.(*Logger).Info falham.

**🔎 Validação**

Prova negativa executada antes e depois da correção; `go test -race ./detector/cpu/` verde.

---


## ❌ Descartados (falsos-positivos)

### [D1] Ordem de Order() diferente do RFC

- **Área:** `detector/cpu/category.go:77`

**Motivo:** Order() devolve regex, serialization, logging, gc_pressure, busy_loop, hot_path, igual a RFC-0004 §5 R7 (R3, R2, R5, R4, R6, R1). TestOrder e TestOrderIndependent cobrem.

---

### [D2] Estado global ou regressão de hot_path/busy_loop depois de remover claimsOf

- **Área:** `detector/cpu/hotpath.go:80-100`

**Motivo:** claimsOf, claimsMu, claim, release e claimed foram removidos; chargeBefore monta claims novos por chamada, sem estado. rerun_test e TestBusyConsumesHotPath passam; make test e as integrações passam.

---

### [D3] Custo de recalcular as regras anteriores em cada detector

- **Área:** `detector/cpu/category.go:89-99`

**Motivo:** Benchmark temporário (2000 amostras, 200 funções, removido): regex_compile 0,58 ms, logging 4,5 ms, busy_loop 4,4 ms, hot_path 5,3 ms por Detect. Soma da cadeia ~15 ms; desprezível frente à janela de coleta. Sem ação.

---

### [D4] Atalho do yaml.v3 fora do catálogo

- **Área:** `detector/symbols.go:152-156`

**Motivo:** pkgOf corta no primeiro ponto do último elemento do caminho, então gopkg.in/yaml.v3.Marshal vira gopkg.in/yaml e nunca casa PkgPrefix. O atalho está declarado no código, no RFC-0004 §10.1 e em TestYAMLOutOfCatalog. Os demais caminhos (zap, zerolog, logrus, sonic, go-json, json-iterator/go, protobuf) não têm ponto no último elemento e casam, o que TestCatalogEntries confirma.

---

### [D5] Catálogo logging com PkgPrefix log casa logrus

- **Área:** `detector/symbols.go:171`

**Motivo:** O casamento é em fronteira de caminho (pkg == prefixo ou prefixo + "/"); TestCatalogEntries/logrusx.Do prova que um pacote de nome parecido não casa.

---

### [D6] regex_compile em aquecimento com texto do regime

- **Área:** `detector/cpu/category.go:150-155 · report/catalog/*.json`

**Motivo:** Subtipo warmup com confiança low e entrada própria no catálogo nos dois idiomas, com golden e registro em RFC-0015 §10.1. O texto não diz 'a cada requisição'.

---

### [D7] Arquivos fora de Arquivos:

- **Área:** `diff`

**Motivo:** Todos justificados: RFC-0004/RFC-0015 §10.1 (revisões registradas), report/catalog e subtype_test (texto do subtipo warmup), busyloop.go/hotpath.go (remoção do estado global, pedido do R7), tools/record e testdata (perfis gravados das três cobaias), doc.go de pacote e de cobaia (AGENTS §7).

---


---

## Veredito, verificações e QA (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** Ressalva: M1 (margem do teste de integração com -race: 25,6 a 27,5 s de 30 s), decisão de desenho para o owner. Tarefa BE-F1-006, branch `feat/BE-F1-006`, base `develop`. Referências: RFC-0004 §10.1 e §5 R2, R3, R5, R7, RFC-0003 R6 e R11, PRJ-04 §3.1, ADR-0013.

### Comandos e saídas
- `make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?` -> `0 issues.` do lint, todos os pacotes `ok`, `cobertura 91.6% (limiar 0%)`, `EXIT=0`.
- `go test -tags=integration -race -timeout 30s ./detector/cpu/... -count=1`, três vezes: `ok ... 25.630s` (parede 28,91 s), `ok ... 27.469s` (30,38 s), `ok ... 26.563s` (29,67 s). Cada Live leva ~4,0 s (2 coletas de 2 s); 5 cobaias = 20 s mais ~5 s dos demais testes.
- `go vet ./...`, `gofmt -l .` sem saída; `go mod tidy && go mod verify` -> `all modules verified`, sem diff.
- `go test -race -timeout 30s ./...` verde, antes e depois do commit de revisão.
- Cobertura: `detector` 100,0%, `detector/cpu` 99,5%, `detector/mem` 98,9%, `report` 100,0%.

### QA
- Prova negativa de catálogo: sem `encoding/json` em `serialization`, falharam TestReflectSplit, TestNoDoubleCount e TestRecordedCategories (mas nenhum teste de disparo isolado, ver B1). Sem `regexp.MustCompile` em `regex`, falharam TestRegexWarmup e TestCategoryText. Com TestCatalogEntries, sem `encoding/json` e sem `zap`, os dois subtestes correspondentes falham. `detector/symbols.go` restaurado com `git checkout` depois de cada prova.
- R7: Order() confere com o RFC; `chargeBefore` recalcula por chamada, sem estado global; hot_path e busy_loop mantêm o comportamento (rerun_test e TestBusyConsumesHotPath verdes).
- Custo (benchmark temporário, removido; 2000 amostras): regex_compile 0,58 ms, logging 4,5 ms, busy_loop 4,4 ms, hot_path 5,3 ms por Detect. Desprezível.
- Cobaias: jsonheavy, regexloop e logspam provam um código cada; a versão corrigida é avaliada (liveCase roda Run sobre ela e afirma ausência dos seis códigos de Order()).
- Documentação do código (§7): `make doc-check` verde; godoc de `detectCategory` traz RFC, limiar e exemplo numérico (2,0 s de 10,0 s = 0,20 > 0,15); limiares declarados em `init` com ADR-0013, sem número mágico.

### Commits desta revisão
- `BE-F1-006: TestCatalogEntries cobre cada entrada dos catálogos (revisão do PR #19)`.

### Sem conferência
- Estabilidade de TestBusyLoopLive em CI mais lento (fração de núcleo 0,9) não foi medida além de 2 s; só 5 execuções com 1,5 s.
- `go doc` das APIs de testes de terceiros não foi necessário; o catálogo de bibliotecas de terceiros não foi reconferido no proxy de módulos (lacuna da tarefa, registrada no RFC-0004 §10.1).
