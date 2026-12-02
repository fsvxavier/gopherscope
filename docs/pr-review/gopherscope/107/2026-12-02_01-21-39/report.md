# Code Review — PR #107

**PR:** [BE-F5-015: tarefa para reduzir a CPU por sessao do resumo do trace](https://github.com/fsvxavier/gopherscope/pull/107)
**Merge:** `plan/BE-F5-015` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 01:21:39

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **6**.

---

## 🟡 Médio (3)

### [M1] Meta de -25% em sec/op provavelmente inatingivel em gcheavy.trace (parte alvo ~23% do Summarize)  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco: meta mensuravel e realista
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-015.md:62-68 (Aceite) · tracex/tracex_benchmark_test.go:31`

**📋 Descrição**

O Aceite exige sec/op -25% e allocs/op -50% em BenchmarkSummarize e em Megabyte/{serial,gcheavy}, todos com p<0,05. A meta vem do perfil de 19 amostras da carga HTTP (waitKey 42%), mas os benchmarks do aceite tem outra proporcao. Perfil de CPU rodado neste review sobre o codigo atual da branch (develop, ainda sem a BE-F5-014), -benchtime=100x, uma rodada cada, maquina com load ~2: BenchmarkSummarize: tableWait 36% (waitKey 36%) + copyFrames 5% = ~41% do summarize; Megabyte/serial: tableWait 36% + copyFrames 10% = ~46%; Megabyte/gcheavy: tableWait 15,8% (waitKey 13,8%) + copyFrames 7,4% = ~23% do summarize. Para cortar 25% do tempo, o mecanismo teria de eliminar mais de 100% da parte alvo em gcheavy (salvo ganho indireto de GC por menos alocacao, nao medido).

**💥 Impacto**

A tarefa pode chegar ao fim do Passo 6 com o aceite reprovado em gcheavy mesmo com a implementacao correta, e a unica saida prevista (Lacuna) cobre so a parte <30% da linha de base, sem dizer em qual benchmark.

**🔁 Como reproduzir**

go test -run '^$' -bench 'SummarizeMegabyte/gcheavy' -benchtime=100x -cpuprofile cpu.out -o t.test ./tracex; go tool pprof -top -cum -unit=ms t.test cpu.out | grep -E 'tracex.summarize|tableWait|copyFrames'

**✅ Exemplo de correção**

```
No Aceite: trocar 'em todos os Summarize*' por meta por benchmark derivada da parte medida no Passo 1 (ganho esperado <= parte alvo x fracao eliminada), ou manter -25% so em serial e BenchmarkSummarize e exigir em gcheavy 'queda de sec/op estatisticamente significativa e allocs/op -50%'. Registrar na tarefa que a meta de sec/op e do conjunto (geomean do benchstat) se essa for a intencao.
```

**🧪 Testes de regressão**

Nao se aplica a codigo; o gate e o proprio benchstat do Passo 6 com os numeros do Passo 1 por benchmark.

**🔎 Validação**

Medido neste review (pprof, uma rodada por benchmark, codigo anterior a BE-F5-014). Indicativo, nao definitivo: o Passo 1 da tarefa refaz a medicao com count=10. allocs/op -50% e plausivel (waitKey chama Fprintf com boxing de int por quadro, Builder cresce varias vezes, copyFrames faz growslice por espera).

---

### [M2] Lacuna com parada de 30% e incoerente com a meta de -25% e ambigua quanto ao benchmark  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco: coerencia da Lacuna
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-015.md:30-31 (Lacuna) e Passo 1 · Arch/Plano/Backend/next_steps/F5.md:200`

**📋 Descrição**

Se waitKey+tableWait+copyFrames somam exatamente 30% do Summarize, reduzir 25% do total exigiria eliminar ~83% dessa parte; tableWait ainda faz o lookup no mapa e copyFrames continua na entrada nova, entao o piso real e maior que zero. Um limiar de 30% deixa passar casos em que a meta nao fecha (ver M1: gcheavy 23% pararia, mas um caso de 32% passaria e tambem nao fecharia). Alem disso a Lacuna nao diz se o limiar vale por benchmark, pelo pior caso ou por uma media dos tres.

**💥 Impacto**

A parada protege pouco: a decisao de seguir ou parar fica subjetiva, e o executor pode seguir com um caso que nao fecha ou parar por um benchmark so.

**🔁 Como reproduzir**

Leitura da Lacuna e do Passo 1: o texto fala 'no Summarize' sem nomear BenchmarkSummarize, serial ou gcheavy.

**✅ Exemplo de correção**

```
Reescrever a Lacuna: 'Para cada benchmark do Aceite, calcule p = (waitKey+tableWait+copyFrames)/Summarize. A meta de sec/op daquele benchmark e no maximo 0,8 x p (o resto e custo de lookup e de decodificacao). Se o 0,8 x p ficar abaixo de 25% em algum benchmark, leve ao orquestrador a meta por benchmark antes de implementar.' Alinhar o bloco de next_steps/F5.md.
```

**🧪 Testes de regressão**

Nao se aplica; e regra de planejamento. O check_tarefas.py confere so a estrutura.

**🔎 Validação**

Aritmetica da propria tarefa (30% parte alvo, 25% meta) mais as fracoes medidas em M1.

---

### [M3] Passo 5.3 (chave em openWait/readyWait) contradiz o Passo 5.1 ('string so na entrada nova') e pode impedir o allocs/op -50%  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco: desenho e aliasing
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-015.md:51-53 · tracex/summary.go:194-210,313-317,393-405`

**📋 Descrição**

O Passo 5.1 manda montar a chave num []byte de rascunho e criar a string so na entrada nova da tabela. O Passo 5.3 manda guardar 'a chave ja montada' em openWait e readyWait para addRunnable reaproveitar. Essas structs vivem entre eventos (a goroutine fica bloqueada ou pronta por varios eventos), logo guardar a chave exige uma string (alocacao a cada bloqueio, mesmo em espera ja existente) ou uma copia do []byte (idem). O rascunho e sobrescrito pelo evento seguinte, entao nao pode ser guardado por referencia, e a tarefa nao diz qual das duas opcoes vale. Como a chave de runWaits para uma passagem de espera para pronta e identica a de waits (mesmo reason e mesma pilha), existe saida sem alocacao por evento (por exemplo, guardar em openWait/readyWait a string que ja e a chave do mapa waits, obtida na criacao da entrada), mas ela nao esta descrita.

**💥 Impacto**

Executor Haiku pode implementar 5.3 com uma alocacao por bloqueio, perdendo parte do ganho de allocs/op do 5.1/5.2 e levando o -50% ao limite, ou introduzir aliasing do rascunho (a prova negativa do TestScratchNoAliasing cobre so Wait.Stack e readyWait.stack, nao a chave).

**🔁 Como reproduzir**

Ler os Passos 5.1 e 5.3 em conjunto com openWait/readyWait de tracex/summary.go.

**✅ Exemplo de correção**

```
Acrescentar ao 5.3: 'a chave guardada em openWait/readyWait e a string do mapa a.waits (a mesma alocada na entrada nova), nunca o rascunho; para espera ja existente nenhuma string nova e criada. Se isso exigir um mapa extra de chaves, pare e leve ao orquestrador (RFC-0008 §3: nenhum mapa novo guarda exptrace.Stack)'. Estender TestScratchNoAliasing para conferir a chave guardada depois de um segundo evento.
```

**🧪 Testes de regressão**

TestScratchNoAliasing estendido (chave guardada intacta apos segunda insercao); allocs/op do benchstat por benchmark.

**🔎 Validação**

Leitura de tracex/summary.go (openWait.w, readyWait, addRunnable usa tableWait(a.runWaits,...) com a chave recomputada hoje) e dos Passos 5.1 a 5.3.

---

## 🔵 Baixo (3)

### [B1] Contagens velhas depois do PR #105 (11 de 15, 71 de 75, BE-F5-010 listada como aberta) em README, PRD e CHANGELOG nos 3 idiomas  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: contagens consistentes
- **Área:** `README.md:7 · README.pt-BR.md:11 · README.es-ES.md:7 · PRD.md:123 · PRD.pt-BR.md:129 · PRD.es-ES.md:123 · CHANGELOG.md:23-24 · CHANGELOG.pt-BR.md:28-29 · CHANGELOG.es-ES.md:23-24`

**📋 Descrição**

Depois do merge de origin/develop (BE-F5-010 concluida), PLANO_STATUS.md tem 72 linhas de tarefa, 12 delas na F5. Os textos diziam 71 de 75 e 11 de 15, e ainda listavam a BE-F5-010 entre as abertas e no CHANGELOG ('F5 ainda aberta'). As abertas sao 014, 015 e 011.

**💥 Impacto**

Documentos da raiz contradiziam PLANO_STATUS.md e o acervo.

**🔁 Como reproduzir**

grep -nE '11 (of|de|das) .*15|71 (of|de|das)' README*.md PRD*.md CHANGELOG*.md

**✅ Exemplo de correção**

```
Corrigido neste review: 72 de 75, 12 de 15; lista das abertas sem BE-F5-010 nos 3 idiomas; CHANGELOG: 12 de 15 e sem a BE-F5-010 em 'F5 ainda aberta'.
```

**🧪 Testes de regressão**

Nenhum teste automatico cobre essas contagens; a BE-F5-011 as reescreve. Sugestao: conferir 'N de 75' contra PLANO_STATUS.md no check de acervo.

**🔎 Validação**

grep -cE '^\| BE-F[0-9]-[0-9]+ \|' PLANO_STATUS.md = 72; idem BE-F5 = 12; next_steps.md/roadmap.md ja dizem 75 tarefas e 135 pd (validadores OK).

---

### [B2] Motivo da tarefa: decodificacao e ~32% (60 ms) do perfil, nao ~42%; o .pprof citado nao esta versionado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: conferir ~95 ms e §7.4 do docs/overhead.md
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-015.md:13 · docs/overhead/diag/cpu-01-session-focus.txt`

**📋 Descrição**

docs/overhead.md §7.4 (linha 233) confere: 190 ms sob pacedLoop, ~95 ms por sessao, 2 sessoes; waitKey 80 ms (42%), Fprintf 40 ms, Builder.WriteString 40 ms, growslice 30 ms. Mas ReadEvent esta em 60 ms (32%), nao 42%. O arquivo cpu-01-uso-trace.pprof citado como fonte e barrado pelo .gitignore (*.pprof); so o .txt esta no repositorio.

**💥 Impacto**

Numero errado na justificativa e fonte inexistente para quem clona o repositorio.

**🔁 Como reproduzir**

sed -n 8,46p docs/overhead/diag/cpu-01-session-focus.txt; git check-ignore -v docs/overhead/diag/cpu-01-uso-trace.pprof

**✅ Exemplo de correção**

```
Corrigido neste review: '~32% (60 ms)' e nota de que o .pprof e ignorado e vale o .txt.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Leitura direta do .txt e do .gitignore.

---

### [B3] Bloco da tarefa em next_steps/F5.md com Fora de escopo menos completo que o arquivo de execucao  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: Fora de escopo e AGENTS.md §1.6 (o bloco vale)
- **Área:** `Arch/Plano/Backend/next_steps/F5.md:201`

**📋 Descrição**

O bloco, que prevalece sobre o arquivo, nao listava maxStackFrames, topWaitCount, identificador exportado novo, pre-dimensionar mapas sem evidencia nem o teste de alocacao fora do -race, que o arquivo lista.

**💥 Impacto**

Divergencia entre bloco e arquivo; o bloco venceria e abriria espaco para escopo a mais.

**🔁 Como reproduzir**

Comparar a linha Fora de escopo do bloco e do arquivo.

**✅ Exemplo de correção**

```
Corrigido neste review: bloco alinhado ao arquivo.
```

**🧪 Testes de regressão**

check_tarefas.py nao compara esse campo; avaliar no futuro.

**🔎 Validação**

Diff entre os dois textos.

---


## ❌ Descartados (falsos-positivos)

### [D1] Dependencia para frente

- **Área:** `Arch/Plano/Backend/next_steps/F5.md:193,206`

**Motivo:** BE-F5-015 depende da 014 e a 011 da 015; check_order.py OK (75 tarefas, 74 dependencias); nenhuma outra tarefa depende de 014 ou de 011.

---

### [D2] Fora de escopo nao cobre janela e limites do RFC-0012

- **Área:** `BE-F5-015.md:72`

**Motivo:** Cobre janela de 5 s, max_trace_bytes, MaxTraceWindow (RFC-0012 §3) e R3/R9 (§5); conferido nos RFCs.

---

### [D3] Criterios de nao regressao insuficientes

- **Área:** `BE-F5-015.md Passo 7 e Aceite`

**Motivo:** Golden do Summary por trace gravado das duas versoes, make examples, record-check, apicheck, TestConstantMemory* e prova negativa cobrem o foco; golden exclui garbage e truncated, que ja tem testes proprios.

---


---

## Veredito e verificações

**Veredito: aprovado com ressalvas.** O desenho da tarefa, o Fora de escopo, a ordem e os critérios de não regressão estão corretos. As ressalvas M1 a M3 mexem no gate de aceite e no Passo 5.3 e devem ser tratadas pelo orquestrador antes de a BE-F5-015 ser executada. Os achados B1 a B3 foram corrigidos neste review (commit do relatório).

| Verificação | Resultado |
|---|---|
| `git merge origin/develop` | feito (PR #105 incluído); sem conflito |
| `make acervo-check` | OK: 65 IDs, 75 tarefas, 74 dependências, 75/75 arquivos de tarefa |
| `make doc-check` | ok |
| `go test -race -timeout 30s ./internal/archtest/` | ok (inclui `TestNoTODOInPublicDocs`) |
| Contagens | 72 de 75 concluídas, 12 de 15 na F5, abertas 014, 015 e 011: corrigidas em README, PRD e CHANGELOG (3 idiomas); acervo já estava certo (75 tarefas, 135 pd) |
| ~95 ms e `docs/overhead.md` §7.4 | conferem (190 ms / 2 sessões, linha 233); corrigido ~42% para ~32% da decodificação |

Sem conferência: `make examples`, `record-check`, `apicheck`, `lint` e `cover-check` (a tarefa não muda código); benchstat (o perfil de M1 é de uma rodada por benchmark, sobre código sem a BE-F5-014); fidelidade natural dos três idiomas lida por amostra, sem revisor nativo.
