# Code Review — PR #24

**PR:** [BE-F1-011: detector conc.goroutine_leak com as duas fontes](https://github.com/fsvxavier/gopherscope/pull/24)
**Merge:** `feat/BE-F1-011` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 18:19:13

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] Fusão R1+retrato único mantém o subtipo single com confiança high: o texto nega a prova do runtime  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** QA: sonda de fusão sem par de retratos
- **Área:** `detector/conc/leak.go:79-83 · detector/merge.go:17-44 · report/catalog/pt-BR.json (conc.goroutine_leak/single)`

**📋 Descrição**

Detect põe os achados de crescimento antes dos do runtime, e detector.Merge mantém os campos do primeiro achado do grupo. Sem par de retratos, o primeiro é o achado single. Se o goroutineleak também aponta o local, o resultado é um achado com Subtype single, confiança high (a mais alta do grupo) e severidade medium. O texto é o de retrato único: 'com um só retrato não dá para saber se o número muda... pode ser um conjunto de goroutines de vida longa', e o valor principal é a contagem do retrato (1500), não a prova do runtime (30, só evidência secundária).

**💥 Impacto**

Quando o runtime prova o bloqueio, o relatório diz o contrário da prova, com confiança high. Alcance baixo: exige sessão sem par (um grupo acima de leak_single_count) e goroutineleak com o mesmo local. Nenhum teste cobre essa combinação (TestFusion só usa o par).

**🔁 Como reproduzir**

load(t, gor(0, sendTo(1500)), leakProfile(sendTo(30))) e detect: Subtype=single, Severity=medium, Confidence=high, evidências [goroutines 1500, leaked_goroutines 30].

**✅ Exemplo de correção**

```
Opção A: em Detect, quando houver achado runtime no mesmo local, descartar o single (a prova do runtime o substitui). Opção B: ordenar o runtime primeiro quando o grupo não for de crescimento, para a fusão herdar Subtype runtime. Opção C: aceitar e registrar em RFC-0006 §10.1. Requer decisão do orquestrador (desenho).
```

**🧪 Testes de regressão**

TestFusionRuntimeAndSingle: o achado fundido tem Subtype runtime (ou vazio) e o texto renderizado não contém 'retrato único'.

**🔎 Validação**

Sonda executada e removida; saída: sub=single sev=medium conf=high ev=[goroutines 1500, leaked_goroutines 30]. Não corrigido por ser decisão de desenho.

---

## 🔵 Baixo (4)

### [B1] Severidade info do retrato único não era assertada em nenhum teste  ·  🔵 Baixo · P3

- **Estado:** Corrigido
- **Origem:** QA: leitura dos testes contra RFC-0006 §10.1 item 5
- **Área:** `detector/conc/leak_test.go:194`

**📋 Descrição**

TestSingleSnapshot só conferia a confiança low. Trocar SeverityInfo por SeverityMedium em singleFindings não faria nenhum teste falhar (os goldens renderizam achados montados à mão).

**💥 Impacto**

Regressão silenciosa do contrato de PRJ-04 §6 regra 2 (retrato único sem problema de tamanho).

**🔁 Como reproduzir**

Mudar Severity em singleFindings para Medium e rodar go test ./detector/conc: passava.

**✅ Exemplo de correção**

```
Aplicado no commit fa6978f: assert de Severity == info em TestSingleSnapshot.
```

**🧪 Testes de regressão**

O próprio TestSingleSnapshot.

**🔎 Validação**

go test -race -cover ./detector/conc: ok, 100%.

---

### [B2] Comentário de singleFindings dizia que o texto ainda fala de crescimento  ·  🔵 Baixo · P3

- **Estado:** Corrigido
- **Origem:** QA: leitura do godoc (AGENTS §7)
- **Área:** `detector/conc/leak.go:215`

**📋 Descrição**

O comentário ('the text of the code still speaks of growth (see the registry)') ficou obsoleto com o subtipo single, que não fala de crescimento.

**💥 Impacto**

Documentação enganosa sobre o texto do achado.

**🔁 Como reproduzir**

Ler o comentário contra report/catalog/*.json.

**✅ Exemplo de correção**

```
Corrigido no commit fa6978f.
```

**🧪 Testes de regressão**

Nenhum (comentário).

**🔎 Validação**

Leitura do catálogo e do teste TestNoGrowthWordsInSubtypes.

---

### [B3] TestWorkerPoolNotAboveLow e TestRecordedWorkerPool passam vazios  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** QA: busca de testes que passam por acaso
- **Área:** `detector/conc/live_integration_test.go:86 · detector/conc/recorded_test.go:128`

**📋 Descrição**

Os testes afirmam 'nada acima de low' sobre os achados do arquivo da cobaia. O pool ocioso não cresce, então a lista é vazia e o teste passa sem exercitar a regra. Não provam que o pool é visto e rebaixado, e continuariam verdes se o detector deixasse de funcionar.

**💥 Impacto**

T3 só tem valor negativo fraco; o filtro por arquivo (necessário pela contaminação) agrava. Não há defeito de produto.

**🔁 Como reproduzir**

Imprimir len(inFile(...)) no teste: 0.

**✅ Exemplo de correção**

```
Opcional: um teste sintético em leak_test.go com um pool de 200 goroutines em chan receive nos dois retratos (sem crescimento) e a assertiva de zero achados, e outro com crescimento artificial para mostrar que o teste dispararia.
```

**🧪 Testes de regressão**

Sintético acima.

**🔎 Validação**

Leitura do código e das cobaias; contaminação registrada em RFC-0006 §10.1 item 3.

---

### [B4] Lista de palavras de crescimento de TestNoGrowthWordsInSubtypes é curta  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** QA: busca de testes que passam por acaso
- **Área:** `detector/conc/leak_test.go:340`

**📋 Descrição**

growthWords = a mais, more between, cresc, grow. Um texto com 'aumento', 'increase', 'sobe', 'rising' passaria. O texto atual está limpo (conferido a olho nos goldens runtime e single, pt-BR e en-US, nas três confianças).

**💥 Impacto**

Guarda fraca contra edição futura do catálogo.

**🔁 Como reproduzir**

Acrescentar 'o número aumenta' ao why de single: o teste continua verde.

**✅ Exemplo de correção**

```
Acrescentar aument, increas, rising, subir, a more ao slice.
```

**🧪 Testes de regressão**

O próprio teste.

**🔎 Validação**

Leitura do teste e do catálogo.

---


## ❌ Descartados (falsos-positivos)

### [D1] WaitMinutes == 0 tratado como espera curta

- **Área:** `detector/conc/leak.go`

**Motivo:** Nenhuma regra do detector lê WaitMinutes nem MaxWaitMinutes (grep: só analysis/goroutinedump.go). Nada a rebaixar.

---

### [D2] Fusão conta o mesmo grupo duas vezes

- **Área:** `detector/merge.go:17`

**Motivo:** Merge usa Code+Location; TestFusion e a cobaia goleak-chan ao vivo dão um só achado high. Ressalva em M1 (subtipo).

---

### [D3] make record regravou perfis (diff binário)

- **Área:** `**/testdata/*.pprof`

**Motivo:** 36 arquivos gravados, EXIT=0, incluindo pares .first. de goroutine, goroutineleak e heap+CPU da memória. Conteúdo só mudou por tempo/amostragem (mesmos 197 goroutines em goleak-chan); restaurados com git checkout. Só regrava go1.27 (Go ativo); go1.26 depende de GOTOOLCHAIN, não conferido.

---

### [D4] Regressão do harness em cpu e mem

- **Área:** `internal/testprog/harness.go:68,187`

**Motivo:** Mudança restrita a KindGoroutineLeak; testes de integração de mem e testprog verdes.

---

### [D5] Rebaixamento por timer / limitação do selectgo

- **Área:** `detector/conc/leak.go:22-24`

**Motivo:** selectgo fora do catálogo, como registrado em RFC-0006 §10.1 item 2; TestTimerWaitLow e TestTimerWaitOtherSites cobrem time.Sleep. Consistente com o RFC.

---


---

## Veredito: APROVADO COM RESSALVAS

Sem Crítico nem Alto. A ressalva é M1 (fusão R1 + retrato único), decisão de desenho do orquestrador. B1 e B2 foram corrigidos no commit `fa6978f`; B3 e B4 são latentes.

**Revisado:** PR #24, branch `feat/BE-F1-011`, tarefa BE-F1-011 (ADR-0008, RFC-0006 §5 R1/R2/§10.1, PRJ-04 §3.3/§6, RFC-0015 §10.1). Skills lidas: `.claude/skills/anti-hallucination/SKILL.md`, `.claude/skills/pr-review/SKILL.md`, `.claude/skills/golang-profile-goroutine/SKILL.md`.

### Pontos de atenção conferidos
- Retrato único: `info` + `low` (código em `singleFindings`), textos `runtime` e `single` sem verbo de crescimento nos dois idiomas (TestNoGrowthWordsInSubtypes e leitura do catálogo). B1: o `info` não era assertado, agora é.
- Fusão: por Code+Location em `detector.Merge`; um achado só com `high` (TestFusion e cobaia ao vivo). Ressalva M1.
- `WaitMinutes`: nenhuma regra do detector o lê (grep). Descartado.
- Timer/selectgo: `selectgo` fora do catálogo (RFC-0006 §10.1 item 2), consistente.
- Contaminação: filtros `inFile`/`inFunc` conferidos; T3 passa vazio (B3).
- `make record`: 36 arquivos gravados, EXIT=0 (pares `.first.` de goroutine, goroutineleak, heap+CPU da memória, cpu). Só go1.27 (Go ativo). Todos restaurados com `git checkout -- .` (sem mudança justificada de conteúdo; goleak-chan: mesmos 197 goroutines).
- Harness: mudança só para `KindGoroutineLeak`; cpu e mem verdes.
- Documentação em inglês (AGENTS §7): conferida em leak.go e testes; `make doc-check` ok.

### Comandos e saídas
`make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?` -> `EXIT=0` (detector/conc 100,0%; cobertura total 87,9%, limiar 0%; 57/57 tarefas conferidas; archtest ok).

`go test -tags=integration -race -timeout 30s ./detector/conc/... ./detector/mem/... ./internal/... -count=1` -> EXIT=0
```
ok  detector/conc          11.791s
ok  detector/mem           23.317s
ok  internal/archtest       4.627s
ok  internal/testprog       5.356s
```
`-count=3` em detector/conc: ok 32,8 s. `GOTOOLCHAIN=go1.26.0 ... -run 'TestGoLeak|TestWorkerPool'`: ok 11,2 s.

`go vet ./...` -> 0; `gofmt -l .` -> vazio; `go mod tidy && go mod verify` -> `all modules verified`.

### Sem conferência
Linux/amd64 apenas; `make record` para go1.26 (não regravado); lint de documentação além de `make doc-check`; golden dos textos lido por amostra (runtime e single, pt-BR e en-US).
