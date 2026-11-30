# Code Review — PR #88

**PR:** [fix: lacunas da auditoria F0–F4 (sessão do Run, testes da BE-F1-015, NEXT_STEPS, docs/cli, folga de 30 s)](https://github.com/fsvxavier/gopherscope/pull/88)
**Merge:** `fix/auditoria-f0-f4` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-30 10:47:18

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **6**.

---

## 🟡 Médio (1)

### [M1] Saídas gravadas de examples/*/output ficam desatualizadas pela correção de Run  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco 5 (examples/*/output)
- **Área:** `examples/*/output/report.json (34 dos 35 exemplos) · gopherscope.go:230-236`

**📋 Descrição**

A correção faz Run preencher Session.Steps, Session.Rates e Session.MainModule. Todos os exemplos que gravam o relatório por uma sessão viva (todos, exceto analyze-offline, que usa Analyze) têm gravados steps=null, main_module="" e mem_profile_rate_bytes=0. O PR não regravou nenhum (RFC-0016 §5 R5: a saída gravada muda só pelas medidas, e deve ser regravada quando elas mudam).

**💥 Impacto**

Quem lê examples/*/output/report.json ou report.html vê uma sessão sem passos, sem taxas e sem módulo principal, o que contradiz o que a biblioteca passa a produzir e o que docs/cli* e DER-02 §2 descrevem. Nenhum teste falha, porque nenhum teste compara a saída gravada com a gerada.

**🔁 Como reproduzir**

cd examples/chi && go build -trimpath -o /tmp/chi . && /tmp/chi -record /tmp/chi-out; compare session de output/report.json com /tmp/chi-out/report.json: main_module "" -> "example.com/gopherscope-examples/chi"; steps null -> [{kind: cpu, duration_ns: 0, bytes: 0}]; mem_profile_rate_bytes 0 -> 524288.

**✅ Exemplo de correção**

```
make examples-record (ou bash tools/examples/record.sh <nome> por exemplo) e commitar output/ e output-fixed/. Opcional: no exampletest.Normalize, fixar também Rates e MainModule se for desejável que a regravação não dependa do módulo da máquina (hoje o módulo é o do exemplo, estável).
```

**🧪 Testes de regressão**

Teste em tools/examples/exampletest que regenere o relatório de um exemplo barato e compare a sessão normalizada com output/report.json (campos de máquina inclusive).

**🔎 Validação**

Reproduzido com o exemplo chi: diff da sessão mostra exatamente as três diferenças acima. Os demais exemplos têm a mesma assinatura (grep: 35 de 35 relatórios com steps null).

---

## 🔵 Baixo (5)

### [B1] Rates lidas por LastRates depois de a sessão soltar o slot  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco 1 (corrida de dados no LastRates)
- **Área:** `gopherscope.go:235 · collector/session.go:105-107`

**📋 Descrição**

Run chama s.coll.LastRates() depois de CollectWith retornar, isto é, com o slot da sessão já liberado (defer <-slot). Outra sessão do mesmo Runner (disparo automático, ou outra requisição) pode entrar no meio e executar setRates(Rates{}) na linha 107, ou gravar as taxas da sua própria janela. Não há corrida de dados (r.mu protege), mas o relatório pode sair com block_rate_ns e mutex_fraction de outra janela ou zerados.

**💥 Impacto**

Campo rates impreciso, só sob sessões quase simultâneas; a janela é de microssegundos e o relatório é só informativo.

**🔁 Como reproduzir**

Iniciar duas sessões em sequência rápida no mesmo Scope (uma com block/mutex, outra sem) e comparar rates da primeira; difícil de disparar de forma determinística.

**✅ Exemplo de correção**

```
Ler as taxas dentro da sessão: devolver Rates de CollectWith (ou chamar LastRates num hook Finished antes de soltar o slot) e usá-las em sessionOf.
```

**🧪 Testes de regressão**

Teste do collector que prove que o valor devolvido pela coleta é o da janela dela mesmo com uma segunda coleta logo depois.

**🔎 Validação**

Leitura de collector/session.go:105-107 e gopherscope.go:230-236. Não reproduzido empiricamente.

---

### [B2] TestRunFillsSession cobre só uma receita simples de heap  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 2 (testes provam o que dizem?)
- **Área:** `gopherscope_test.go:156-189`

**📋 Descrição**

O teste usa uma receita de um perfil (heap) e confere só Kind do passo e MemProfileRateBytes. Não confere Steps com Pair (dois retratos), com perfil pulado (Skipped), nem Rates.BlockRateNS e MutexFraction com uma receita de contenção.

**💥 Impacto**

A parte da correção que mapeia Skipped e as taxas de block/mutex não tem prova própria; uma regressão nelas passa.

**🔁 Como reproduzir**

Remover Skipped: r.Skipped de stepsOf (gopherscope.go:466) ou zerar rt.Block: pela leitura dos testes, nenhum teste do PR o exerce (não executado como mutação).

**✅ Exemplo de correção**

```
Acrescentar casos: receita Pair de heap (2 steps), receita block+mutex com Window curta (rates diferentes de zero), e kind pulado por max_profile_bytes (Skipped preenchido).
```

**🧪 Testes de regressão**

Os próprios casos acima.

**🔎 Validação**

Leitura do teste e do diff de gopherscope.go.

---

### [B3] Nome do TestAnalyzeOptionsFromBuildInfo promete mais do que prova  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 2
- **Área:** `gopherscope_test.go:267-282`

**📋 Descrição**

O teste compara Session.MainModule com analysis.MainModuleFromBuildInfo(), a mesma função que o código chama; prova a ligação do campo, não que analysis.Options recebe MainModule e MainPackage. A divergência está registrada com honestidade (comentário do teste e Status da BE-F1-015), e o PR a leva ao owner.

**💥 Impacto**

Cobertura do critério de RFC-0003 §5 R5 continua parcial; o nome sugere o contrário.

**🔁 Como reproduzir**

Pela leitura do teste, trocar o Options.MainPackage por "" não o quebra (não executado).

**✅ Exemplo de correção**

```
Renomear para TestRunSessionMainModule até existir a costura, ou criar a costura (campo de teste ou função não exportada que devolva as Options).
```

**🧪 Testes de regressão**

Teste que leia as Options montadas pelo Scope.

**🔎 Validação**

Leitura do teste e do Status em Arch/Plano/Backend/Tarefas/F1/BE-F1-015.md.

---

### [B4] docs/cli: faixa de uptime e forma de rates não conferem com a saída medida  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 4 (docs contra a saída real do CLI)
- **Área:** `docs/cli.md (Machine fields) · docs/cli.pt-BR.md · docs/cli.es-ES.md · Arch/RFC/RFC-0013-cli-offline.md §10.1`

**📋 Descrição**

Três execuções de `gopherscope analyze -format json` sobre hotpath.cpu.go1.27.pprof (go1.27.4) deram uptime_ns de 7,94, 8,03 e 7,75 ms; o texto diz 9 a 15 ms. rates sai como objeto com três zeros (block_rate_ns, mutex_fraction, mem_profile_rate_bytes), não "zero" solto. Os demais campos (go_version, gomaxprocs, num_cpu, main_module vazio, instance vazio, trigger cli, steps null) conferem.

**💥 Impacto**

Imprecisão pequena de documentação; o valor de uptime depende da máquina.

**🔁 Como reproduzir**

gopherscope analyze -format json analysis/testdata/hotpath.cpu.go1.27.pprof | jq .session

**✅ Exemplo de correção**

```
Escrever "alguns milissegundos (7 a 15 ms medidos)" e "objeto com os três campos em zero".
```

**🧪 Testes de regressão**

Nenhum necessário (documentação).

**🔎 Validação**

Saída real do CLI construído da branch.

---

### [B5] Folga do limite de 30 s da raiz com a tag integration é de ~7 s  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco 3 (estabilidade das janelas)
- **Área:** `integration_test.go (pacote raiz, tag integration)`

**📋 Descrição**

Em três rodadas com -race, o pacote raiz levou 23,3 s, 23,1 s e 23,2 s de 30 s; detector/mem 16,5 s e auth-prefix 17,0 s. As janelas reduzidas não enfraqueceram asserção nenhuma e as nove rodadas passaram, mas a raiz tem a menor folga das três.

**💥 Impacto**

Em CI mais lento, o -timeout 30s da raiz é o primeiro a estourar.

**🔁 Como reproduzir**

go test -race -timeout 30s -count=1 -tags=integration .

**✅ Exemplo de correção**

```
Se o CI ficar lento, reduzir a janela de leakmap (1,5 s) com PairGap proporcional ou dividir o pacote; hoje não é necessário.
```

**🧪 Testes de regressão**

Não se aplica.

**🔎 Validação**

Saída medida: 23.297s, 23.147s, 23.217s.

---


## ❌ Descartados (falsos-positivos)

### [D1] Schema de relatório alterado

- **Área:** `gopherscope.go:228-236`

**Motivo:** Nenhum campo novo: Steps, Rates e MainModule já existiam em report.Session (report/report.go). make apicheck confere (11 módulos) e a v1 fica intacta.

---

### [D2] CLI offline mudou

- **Área:** `gopherscope.go`

**Motivo:** A mudança está em Scope.session (caminho do Run). A saída do CLI medida tem main_module vazio, steps null e rates zero, como antes.

---

### [D3] Divergências da BE-F1-015 omitidas ou maquiadas

- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-015.md`

**Motivo:** TestRunCanceled (sem relatório parcial), TestWrappedErrors (prefixo gopherscope: run:, sem collector:) e TestAnalyzeOptionsFromBuildInfo (parcial) estão descritos no comentário do teste e no Status, de forma coerente com o código.

---

### [D4] Asserções enfraquecidas pela redução das janelas

- **Área:** `detector/mem/samples_test.go · examples/auth-prefix/example_test.go`

**Motivo:** Só Window e PairGap mudaram (1,5 s para 1 s; 0,5 s para 0,4 s; 2s para 1s no corpo do POST); nenhuma asserção foi tirada. Três rodadas consecutivas verdes.

---

### [D5] Referência ADR-0006 §8 em BE-F4-003

- **Área:** `Arch/Plano/Backend/Tarefas/F4/BE-F4-003.md`

**Motivo:** ADR-0006 §8 não existe; RFC-0012 §5 R8 diz que o disparo automático é a segunda exceção e o gravador de voo a primeira. A troca está correta.

---


## Verificações e veredito

PR 88, branch fix/auditoria-f0-f4, head c47d61a (merge de develop e49b7d8). Tarefa: BE-F1-015 (correção de auditoria). Skills: /anti-hallucination (`.claude/skills/anti-hallucination/SKILL.md`) e `.claude/skills/pr-review/SKILL.md`.

| Verificação | Resultado |
|---|---|
| `go test -race -timeout 30s -count=1 -tags=integration .` x3 | ok 23,30 s, 23,15 s, 23,22 s |
| `go test ... -tags=integration ./detector/mem/...` x3 | ok 16,60 s, 16,53 s, 16,54 s |
| examples/auth-prefix `go test -race -timeout 30s` x3 | ok 17,07 s, 17,10 s, 16,96 s |
| make lint, coverage-check (98,7%), apicheck (11 módulos), archtest, doc-check, acervo-check | todos verdes |
| Os 35 exemplos (build, vet, `go test -race -timeout 30s`) e `./tools/examples/...` | todos ok |
| CLI offline (`analyze -format json`, 3 execuções) | trigger cli, main_module vazio, steps null, rates zero: inalterado |
| Documentação do código (§7) | sem lacuna nos arquivos alterados (`make doc-check` ok) |

Conferência da mudança de produção: Steps, Rates e MainModule já existem em `report.Session` (DER-02 §2); nenhum campo novo, esquema v1 intacto (`make apicheck`). A corrida de dados no LastRates não existe (mutex), mas há leitura tardia (B1).

Divergências registradas pelo PR (TestRunCanceled, TestWrappedErrors, TestAnalyzeOptionsFromBuildInfo): honestas, coerentes com o código.

Não conferido: mutação dos testes (B2 e B3 são por leitura); `make examples` rodado por exemplo, não pelo alvo único.

**Veredito: aprovado com ressalvas.** Tratar M1 (regravar `examples/*/output` com `make examples-record`) antes do merge ou registrá-lo; B1 a B5 podem ficar registrados.
