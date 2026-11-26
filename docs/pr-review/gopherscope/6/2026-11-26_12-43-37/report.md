# Code Review — PR #6

**PR:** [BE-F0-009: catálogo de texto humanizado](https://github.com/fsvxavier/gopherscope/pull/6)
**Merge:** `feat/BE-F0-009` → `feat/BE-F0-003` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 12:43:37

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (2)

### [M1] Atribuição nearest suprime a ressalva de confiança (R4/R9) nos textos medium e low  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** RFC-0015 §5 R4, R6, R9; RFC-0004 §5 R6
- **Área:** `report/catalog/pt-BR.json:3-118 (campo why) · report/catalog/en-US.json:3-118 · report/catalog_test.go:542`

**📋 Descrição**

Em todo why o modelo usa [[if .Nearest]]frase de atribuição[[else if eq .Confidence "medium"]]explicação legítima[[else if eq .Confidence "low"]]Confira no código antes de mudar[[end]]. Com Attribution=nearest, a frase R6 ocupa o lugar da ressalva de R4: o texto de confiança medium perde a 'explicação legítima possível' (exigida por RFC-0004 §5 R6) e o de low perde 'confira no código antes de mudar'. R9 diz que a tradução nunca omite a ressalva de confiança. O teste TestNearest só confere a presença da frase nearest, não a da ressalva.

**💥 Impacto**

Achado de baixa confiança em código de terceiros (justamente o caso nearest) sai com tom de afirmação, sem aviso para conferir. Risco de decisão errada pelo leitor.

**🔁 Como reproduzir**

f := syntheticFinding("cpu.hot_path"); f.Confidence = ConfidenceLow; f.Attribution = AttributionNearest; RenderText(f,"pt-BR"). O Why traz 'Há indício...' e a frase nearest, sem 'Confira no código antes de mudar'. Idem medium sem 'Pode ser um cálculo necessário...'.

**✅ Exemplo de correção**

```
Trocar a cadeia if/else-if por dois blocos independentes: [[if .Nearest]]<frase nearest>[[end]][[if eq .Confidence "medium"]]<explicação>[[else if eq .Confidence "low"]]Confira no código antes de mudar.[[end]]; manter o limite de 3 frases (R8) encurtando a frase de consequência no caso nearest, ou fundir nearest e ressalva numa só frase.
```

**🧪 Testes de regressão**

Estender TestNearest: para cada código e idioma, com Attribution=nearest e Confidence=low, o Why contém a marca de ressalva ('Confira no código'/'Check the code'); com medium, contém a explicação; e TestLength continua passando com nearest.

**🔎 Validação**

Reproduzido com teste temporário (removido); saída medium+nearest e low+nearest sem a ressalva, enquanto user+low a traz.

---

### [M2] R5 (número relativo antes do absoluto) não implementado em cerca de metade dos códigos  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** RFC-0015 §5 R5; diferença declarada no PR
- **Área:** `report/catalog/pt-BR.json e en-US.json (conc.channel_block, conc.mutex_contention, conc.goroutine_leak, conc.thread_creation, io.conn_pool_starvation, io.slow_external_call, mem.*) · report/format.go:153-181`

**📋 Descrição**

R5 exige que toda frase de custo traga uma grandeza comparável sem o total (fração, núcleos, vezes por segundo, crescimento por minuto). Os códigos com Primary em ratio cumprem; os de bytes, nanoseconds e count mostram só o absoluto (ex.: 'acumula 2,5 s de espera por lock na janela', 'retém 50 MiB a mais'). O implementador diz que falta a unidade de cada detector, mas .Window já existe no modelo e as funções cores e rate estão prontas e sem uso em nenhum modelo; nanoseconds/Window (núcleos) e count/Window (por segundo) seriam deriváveis para parte dos códigos.

**💥 Impacto**

O texto fica menos útil a quem não sabe se 2,5 s é muito. Não é bug de correção; é desvio de regra do RFC, declarado e não bloqueante para o Aceite da tarefa (que pede evidência principal formatada).

**🔁 Como reproduzir**

Ler report/testdata/text/conc.mutex_contention.pt-BR.golden: só '2,5 s ... na janela', sem relação com a duração da janela.

**✅ Exemplo de correção**

```
Opção mínima: registrar a lacuna em RFC-0015 §10.1 e abrir tarefa explícita (BE-F1-*/F2) para R5. Opção de código: funções de modelo relativas (ex.: pctOfWindow .Primary .Window) usadas nos códigos nanoseconds/count; ou aceitar R5 como atendida só quando houver Evidence relativa no detector.
```

**🧪 Testes de regressão**

TestRelativeFirst: para cada código, o Why/Title contém uma grandeza relativa (%, núcleo, por segundo, por minuto) antes do absoluto, ou o código está numa lista de exceções justificada.

**🔎 Validação**

Leitura dos 22 modelos e dos goldens; grep confirma cores/rate sem uso nos catálogos.

---

## 🔵 Baixo (3)

### [B1] Arredondamento na fronteira de unidade gera '1024 KiB', '1000 ms' e '60 s'  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** RFC-0015 §5 R3
- **Área:** `report/format.go:97-101 · report/format.go:113-116`

**📋 Descrição**

A escolha da unidade usa o valor antes do arredondamento, e num() arredonda depois. bytes(1048575) vira '1024 KiB' (esperado '1 MiB'); dur(999999999) vira '1000 ms'; dur(59999999999) vira '60 s'. R3 pede 'maior unidade em que o valor é >= 1'.

**💥 Impacto**

Estético, em valores raros perto da fronteira; o valor exato permanece na evidência.

**🔁 Como reproduzir**

newNumberFormat("pt-BR").bytes(1048575); .dur(999999999).

**✅ Exemplo de correção**

```
Depois de calcular v/u.size, se math.Round(v) >= 1000 (dur) ou >= 1024 (bytes) promover para a próxima unidade antes de formatar.
```

**🧪 Testes de regressão**

Linhas em TestFormat: bytes(1048575) == '1 MiB'; dur(999999999) == '1 s'; dur(59999999999) == '1 min'.

**🔎 Validação**

Reproduzido com teste temporário (removido).

---

### [B2] value convertia NaN e Inf para int64 (comportamento indefinido) e imprimia número inventado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** RFC-0015 §5 R1, R3
- **Área:** `report/format.go:69-81`

**📋 Descrição**

value(Evidence{Unit:'bytes', Value: NaN}) devolvia '-8 EiB' sem erro. Evidência com valor não finito deveria falhar, e o erro virar aviso em Localize.

**💥 Impacto**

Texto com número falso se um detector emitir NaN (divisão por zero).

**🔁 Como reproduzir**

newNumberFormat("pt-BR").value(Evidence{Unit:"bytes", Value: math.NaN()}).

**✅ Exemplo de correção**

```
CORRIGIDO no commit dc4a368: value retorna erro se math.IsNaN ou math.IsInf.
```

**🧪 Testes de regressão**

TestValueNonFinite (adicionado em report/format_test.go).

**🔎 Validação**

go test -race ./report/... verde, cobertura 100%.

---

### [B3] Cobertura dos goldens só no cenário de confiança típica; variantes nearest e low/medium só por asserção  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** RFC-0015 §9 T1
- **Área:** `report/catalog_test.go:119-160`

**📋 Descrição**

Há um golden por código e idioma, na confiança típica. As ramificações de confiança e de nearest são exercitadas por TestNearest/TestLength sem texto de referência, o que permitiu o defeito M1 passar. Sugestão, não exigência da tarefa.

**💥 Impacto**

Regressões de redação nas variantes não são vistas em revisão de diff.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Goldens extras para uma amostra (ex.: cpu.hot_path low e nearest) ou teste da presença da ressalva (ver M1).
```

**🧪 Testes de regressão**

Ver M1.

**🔎 Validação**

Leitura de catalog_test.go.

---


## ❌ Descartados (falsos-positivos)

### [D1] Slug do runbook de io.conn_pool_starvation é io-conn-pool

- **Área:** `report/catalog.go:128-141`

**Motivo:** Diferença declarada e correta: PRJ-04 §3 coluna Runbook diz io-conn-pool e o arquivo Arch/Runbooks/Backend/io-conn-pool.md existe; os outros 21 slugs batem com os arquivos. ADR > RFC > DER > Projeto: não há texto superior contrário.

---

### [D2] Guias sem seções 'O que é' e 'Como corrigir'

- **Área:** `Arch/Runbooks/Backend`

**Motivo:** Diferença declarada; uso de 'Quando usar', 'Impacto' e 'Resolução' é aceitável e os textos lidos são fiéis ao guia.

---

### [D3] Textos de messages e en-US sem revisão do owner/nativo

- **Área:** `report/catalog/*.json messages`

**Motivo:** Lacuna declarada, RFC-0015 §10 prevê; leitura dos quatro textos: claros e com mesmos placeholders nos dois idiomas. Pendência do owner, não defeito.

---


---

## Complemento da revisão (BE-F0-009)

**Veredito: aprovado com ressalvas.** M1 e M2 (Médio) devem ser tratados ou registrados antes do merge; B1 a B3 são Baixo. B2 já foi corrigido no commit `dc4a368`.

### O que foi revisado
- PR 6, branch `feat/BE-F0-009` (base `feat/BE-F0-003`), tarefa BE-F0-009, commits `a0aba3e`, `dac80c1`; escopo: `report/catalog.go`, `report/format.go`, `report/catalog/{pt-BR,en-US,evidence}.json`, testes e 44 goldens.
- Fundamentos conferidos: ADR-0004 (sem IA no relatório), RFC-0015 inteiro (§10.1 primeiro), PRJ-04 §3 (22 códigos), Foco de revisão, Verificação e Aceite da tarefa.

### Conferência por regra do RFC-0015
| Regra | Resultado |
|---|---|
| R1 determinismo, `missingkey=error`, sem IA | Atendida (TestMissingKey, TestDeterministic; nenhum caminho de IA) |
| R2 estrutura (título sem ponto, fix no imperativo, local fora do modelo) | Atendida; `view` não expõe `Location` |
| R3 números por idioma | Atendida, com B1 (fronteira de unidade) |
| R4 confiança muda o verbo | Atendida, exceto com `nearest` (M1) |
| R5 relativo antes do absoluto | Não implementada em parte dos códigos (M2, declarada) |
| R6 nearest | Atendida, mas suprime a ressalva (M1) |
| R7 vocabulário (termo pprof entre parênteses) | Atendida |
| R8 tamanho | Atendida (TestLength, pior caso) |
| R9 paridade pt-BR/en-US | Atendida (TestCatalogsEqual); ver M1 |
| R10 messages | Atendida; textos pendentes de revisão do owner |

Os 22 códigos de PRJ-04 §3 estão nos dois idiomas; slugs de runbook batem com os arquivos de `Arch/Runbooks/Backend/` (io-conn-pool é a divergência declarada e correta). Goldens lidos (cpu.hot_path, mem.leak, io.conn_pool_starvation, conc.deadlock, rt.sched_latency, conc.mutex_contention, mem.alloc_churn, io.n_plus_one, cpu.busy_loop, conc.thread_creation, nos dois idiomas): texto humano, fiel à evidência, sem palavra de certeza em confiança baixa/média, números por idioma corretos ("1,2 GiB"/"1.2 GiB", "42%").

### Diferenças declaradas pelo implementador
- Slug `io-conn-pool`: aceita (PRJ-04 §3). Guias sem as seções "O que é/Como corrigir": aceita. R5: ver M2. `messages` e en-US sem revisão: pendência do owner.

### Testes, lint e validadores (rodados no worktree)
- `make build test lint archtest doc-check acervo-check coverage-check`: exit 0 (lint "0 issues"; doc-check ok; check_ids OK; check_order OK; check_tarefas 56/56; coverage-check 100,0%).
- `go vet ./...` limpo; `gofmt -l .` vazio; `go mod tidy && go mod verify` sem diff ("all modules verified"), `go 1.26.0`.
- `go test -race -timeout 30s -cover ./report/... -count=1`: ok, 100,0% (antes e depois da correção B2).

### Documentação do código (AGENTS.md §7, inglês)
Cabeçalho de arquivo, comentários godoc em inglês em todo exportado e função com regra; `make doc-check` e lint ok. Sem pendência.

### Commits novos desta revisão
- `dc4a368` BE-F0-009: value rejeita NaN e infinito na evidência (+ TestValueNonFinite).

### Sem conferência
Revisão de en-US por falante nativo; textos de `messages`; conteúdo integral dos 44 goldens (lidos 10 códigos x 2 idiomas, os demais por amostragem dos modelos); verificação de que a unidade real de cada detector coincide com a amostra (depende das tarefas de detector).
