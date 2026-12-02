# Code Review — PR #105

**PR:** [BE-F5-010: p99 do trace investigado](https://github.com/fsvxavier/gopherscope/pull/105)
**Merge:** `feat/BE-F5-010` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 00:18:16

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (2)

### [M1] Perfis e logs de sessão que sustentam H1/H2 e o atípico não estão versionados  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão: afirmação de causa sem perfil; Aceite: método e dados versionados
- **Área:** `docs/overhead.md §7.4 (Profiles, Hypotheses, Sessions) · Arch/RFC/RFC-0008-execution-trace.md §10.1`

**📋 Descrição**

Os números de 95 ms por sessão, 13,1 s contra 12,8 s de CPU, 0,5% do diff e 84-85% de chanrecv2 vêm da rodada de diagnóstico com -profile, e a duração de sessão de 5,07 a 5,09 s vem do log stderr. Nenhum desses arquivos está em docs/overhead/ (só os 5 JSON e .md). O revisor não pôde conferir nenhum desses números.

**💥 Impacto**

A hipótese H1 ('não confirmada') e H2 ficam não reproduzíveis a partir do repositório; o aceite pede perfil e dados versionados.

**🔁 Como reproduzir**

ls docs/overhead: só uso-trace-r1..r5.json/.md; grep por .pprof não acha perfil da rodada de diagnóstico.

**✅ Exemplo de correção**

```
Gravar docs/overhead/uso-trace-diag.txt com a saída de go tool pprof -top e -diff_base dos perfis, e o log das 20 sessões (ou os .pprof, se pequenos).
```

**🧪 Testes de regressão**

make acervo-check continua verde; sem teste de código.

**🔎 Validação**

Leitura do diretório e do diff do PR; os números do doc são coerentes entre si e com os JSON, mas os de perfil ficam sem conferência.

---

### [M2] A queda de +32,3% para +1,9% não é atribuída a método ou a máquina, e não houve rodada de controle  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Pergunta (a) do pedido
- **Área:** `docs/overhead.md §7.4 (Also not reproduced) · Arch/Projeto/PRJ-09_OPERACAO_E_CUSTO_DE_COLETA.md §2`

**📋 Descrição**

A §7.1 antiga tinha deriva de +43% e +67% (r1, r2) e o +32,3% da r3 estava com deriva de -5% medida só entre início e fim do lote, com uma base única, o que não vê excursão no meio. As cinco rodadas novas têm deriva de 0,68 a 3,94% e a base vizinha de cada fase. Sem rodada com o método antigo hoje, não se separa método de estado da máquina. O texto dizia só 'não reproduzido', sem dizer isso.

**💥 Impacto**

O leitor pode entender que a ordem alternada 'resolveu' o +32%. O que está provado é que, com deriva controlada, o p99 não passa de +3,0% em 10 sessões de trace. Piso de detecção: a base varia 1 a 4% entre segmentos da mesma rodada.

**🔁 Como reproduzir**

Comparar bases da r4: 1,650 (uso-cpu) e 1,684 ms (uso-trace); deriva r2 3,94%.

**✅ Exemplo de correção**

```
Corrigido pelo revisor: frase nos três idiomas dizendo que não houve rodada de controle e que a diferença pode vir do método ou do estado da máquina. Opcional: uma rodada com -interleave=false para fechar.
```

**🧪 Testes de regressão**

Não se aplica; make doc-check e acervo-check verdes.

**🔎 Validação**

Dados de uso-trace-r1..r5.json e da §7.1 conferidos por script. Rodada de controle não rodada (fora do pedido de remedir).

---

## 🔵 Baixo (3)

### [B1] Teste de TestDriftRejected cobre só markDrift; a fiação em measure e merge não era testada  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Pergunta (c)
- **Área:** `tools/overhead/main_test.go:60-75 · tools/overhead/main.go measure`

**📋 Descrição**

Se measure deixasse de preencher BaselineStart (i==0) ou de chamar markDrift, nenhum teste falharia (o smoke não confere deriva). TestMergeSkipsDiscarded cobre o merge.

**💥 Impacto**

Regressão silenciosa: deriva sempre 0 ou +Inf, rodadas ruins contadas.

**🔁 Como reproduzir**

Remover markDrift(&res) em measure: a suíte do PR continua verde.

**✅ Exemplo de correção**

```
Corrigido pelo revisor: TestMeasureInterleaved, TestDriftEdges e TestCPUPerSessionMS.
```

**🧪 Testes de regressão**

go test -race -timeout 30s ./tools/overhead/... -count=1 -> ok.

**🔎 Validação**

Prova negativa: driftLimit=100 faz TestDriftRejected falhar; remover o continue de Discarded em merge faz TestMergeSkipsDiscarded falhar (revertido).

---

### [B2] Status 'Concluída' gravado no arquivo da tarefa antes da revisão; Passo 7 e PLANO_STATUS pendentes  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** AGENTS.md §5 (quem marca é o orquestrador depois da revisão)
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-010.md:3`

**📋 Descrição**

A linha de status diz Concluída, mas a revisão é desta rodada, o Passo 7 está desmarcado e PLANO_STATUS.md não tem a linha.

**💥 Impacto**

Estado do Plano à frente da revisão; sem efeito no código.

**🔁 Como reproduzir**

grep BE-F5-010 PLANO_STATUS.md retorna 0.

**✅ Exemplo de correção**

```
O orquestrador confirma o status e acrescenta a linha em PLANO_STATUS.md depois do veredito.
```

**🧪 Testes de regressão**

check_tarefas.py verde.

**🔎 Validação**

Leitura do arquivo e do PLANO_STATUS.md.

---

### [B3] SetBlockProfileRate fica ligado depois de measure e o log por sessão roda dentro da fase medida  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Leitura do diff
- **Área:** `tools/overhead/main.go measure (SetBlockProfileRate) · pacedLoop (log.Printf)`

**📋 Descrição**

Só com -profile, a taxa de bloqueio não é devolvida a 0; o log.Printf de cada sessão ocorre no fim da sessão, dentro da fase. Efeito desprezível (uma linha a cada 5 a 30 s) e a ferramenta é um processo de vida curta; as cinco rodadas não usam -profile.

**💥 Impacto**

Nenhum nas rodadas medidas.

**🔁 Como reproduzir**

Ler o código.

**✅ Exemplo de correção**

```
defer runtime.SetBlockProfileRate(0) quando cfg.profile != "".
```

**🧪 Testes de regressão**

Não necessário.

**🔎 Validação**

Leitura do código; rodadas sem -profile conforme o doc e o comando em §7.4.

---


## ❌ Descartados (falsos-positivos)

### [D1] Mediana por rodada (-0,0%) contra +1,9% do -merge

- **Área:** `docs/overhead*.md §7.4`

**Motivo:** O doc dá as duas leituras e diz qual é cada uma; a tarefa pede o -merge (Verificação); ambas ficam muito abaixo de 10%.

---

### [D2] 27 000 requisições por fase seriam poucas para o p99

- **Área:** `uso-trace-r*.json`

**Motivo:** Cerca de 270 amostras na cauda; requests está em baseline e with_session de cada fase e em baseline_start e baseline_end; as 10 sessões de trace cobrem cerca de 11% das requisições.

---

### [D3] Deriva calculada diferente da tarefa

- **Área:** `tools/overhead/main.go markDrift`

**Motivo:** É |p99 fim / p99 início - 1| * 100 entre a primeira e a última base, descarte acima de 5%, como o bloco de next_steps/F5.md.

---

### [D4] Passo 5 pulado

- **Área:** `collector/, tracex/`

**Motivo:** O perfil mostra a CPU na análise (readTrace, Summarize, detector.Run), sem efeito de p99 além do ruído; a tarefa manda mudar código só se o perfil apontar custo que importe, e a decisão ficou com o owner no doc. Aceitável, condicionada a M1.

---


---

## Complemento da revisão (AGENTS.md §5)

**Revisado:** PR #105, branch `feat/BE-F5-010`, tarefa BE-F5-010 (bloco de `next_steps/F5.md`).

**Veredito: aprovado com ressalvas.** M1 e M2 ficam para o owner (M2 recebeu texto corrigido nos três idiomas).

**Skills lidas por inteiro:** anti-hallucination, pr-review, go-performance-evidence (+ references/measurement.md), go-benchmark-pprof (+ references/method.md); golang-testing lida só pelos cabeçalhos e pelas seções de benchmark, timeouts e table-driven.

**Verificações (worktree):**
- `go test -race -timeout 30s ./tools/overhead/... -count=1` -> ok (antes e depois dos testes acrescentados).
- `go run ./tools/overhead -merge r1..r5` -> uso-trace: p99 1,63 -> 1,66 ms, +1,9%; uso-cpu -1,4%; CPU por sessão uso-trace 55 ms, faixa -354..+224. Reproduz o doc.
- `make lint`, `make doc-check`, `make acervo-check` -> verdes.
- Prova negativa: `driftLimit = 100` -> `TestDriftRejected` falha (deriva 12,5% não descartada); sem o descarte em `merge` -> `TestMergeSkipsDiscarded` falha. Código revertido.
- Amostra: as cinco rodadas não foram medidas de novo; os JSON foram só lidos (deriva 0,68 a 3,94%, `requests` ~27 000 por segmento, `discarded` false nas cinco).

**Correções feitas pela revisão:** `TestMeasureInterleaved`, `TestDriftEdges`, `TestCPUPerSessionMS` em `tools/overhead/main_test.go`; frase de controle ausente em `docs/overhead{,.pt-BR,.es-ES}.md` §7.4.

**Documentação do código (§7):** cabeçalhos e godoc dos símbolos novos presentes; `make doc-check` ok. Paridade dos três idiomas de §7.4: 37 linhas acrescentadas em cada, mesmos números.

**Sem conferência:** perfis de CPU e de bloqueio da rodada de diagnóstico (95 ms por sessão, 13,1 e 12,8 s, 0,5%, 84-85%) e logs de sessão (5,07-5,09 s): não estão no repositório.
