# Code Review — PR #34

**PR:** [BE-F1-016: mutation testing diário com gate nos detectores](https://github.com/fsvxavier/gopherscope/pull/34)
**Merge:** `feat/BE-F1-016` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 01:35:41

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

### [M1] Gate nao bloqueia detector cujos mutantes ficam todos NOT COVERED ou TIMED OUT  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `tools/mutation/gate.sh:53-54 · tools/mutation/run.sh:71-72`

**📋 Descrição**

Quando KILLED+LIVED de um pacote de detector/** e 0, mas ha mutantes NOT COVERED ou TIMED OUT, gate.sh imprime 'sem mutantes (nao bloqueia)' e sai 0. O mesmo vale para o JSON vazio que run.sh descarta.

**💥 Impacto**

Se a cobertura quebrar (go test falhando no worker, build tag, pacote que passa a nao ter teste), o pacote vira 100% NOT COVERED e o job diario fica verde: o gate perde o sentido justamente quando os testes sumiram. Nao ocorre hoje (todo pacote tem mortos+sobreviventes).

**🔁 Como reproduzir**

Montar um JSON com detector/cpu com 5 mutantes NOT COVERED e nenhum KILLED/LIVED; bash tools/mutation/gate.sh <json> 0.80 sai 0.

**✅ Exemplo de correção**

```
Em gate.sh, quando total == 0 e (nao_cobertos + tempo_esgotado) > 0 em pacote bloqueante, tratar como ABAIXO DO PISO (ou exigir pelo menos um mutante contado). Pacote sem nenhum mutante (detector/rt) continua fora da tabela e nao bloqueia.
```

**🧪 Testes de regressão**

Caso novo em gate_test.sh e JSON em testdata/ com so NOT COVERED: espera saida 1.

**🔎 Validação**

Leitura do codigo e da logica de contagem; nao executado com JSON sintetico neste review (o comportamento segue direto das linhas 47-54).

---

## 🔵 Baixo (4)

### [B1] Prova negativa nao derruba o gate a 0,80: divergencia aceitavel, mas nao registrada na tarefa nem no ADR  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-016.md (Verificacao, 'Prova negativa') · PR #34 corpo`

**📋 Descrição**

O roteiro diz que apagar o teste do limiar exato faz o gate de detector/cpu cair. Reproduzido: removidos TestHotIdleBoundary, TestHotSeverityBoundary e TestHotCumBoundary, o pacote cai de 0,97 para 0,96 (mutantes LIVED novos em hotpath.go:201:12 e :210:11) e o gate segue 'ok'. Um piso por pacote de 80% com ~70 mutantes tolera ate ~13 sobreviventes; o mecanismo so aparece com piso proximo da eficacia real.

**💥 Impacto**

O criterio do roteiro nao e literalmente verificavel; o texto da tarefa continua prometendo o que o gate nao faz, e a divergencia so esta no corpo do PR.

**🔁 Como reproduzir**

Apagar os tres testes em hotpath_test.go e rodar make mutation PKG=./detector/cpu/ (copia em scratchpad; 16 TIMED OUT por cache frio nessa rodada, nao afetam a conta).

**✅ Exemplo de correção**

```
Registrar a divergencia na linha de Status da tarefa ao concluir (a tarefa manda listar diferencas) e uma frase no ADR-0019 item 4: o piso vale por pacote, o mutante isolado e visto no relatorio JSON, nao pelo gate.
```

**🧪 Testes de regressão**

-

**🔎 Validação**

Reproduzido neste review. Avaliacao: divergencia aceitavel, pois o piso de 0,80 e do ADR-0019 e a prova com piso 0,97 mostra o mecanismo.

---

### [B2] Mutantes NOT COVERED e TIMED OUT de detector/** sem registro  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `detector/conc/stuck.go:36 e :152 · detector/ioint/nplus.go:149`

**📋 Descrição**

A nota de limites do ADR-0019 diz que nenhum sobrevivente ficou sem teste ou registro. Valido para LIVED (27 registrados, conferidos). Mas o JSON traz ainda: stuck.go:36:35 (ARITHMETIC_BASE em const de string, nao compila), stuck.go:152:44 (TIMED OUT, laco que nao termina: morto na pratica) e nplus.go:149:9 (dois NOT COVERED no 'return -1' de firstSQL, ramo que Match impede).

**💥 Impacto**

Sem efeito no piso (ficam fora da conta, como no gremlins), mas o leitor nao sabe que sao inofensivos.

**🔁 Como reproduzir**

make mutation PKG='./detector/...' e listar status != KILLED no mutantes.json.

**✅ Exemplo de correção**

```
Uma linha em cada comentario de equivalentes dizendo o motivo (const nao compila; laco infinito = morto; ramo inalcancavel).
```

**🧪 Testes de regressão**

-

**🔎 Validação**

Lido o codigo dos tres pontos.

---

### [B3] Comentarios novos em portugues, contra a regra do README de godoc em ingles  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `detector/detector_test.go:635-646 · detector/conc/*_test.go · detector/mem/*_test.go · detector/cpu/busyloop_test.go:136-140 · detector/ioint/nplus_test.go:270-273`

**📋 Descrição**

README.md (Idioma da documentacao do codigo) fixa comentarios godoc em ingles. Os blocos de mutantes equivalentes e varias mensagens de t.Errorf sao em pt-BR, e varios comentarios de teste misturam as duas lnguas.

**💥 Impacto**

Inconsistencia de idioma; sem efeito funcional (make doc-check passa).

**🔁 Como reproduzir**

grep -rn 'Mutante.*equivalente' detector --include=*_test.go

**✅ Exemplo de correção**

```
Traduzir os blocos de equivalentes para ingles.
```

**🧪 Testes de regressão**

-

**🔎 Validação**

Leitura. Nao corrigido: sao ~11 blocos, melhor feito pelo autor.

---

### [B4] Arquivos fora de 'Arquivos:' e relatorio de analysis/** nao anexado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (Sonnet 5.5)
- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-016.md (Arquivos, Aceite) · PR #34`

**📋 Descrição**

A tarefa diz 'Nenhum outro arquivo', mas o PR cria tools/mutation/run.sh, gate_test.sh e testdata/*.json (necessarios: o Passo 1 pede gate_test.sh e dois JSON, e o gremlins so percorre um diretorio por vez, ADR-0019 nota). O Aceite pede o relatorio de analysis/** anexado a entrega; o corpo do PR traz os numeros de detector/** e so o limite (b) do ADR para analysis.

**💥 Impacto**

Documental.

**🔁 Como reproduzir**

Comparar git diff --stat com 'Arquivos:'.

**✅ Exemplo de correção**

```
Citar na entrega a diferenca (run.sh, gate_test.sh, testdata) e anexar a tabela de analysis/** (make mutation PKG=./analysis/...).
```

**🧪 Testes de regressão**

-

**🔎 Validação**

Nao rodei analysis/** (varios minutos e muitos timeouts, segundo o ADR).

---


## ❌ Descartados (falsos-positivos)

### [D1] run.sh: retry por panic temporario mascara falha real

- **Área:** `tools/mutation/run.sh:46-55`

**Motivo:** Descartado: a segunda falha encerra com exit 1 e o JSON do pacote e zerado antes (linha 44). So uma falha transitoria que passa na segunda tentativa e recuperada; falha real de teste falha duas vezes.

---

### [D2] mutation.yml: actions fixadas por tag, nao por SHA

- **Área:** `.github/workflows/mutation.yml:37-50`

**Motivo:** Descartado: mesmas tags (checkout v7.0.1, setup-go v7.1.0, upload-artifact v7.0.2) de ci.yml; permissions contents: read, timeout 90 min e gremlins@v0.6.0 conferidos.

---

### [D3] Mutantes equivalentes classificados errado

- **Área:** `detector/**`

**Motivo:** Descartado: 12 dos 27 lidos no codigo mutado (merge.go 34/37/50-62, chanblock 135, conc/leak 268, mem/leak 145/191/241, mem/churn 98, mem/patterns 206, nplus 75/79, threads 84, busyloop 110, stuck 189); todos equivalentes sob invariantes reais (posto injetivo, guardas anteriores, indices >0). Nenhum mutante real escondido. Os que dependem de invariante (threads.go:84 panicaria com Values vazio; locOf com '.x') sao so equivalentes no dominio real.

---


---

## Verificações executadas (worktree `feat/BE-F1-016`, head `1f91c61`)

| Comando | Resultado |
| --- | --- |
| `make build test lint archtest doc-check` | verdes (lint: 0 issues; doc-check: ok) |
| `make acervo-check` | OK: 60 IDs / 58 tarefas / 58 arquivos de tarefa |
| `make coverage-check` | cobertura 99,5% (limiar 98%) |
| `make mutation-test` | ok TestGatePass, TestGateFail, TestGateFailEficacia, TestGateScope, TestGateUso |
| `make mutation PKG=./detector/cpu/` | Killed 67, Lived 2, eficácia 97,10%; gate ok |
| `make mutation PKG='./detector/...'` | detector 0,87 · conc 0,95 · cpu 0,97 · ioint 0,96 · mem 0,92 · rt sem mutantes; 27 LIVED, todos registrados |
| `actionlint .github/workflows/mutation.yml`, `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify` | limpos; go.mod e go.sum sem diferença |

## Conferência dos focos

- **Eficácia no gate:** `gate.sh` usa `Fraction(mortos, mortos+sobreviventes)`; TIMED OUT e NOT COVERED fora; bloqueia só `detector` e `detector/*`; exatamente 0,80 passa (ADR: piso ≥ 0,80). Confere com `report.go:237` do gremlins v0.6.0 (`-failfast` em `executor.go:228` também confirmado).
- **Sobreviventes equivalentes:** 12 dos 27 lidos no código mutado; nenhum mutante real escondido (D3).
- **Testes novos:** são de limiar exato e de evidência (matam o mutante); `TestNPlusZeroProfile` mata `total <= 0 → < 0`.
- **Prova negativa:** B1.
- **Ferramenta fora do go.mod:** confirmado.
- **Godoc/cabeçalhos:** `make doc-check` ok; idioma em B3.

## Veredito

**Aprovado com ressalvas.** M1 deve ser tratado (ou registrado) antes de o gate virar a única defesa; B1 a B4 são documentais.
