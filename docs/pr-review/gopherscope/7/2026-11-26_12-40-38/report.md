# Code Review — PR #7

**PR:** [docs: ADR-0020 e RFC-0016 — exemplos de uso em examples/<nome>/](https://github.com/fsvxavier/gopherscope/pull/7)
**Merge:** `docs/ADR-0020-exemplos` → `feat/BE-F0-001` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 12:40:38

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 6       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **9**.

---

## 🟠 Alto (1)

### [A1] I4 de RFC-0016 e T3(b) de BE-F1-017 esperam `main.<função>` num teste que roda o cenário em processo, mas no binário de teste o quadro sai como caminho completo  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md:41 (I4) e §5 R4(b) · Arch/Plano/Backend/Tarefas/F1/BE-F1-017.md (Passo 1, TestDefectFound)`

**📋 Descrição**

I4 afirma que o defeito no pacote `main` sai como `main.<função>`. R4 manda `example_test.go` rodar o cenário dentro do teste. Num `go test` o pacote `main` do exemplo é compilado como pacote de teste com o caminho de importação do módulo, então o nome da função no perfil é `github.com/fsvxavier/gopherscope/examples/defect-cpu.spin`, não `main.spin`. Esse caminho começa pelo módulo raiz `github.com/fsvxavier/gopherscope`, que é o que a autoexclusão de RFC-0003 §5 R7 (quadro do usuário 'pertence ao próprio GopherScope') descartaria; RFC-0003 §5 R2 também não diz como separar `.../examples/<nome>` do raiz. O RFC não define a regra para esse caso.

**💥 Impacto**

BE-F1-017 TestDefectFound pede `location.function == main.<função plantada>` dentro do teste: a asserção falha (ou o achado some por autoexclusão) e o implementador tem de voltar ao owner para decidir.

**🔁 Como reproduzir**

Verificado no scratchpad: módulo `github.com/fsvxavier/gopherscope/examples/defect-cpu` com `go 1.26.0`; `go run .` imprime `main.spin`; `go test -v` imprime `github.com/fsvxavier/gopherscope/examples/defect-cpu.spin`; `debug.ReadBuildInfo().Main.Path` no teste vale o caminho do módulo do exemplo.

**✅ Exemplo de correção**

```
RFC-0016 R4(b): no teste, conferir `strings.HasSuffix(location.function, ".<função>")` e `location.file` terminando em `examples/<nome>/main.go`; a forma `main.<função>` vale só para o binário compilado. Registrar em RFC-0003 §10.1 que a autoexclusão de R7 compara com o caminho do módulo raiz e abre exceção para `<raiz>/examples/`, ou decidir que o teste lança o binário compilado por `make examples` (R7).
```

**🧪 Testes de regressão**

TestDefectFound dentro do teste e o mesmo cenário pelo binário (`bin/examples/defect-cpu -record`) devem emitir o código esperado; T7: sem a exceção, o teste falha.

**🔎 Validação**

Reprodução empírica descrita acima; leitura de RFC-0003 §5 R2 e R7.

---

## 🟡 Médio (6)

### [M1] Janela de 1 s do defect-cpu contra `min_cpu_total` de 1 s de CPU (RFC-0004 §2) deixa `cpu.hot_path` em 'processo ocioso', sobretudo com -race  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-017.md (Passo 1: janela de 1 s) · Arch/RFC/RFC-0016-exemplos-de-uso.md §5 R4 (janela de até 2 s) · Arch/RFC/RFC-0004-detectores-de-cpu.md:26`

**📋 Descrição**

RFC-0004 manda os detectores devolverem só `info` 'processo ocioso' se o CPU total amostrado ficar abaixo de `min_cpu_total` (padrão 1 s de CPU). Uma janela de 1 s com um núcleo ocupado, a 100 Hz e sob -race, fica no limite ou abaixo. A tarefa e o RFC não dizem se o exemplo baixa o limiar (`WithThresholds`, BE-F1-015, existe) nem se usa mais de uma goroutine ocupada. Para mem (8 MiB / 20%) e conc (50 / 100 goroutines) a janela de 2 s basta, mas isso também não está escrito.

**💥 Impacto**

Teste instável: `cpu.hot_path` ausente em máquina lenta ou com -race; o implementador escolhe sozinho entre baixar limiar (o relatório de exemplo passa a mostrar um limiar fora do padrão) ou ocupar vários núcleos.

**🔁 Como reproduzir**

Rodar o cenário defect-cpu com janela de 1 s e `-race` e ver `Thresholds.min_cpu_total` contra o CPU amostrado.

**✅ Exemplo de correção**

```
Especificar em RFC-0016 R4 (ou na tarefa): janela de 2 s e/ou `WithThresholds({"cpu.min_total": 0.5})` documentado no README do exemplo como ajuste de demonstração; o nome real da chave vem de RFC-0004 §6.
```

**🧪 Testes de regressão**

TestDefectFound repetido 20 vezes com -race (`-count=20`) sem falha; TestFixedClean idem.

**🔎 Validação**

Leitura de RFC-0004:26 e da lista de opções de BE-F1-015; não medido (a implementação não existe).

---

### [M2] R5 não diz quais campos do JSON são normalizados nem como tratar identificadores e números medidos  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md §5 R5 · Arch/DER/DER-02 §1 (started_at, finished_at, steps[].duration_ns)`

**📋 Descrição**

R5 fala em 'campos de instante e de duração da sessão' sem listar os caminhos JSON. DER-02 tem `started_at`, `finished_at`, `steps[].duration_ns`, e há ainda id de sessão, `LastRates` e taxas. R5 também deixa 'os números da evidência ficam os medidos', o que mantém diff ruidoso em cada regravação, contra a intenção de 'diff mostra só mudanças de conteúdo'.

**💥 Impacto**

Cada `make examples-record` gera diff grande; o implementador inventa a lista de campos e o valor fixo.

**🔁 Como reproduzir**

Regravar duas vezes o `output/report.json` de um exemplo e comparar.

**✅ Exemplo de correção**

```
Listar em R5 os caminhos normalizados (instantes para `1970-01-01T00:00:00Z`, durações para 0, id de sessão para constante) e dizer que a evidência de amostragem não é normalizada, ou que o diff dela é esperado.
```

**🧪 Testes de regressão**

Teste do `record.sh`: duas regravações seguidas só diferem em `evidence.*`.

**🔎 Validação**

Leitura de R5 e DER-02.

---

### [M3] R6 (`<!-- verify -->` / `<!-- expect: regex -->`) deixa ambíguo onde o binário está, qual saída é casada e como blocos com servidor rodam  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md §5 R6 · Arch/Plano/Backend/Tarefas/F1/BE-F1-017.md (TestReadmeCommands)`

**📋 Descrição**

R6 diz 'roda-o com o binário do exemplo', mas `bin/examples/<nome>` só existe depois de `make examples` (R7); um `go test` direto no módulo não o tem. Não se diz se a regex vale para stdout, stderr ou ambos, se é ancorada, se aceita várias linhas, nem como escapar `-->` dentro do comentário. Para exemplo de servidor, o bloco `curl` precisa de um servidor no ar, e o RFC não define quem o sobe, nem como o bloco descobre a porta de `-addr :0`.

**💥 Impacto**

BE-F1-017 consegue implementar T4 só para os exemplos sem servidor; BE-F2-006/007/009/011 (que 'seguem R6') voltam ao owner.

**🔁 Como reproduzir**

Escrever o README do `auth-prefix` com o bloco `curl` do 403 e tentar cumprir R6.

**✅ Exemplo de correção**

```
R6: o teste compila o binário em `t.TempDir()` com `go build`; casa a regex (Go RE2, multilinha, não ancorada) contra stdout+stderr; para servidor, o teste sobe o binário, lê `listening on` e substitui `$ADDR` e `$TOKEN` no bloco antes de rodar.
```

**🧪 Testes de regressão**

T7 do RFC já cobre a troca do expect; acrescentar caso de bloco com `$ADDR`.

**🔎 Validação**

Leitura do RFC e das tarefas.

---

### [M4] `-record` aparece como 'só exemplos sem servidor' em §4.1, mas BE-F2-011 e R5 o usam em exemplo de servidor  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md §4.1 e §5 R5 · Arch/Plano/Backend/Tarefas/F2/BE-F2-011.md (Interfaces: Produz, Passo 3)`

**📋 Descrição**

§4.1 declara `-record` como flag opcional 'só exemplos que geram relatório sem servidor'. R5 manda `make examples-record` rodar 'com `-record output/` (ou o cenário equivalente, nos de servidor)', sem definir o equivalente. BE-F2-011 'Produz' as flags `-addr`, `-token`, `-record` num exemplo de servidor e grava `report.json` e `report.html` por POST em `/svc/gs/sessions`. As duas coisas se contradizem e o 'equivalente' não é especificado.

**💥 Impacto**

Ambiguidade para BE-F2-006/007/009: gravar `output/` de gin/echo/fiber/fasthttp sem regra.

**🔁 Como reproduzir**

Comparar §4.1, R5 e a lista de flags de BE-F2-011.

**✅ Exemplo de correção**

```
Em §4.1: `-record dir` vale para todo exemplo; no de servidor sobe o handler em loopback, dispara a receita pelas rotas de RFC-0009 §4.2 e grava `report.json`/`report.html` em `dir`, e sai.
```

**🧪 Testes de regressão**

TestReadmeCommands/record: `-record` num exemplo de servidor produz `report.json` que passa em `report.Validate`.

**🔎 Validação**

Leitura.

---

### [M5] BE-F2-011: proxy e handler no mesmo servidor deixam o `X-Forwarded-Prefix` forjável e escondem o cliente real; a asserção do 403 conflita com R3  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/Plano/Backend/Tarefas/F2/BE-F2-011.md (Interfaces: Produz; Passo 1 TestForbiddenWithoutToken; Passo 3) · Arch/RFC/RFC-0016-exemplos-de-uso.md §5 R3`

**📋 Descrição**

O exemplo publica o handler em `/internal/gs/` e um `httputil.ReverseProxy` em `/svc/gs/` no mesmo processo. (1) `WithTrustProxy` 'só no handler atrás do proxy' não é verificável se `/internal/gs/` também é alcançável direto com `X-Forwarded-Prefix` forjado; a tarefa não diz como isolar (listener separado em loopback, ou middleware que corta `/internal/`). (2) Com ReverseProxy para um alvo local, o `RemoteAddr` visto pelo autorizador interno é o loopback do proxy, então, com `-addr` não loopback e sem `-token`, a regra 'só 127.0.0.1' (R3, ADR-0011) seria burlada; o autorizador deve ficar na frente do proxy. (3) `TestForbiddenWithoutToken` espera 403 sem `Authorization`: só vale se o teste sobe com `-token`; sem token, o cliente de teste é 127.0.0.1 e recebe 200.

**💥 Impacto**

Exemplo que o usuário copia ensina uma montagem insegura ou um teste que não prova o que diz (foco da própria tarefa).

**🔁 Como reproduzir**

Subir o exemplo com `-addr 0.0.0.0:0` e sem `-token`, acessar de outra máquina por `/svc/gs/`.

**✅ Exemplo de correção**

```
Especificar: autorizador envolve o mux inteiro (antes do proxy); o handler interno escuta em listener loopback separado ou `/internal/` responde 404 a quem não vem do proxy; TestForbiddenWithoutToken sobe com `-token` e testa também `X-Forwarded-For` forjado sem token.
```

**🧪 Testes de regressão**

Teste: GET direto `/internal/gs/` com `X-Forwarded-Prefix: /x` não altera os links; cliente não loopback sem token recebe 403 via proxy.

**🔎 Validação**

Leitura de BE-F2-011 e RFC-0016 R3.

---

### [M6] BE-F1-015 não foi ajustado: ainda cria `examples/library/main.go` no módulo raiz, contra o item 2 do ADR-0020 e o 'Impacto' do próprio ADR  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-015.md:12 e 54 e :62 · Arch/Plano/Backend/next_steps/F1.md:209 · Arch/ADR/backend/ADR-0020-exemplos-de-uso-em-examples.md (Consequências, Impacto)`

**📋 Descrição**

O ADR lista BE-F1-015 entre os documentos que mudam ('o exemplo library passa a módulo próprio'), mas o diff do PR não toca BE-F1-015: `go run ./examples/library` e `examples/library/main.go` continuam no raiz. A conversão fica só em BE-F1-017 (alterar `examples/library/`). Funciona como transição, mas BE-F1-015 entrega, por duas tarefas, algo que o ADR aceito proíbe, e a cobertura de 98% do raiz passa a contar um `main` que sai logo depois.

**💥 Impacto**

Dois planos de execução se contradizem; o executor de BE-F1-015 cria código que BE-F1-017 desfaz.

**🔁 Como reproduzir**

grep 'examples' em BE-F1-015.md e next_steps/F1.md.

**✅ Exemplo de correção**

```
Ou BE-F1-015 cria o `examples/library/` já como módulo próprio (go.mod, replace), ou o ADR/RFC registra a transição explicitamente (nota em RFC-0016 §10.1).
```

**🧪 Testes de regressão**

check_tarefas e leitura cruzada; TestExampleLayout de BE-F1-017 cobre o estado final.

**🔎 Validação**

Leitura.

---

## 🔵 Baixo (2)

### [B1] ADR-0020 diz 14 `go.mod` de exemplo até a F2; a tabela do item 8 tem 13  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/ADR/backend/ADR-0020-exemplos-de-uso-em-examples.md:89 (Consequências negativas)`

**📋 Descrição**

library, analyze-offline, 4 defect-*, nethttp, chi, gin, echo, fiber, fasthttp e auth-prefix somam 13 módulos.

**💥 Impacto**

Número errado em ADR aceito; não afeta a decisão.

**🔁 Como reproduzir**

Contar as linhas da tabela do item 8.

**✅ Exemplo de correção**

```
Nota de revisão no cabeçalho do ADR (modelo permite): 'são 13'. Não editei: ADR aceito só muda por nota registrada pelo owner.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Contagem manual.

---

### [B2] RFC-0016 está 'rascunho' enquanto o ADR é aceito e as tarefas o consomem; T1 admite dois lugares  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão de desenho (Sonnet 5.5)
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md:3 e §9 T1`

**📋 Descrição**

As tarefas citam o RFC como fonte; o status deve seguir a regra dos demais RFC do acervo. T1 diz `internal/archtest` ou `tools/examples/layout_test.go`; BE-F1-017 já escolheu o segundo e R8 põe a regra do `replace` no archtest.

**💥 Impacto**

Ruído de leitura.

**🔁 Como reproduzir**

Ler o cabeçalho e T1.

**✅ Exemplo de correção**

```
Fixar T1 em `tools/examples/layout_test.go` e atualizar o status quando o owner aceitar.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Leitura.

---


## ❌ Descartados (falsos-positivos)

### [D1] ADR-0020 contradiz ADR-0002 item 6 / ADR-0017

- **Área:** `ADR-0002:24,45; ADR-0017:69`

**Motivo:** O ADR-0020 declara que detalha a forma de examples/ sem mudar aquelas decisões; as árvores de ADR-0002 e ADR-0017 continuam válidas e PRJ-05 §3 foi atualizado.

---

### [D2] Totais inconsistentes (56 tarefas, 99,5 pd)

- **Área:** `next_steps.md, roadmap.md, PRD.md, README.md`

**Motivo:** Soma dos Estimativa dos 56 arquivos de Tarefas = 99,5; F1 = 31 (17 tarefas), F2 = 19,5 (11); batem com roadmap §2, PRD e README.

---

### [D3] Nome de cliente ou serviço real

- **Área:** `ADR-0020, RFC-0016, BE-F1-017, BE-F2-011`

**Motivo:** Nenhum encontrado.

---


---

## Escopo, validadores e veredito (revisão de desenho)

**Revisado:** PR #7, branch `docs/ADR-0020-exemplos` (base `feat/BE-F0-001`), commits `bd9d70d` e `5ec9e6f`; ADR-0020, RFC-0016, BE-F1-017, BE-F2-011 e os ajustes em BE-F2-001/006/007/009/010, `next_steps*`, `roadmap.md`, PRD, README, PRJ-05.

**Validadores do acervo (saída real):**

- `python3 Arch/_tools/check_ids.py Arch` -> `OK: 58 IDs registrados, 60 autodeclarados, 165 arquivos verificados`
- `python3 Arch/Plano/check_order.py Arch/Plano/Backend` -> `OK: 56 tarefa(s), 55 dependência(s) verificada(s), 4 marco(s) declarado(s)`
- `python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend` -> `OK: 56/56 arquivos de tarefa conferidos`

**Conferido sem achado:** ADR-0020 segue o TEMPLATE (cabeçalho, Estrutura de pastas, Alternativas, Consequências, Reversibilidade) e não contradiz ADR-0002 item 6, ADR-0017, ADR-0011, ADR-0009, ADR-0005, ADR-0012; RFC-0016 tem as seções 1 a 10 com R e T numerados; totais (56 tarefas, 99,5 pd, F1 31, F2 19,5) batem entre arquivos de Tarefas, next_steps, roadmap, PRD e README; sem dependência para frente; nenhum nome de cliente ou serviço real. Timeout: `-race -timeout 30s` por módulo é viável (2 cenários de até 2 s mais o binário do README), com a ressalva de M1; compilação a frio de 13 módulos cabe no gatilho de 5 min do ADR.

**Resposta à pergunta 'dá para escrever a BE-F1-017 só com o RFC?':** quase. Lacunas concretas: A1 (nome do quadro no teste em processo e autoexclusão R7), M1 (limiar de CPU), M2 (normalização de R5), M3 (formato e execução de `verify`/`expect`), M4 (`-record`).

**Correções commitadas:** nenhuma. Todos os achados mudam texto de ADR aceito ou decisão de desenho; ficam para o owner/autor.

**Veredito: aprovado com ressalvas.** Tratar A1 e M1 a M6 antes de executar BE-F1-017 (A1 em RFC-0016 e RFC-0003 §10.1); B1 e B2 são de baixo impacto.
