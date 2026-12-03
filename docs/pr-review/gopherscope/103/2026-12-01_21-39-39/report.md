# Code Review — PR #103

**PR:** [BE-F5-009: documentar os dashboards e a stack em três idiomas](https://github.com/fsvxavier/gopherscope/pull/103)
**Merge:** `feat/BE-F5-009` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 21:39:39

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (1)

### [M1] Os três README dizem que `make live-dashboards` não mexe na stack subida à mão, mas as portas são fixas e o alvo falha com ela no ar  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: nenhum comando que não funcione / fatos conferidos
- **Área:** `examples/dashboards/README.md:53 · examples/dashboards/README.pt-BR.md:53 · examples/dashboards/README.es-ES.md:53 · examples/dashboards/README.md:133 (Limits)`

**📋 Descrição**

A seção 'Live test' afirma que o alvo sobe uma stack separada, com o projeto Compose `gs-f5-008-live`, e 'não toca' a stack iniciada à mão. O projeto é outro, mas o compose.yaml fixa as portas 3000, 3100, 3200, 4317, 4318 e 9090 em 127.0.0.1, e a própria seção Limits diz que duas stacks no mesmo host colidem. Quem seguiu a seção 'Start the stack' e depois roda `make live-dashboards` leva erro de porta.

**💥 Impacto**

O mantenedor lê que pode rodar o teste ao vivo com a stack manual no ar, o comando falha depois de `make examples` (minutos) e de puxar imagens.

**🔁 Como reproduzir**

docker compose -f examples/dashboards/compose.yaml up -d --wait; docker compose -p gs-f5-008-live -f examples/dashboards/compose.yaml up -d  =>  'Bind for 127.0.0.1:9090 failed: port is already allocated' (reproduzido nesta revisão; cmd/up usa o mesmo compose.yaml).

**✅ Exemplo de correção**

```
Trocar '(it does not touch the stack you started by hand)' por 'Stop the stack you started by hand first (`down -v`): both use the same fixed ports.' e o equivalente em pt-BR e es-ES.
```

**🧪 Testes de regressão**

Os blocos de código não mudam, então a paridade segue verde; acrescentar ao readme_test uma checagem de que a seção Live test cita as portas fixas, se a equipe quiser travar a frase.

**🔎 Validação**

Repro empírico acima; compose.yaml:8-9, 22, 35, 44, 56 (portas fixas).

---

## 🔵 Baixo (3)

### [B1] Espanhol com calcos do português e uma tradução que muda o sentido (`compara` por 'casa com')  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: espanhol e português corretos e naturais
- **Área:** `examples/dashboards/README.es-ES.md:110 · :118 · :10 · :50 · :62 · :136 · :138-139`

**📋 Descrição**

L110: 'derivedFields ... compara la etiqueta trace_id' traduz 'matches'; em espanhol 'comparar' não é 'casar uma expressão', o sentido é 'hace coincidir/aplica a la etiqueta'. L118: 'Se conferieron' é calco de 'conferir'; o natural é 'Se comprobaron'. L10: 'fijados a 127.0.0.1' (o natural: 'enlazados a'). L50: 'para quien mantiene' (o natural: 'para quienes mantienen el proyecto'). L62: 'trap de la receta' (receita é calco de 'recipe/receita'; o natural é 'regla' ou 'objetivo del Makefile'). L136: 'colisionan' (o natural: 'entran en conflicto'). L138-139: 'descarga' para flush (o natural: 'envía/emite').

**💥 Impacto**

Leitor hispanófono entende, mas o texto soa traduzido; L110 descreve a regra do Loki de forma imprecisa.

**🔁 Como reproduzir**

Ler o README.es-ES.md nas linhas citadas.

**✅ Exemplo de correção**

```
L110: '`derivedFields` de la fuente Loki detecta la etiqueta `trace_id` y la enlaza con Tempo.'  L118: 'Se comprobaron contra su salida ...'  L62: 'por el trap del objetivo del Makefile'.
```

**🧪 Testes de regressão**

Nenhum automatizável; o TestReadmeParity continua verde porque só compara contagem de seções e blocos de código.

**🔎 Validação**

Leitura das três línguas lado a lado.

---

### [B2] Português com calcos de 'flush', 'recipe' e 'bound'  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: espanhol e português corretos e naturais
- **Área:** `examples/dashboards/README.pt-BR.md:10 · :62 · :138`

**📋 Descrição**

L138: 'descarrega as métricas' (flush; o natural: 'emite' ou 'envia'). L62: 'trap da receita' ('receita' por 'recipe'; o natural: 'trap do alvo do Makefile'). L10: 'portas presas a 127.0.0.1' (o natural: 'vinculadas a').

**💥 Impacto**

Apenas estilo.

**🔁 Como reproduzir**

Ler as linhas citadas.

**✅ Exemplo de correção**

```
'O coletor emite as métricas de span a cada 15 segundos...'; 'pelo trap do alvo, que para o feed...'; 'vinculadas a `127.0.0.1`'.
```

**🧪 Testes de regressão**

Nenhum automatizável.

**🔎 Validação**

Leitura.

---

### [B3] O readme_test só deriva da fonte o comando do demo e o `make live-dashboards`; compose, projeto, portas e flush ficam fixos no texto e podem divergir sem falha  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: o readme_test lê da fonte e falha se a fonte mudar
- **Área:** `tools/dashboards/readme_test.go:33-35 · tools/dashboards/readme_test.go:140-165 · examples/dashboards/README.md:17-19 · :30 · :66 · :133 · :138`

**📋 Descrição**

Provado: mudar `OTLPEndpoint` em feed.go, renomear o alvo no Makefile, mudar o binário em cmd/up/main.go, alterar um byte de um bloco em uma língua, tirar uma seção ou o aviso local faz o teste falhar (prova negativa desta revisão, 7 casos). Não provado: os comandos `docker compose -f ... up -d --wait` / `down -v`, o projeto `gs-f5-008-live`, as portas, o intervalo de 15 s e a lista de nomes não são lidos de compose.yaml, collector/config.yaml ou RFC-0017 §4.2. O bloco `<!-- verify -->` de `make live-dashboards` também não é executado por nada, só comparado por texto. A paridade confere contagem de seções, não títulos nem ordem. `liveBinRE` depende do literal `"../../bin/examples/<nome>"` em cmd/up.

**💥 Impacto**

Se a stack mudar de porta ou de intervalo, o README envelhece sem teste vermelho. Os fatos conferidos à mão nesta revisão batem hoje.

**🔁 Como reproduzir**

Trocar `127.0.0.1:3100` por `3101` em compose.yaml: nenhum teste de tools/dashboards falha.

**✅ Exemplo de correção**

```
Acrescentar ao teste: ler `metrics_flush_interval` de collector/config.yaml e exigir '15' no README; ler os `127.0.0.1:<porta>` de compose.yaml e exigir a lista de portas da seção Limits.
```

**🧪 Testes de regressão**

TestReadmeFactsMatchStack (novo), com `t.Parallel()` e uma subtabela por fato.

**🔎 Validação**

Sete provas negativas rodadas nesta revisão e revertidas com git checkout; o caso de compose.yaml conferido por leitura do teste.

---


## ❌ Descartados (falsos-positivos)

### [D1] Fatos do README divergem do repositório

- **Área:** `examples/dashboards/README.md`

**Motivo:** Refutado: 6 dashboards na pasta GopherScope (API do Grafana); 22 códigos no otel-demo (count por gopherscope_finding_code = 22 no Prometheus); imagens e portas de compose.yaml conferem; flush de 15 s em collector/config.yaml:16; nomes de Prometheus conferem com /api/v1/label/__name__/values e RFC-0017 §4.2/§10.1; `job` = otel-demo para a demonstração (RFC-0017 §10.1); chaves de datasources.yaml idênticas ao bloco YAML.

---

### [D2] Comandos que não funcionam

- **Área:** `examples/dashboards/README.md:17-30 · :43`

**Motivo:** Refutado: `up -d --wait` subiu as cinco imagens, o laço de /ready terminou em 34 s, `bin/examples/otel-demo -otlp 127.0.0.1:4318` saiu 0 e os 22 códigos chegaram ao Prometheus; `down -v` removeu containers e volumes (docker ps limpo). Não conferi `make live-dashboards` de ponta a ponta.

---

### [D3] Falta t.Parallel

- **Área:** `tools/dashboards/readme_test.go`

**Motivo:** Refutado: os quatro testes e todos os subtestes chamam t.Parallel; `go test -race` ok.

---


---

## Complemento da revisão (AGENTS.md §5)

**Revisado:** PR #103, branch `feat/BE-F5-009` (HEAD `d6dc97a` + commit desta revisão), tarefa BE-F5-009 (`Arch/Plano/Backend/Tarefas/F5/BE-F5-009.md` e bloco de `next_steps/F5.md`), base `develop`. Skills lidas na íntegra: `anti-hallucination`, `pr-review`, `golang-testing`.

**Veredito: aprovado com ressalvas.** Os três README têm as mesmas oito seções e os mesmos blocos de código byte a byte, os fatos conferem com o repositório e com a stack em execução, e o teste falha quando a fonte muda. A ressalva M1 (frase que induz a rodar `make live-dashboards` com a stack manual no ar) deve ser corrigida nas três línguas; B1 a B3 são estilo e cobertura.

### Foco da tarefa

| Ponto | Resultado |
|---|---|
| Mesmas seções, comandos e seletor de idioma | ok: 8 seções em cada; seletor `[English] · [Português (Brasil)] · [Español]` na linha 3 dos três; blocos idênticos (TestReadmeParity) |
| Portas, imagens, painéis, pasta | ok: compose.yaml (otel-collector 0.166.0, prometheus v3.16.0, loki 3.7.11, tempo 3.1.1, grafana 13.3.2; portas 3000, 3100, 3200, 4317-4318, 9090 em 127.0.0.1); 6 dashboards na pasta GopherScope pela API do Grafana |
| Nomes por backend contra RFC-0017 §4.2 e §10.1 | ok; Prometheus conferido em `/api/v1/label/__name__/values` com o otel-demo; `job` = `otel-demo`; `denied_total` só aparece no feed (RFC §10.1), então não aparece com o demo, e o README não promete isso |
| Flush de 15 s | ok: collector/config.yaml:16 |
| `readme_test` lê da fonte | ok; 7 provas negativas (abaixo) |
| `t.Parallel` | ok em todos os testes e subtestes |
| Espanhol e português | compreensíveis, com calcos: B1 e B2 |
| Nenhum comando que não funcione | ok para stack manual e demo; M1 para o live com a stack manual; `make live-dashboards` não rodado de ponta a ponta |

### Prova negativa do readme_test (cada alteração revertida com `git checkout`)

| Alteração | Resultado |
|---|---|
| `OTLPEndpoint` de feed.go para 4319 | FAIL TestReadmeCommandsMatchLive (comando não é do teste ao vivo; bloco exigido ausente) |
| Alvo `live-dashboards` renomeado no Makefile | FAIL: 'target live-dashboards not found' |
| Binário `otel-demo` trocado em cmd/up/main.go | FAIL: 'the live test does not run ...' |
| um byte do bloco `down -v` no README.es-ES | FAIL TestReadmeParity: 'code block 6 differs' |
| `## Limites` rebaixado no README.pt-BR | FAIL: '7 sections, want 8' |
| título do aviso local trocado no es-ES | FAIL TestReadmeLocalWarning |
| marcador `verify` removido do pt-BR | FAIL: 'no verifiable block runs ...' |

### Resultados

| Verificação | Resultado |
|---|---|
| `go test -race -timeout 30s ./tools/dashboards/...` | ok (1,9 s e 1,3 s) |
| `make lint` (quatro módulos) | 0 issues |
| `make doc-check` | ok |
| `make acervo-check` | ids 65, ordem 74 tarefas, 74/74 arquivos de tarefa: ok |
| stack manual: `up -d --wait`; laço de `/ready` | Loki pronto em 34 s |
| `bin/examples/otel-demo -otlp 127.0.0.1:4318` (binário gerado por `make examples`) | saída 0; 22 códigos em `gopherscope_findings_total` |
| `docker compose ... down -v`; `docker ps` | 0 containers e 0 volumes `dashboards` |
| `docker compose -p gs-f5-008-live ... up` com a stack manual no ar | falha: porta 9090 já alocada (M1) |

### Documentação do código (§7)

`readme_test.go` tem cabeçalho separado de `package`, godoc em todas as funções e variáveis; `make doc-check` ok. Regra de detector: não se aplica.

### Arquivos fora de `Arquivos:`

Só `Arch/Plano/Backend/Tarefas/F5/BE-F5-009.md` (passos marcados `[x]`, previsto no fluxo da tarefa). A linha de status e `PLANO_STATUS.md` ficam com o orquestrador.

### Skills aplicadas

`anti-hallucination`: cada fato do README conferido no compose, na configuração, na RFC ou no backend em execução. `pr-review`: passos 0 a 9. `golang-testing`: testes nomeados e com `t.Parallel`, subtestes por README, prova de que o teste falha quando a fonte muda; nenhum assert compartilhado entre subtestes.

### Sem conferência

`make examples` foi interrompido depois de gerar os binários necessários (o `otel-demo` rodou); `make live-dashboards` completo e o CI remoto não foram rodados.
