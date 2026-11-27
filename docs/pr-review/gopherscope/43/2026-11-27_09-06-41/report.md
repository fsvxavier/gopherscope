# Code Review — PR #43

**PR:** [BE-F1-018: oito exemplos problem-* de concorrência e I/O](https://github.com/fsvxavier/gopherscope/pull/43)
**Merge:** `feat/BE-F1-018` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 09:06:41

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **7**.

---

## 🟡 Médio (3)

### [M1] problem-conc-thread-creation só dispara em máquinas com até ~19 núcleos  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco (thread-creation) / RFC-0016 R4
- **Área:** `examples/problem-conc-thread-creation/main.go:26 · examples/problem-conc-thread-creation/README.md:7`

**📋 Descrição**

A regra R6 exige threads criadas > GOMAXPROCS x conc.threads_factor (10) e > threads_min (100). O exemplo fixa readers = 200. Com GOMAXPROCS >= ~20 o limiar passa de 200 mais a base de threads do processo e o achado não sai; o comentário do código fala só em 8 núcleos.

**💥 Impacto**

TestProblemFound e TestReadmeCommands falham em runners com muitos núcleos (CI de 32 ou 64 vCPU, estação do dev). O exemplo vira flaky por hardware, e o README ensina um achado que o leitor não reproduz.

**🔁 Como reproduzir**

cd examples/problem-conc-thread-creation && GOMAXPROCS=32 go test -race -timeout 30s -count=1 ./...  -> 'conc.thread_creation not found; findings = 0' e README line 13 não casa (reproduzido nesta revisão; com 8 núcleos passa 3 de 3).

**✅ Exemplo de correção**

```
Escalar a carga com o hardware: readers := max(200, 25*runtime.GOMAXPROCS(0)) (e o espera de threadCount acompanha, já usa readers*3/4). Alternativa: WithThresholds com conc.threads_factor menor, documentado no README como o do exemplo deadlock.
```

**🧪 Testes de regressão**

TestProblemFound rodando com GOMAXPROCS=4, 8, 32 e 64 (matriz no teste ou no CI).

**🔎 Validação**

Reprodução empírica com GOMAXPROCS=32. Código: detector/conc/threads.go:44 e doc.go:9 confirmam a fórmula.

---

### [M2] examples/library falha de forma intermitente: cpu.hot_path no lugar de cpu.busy_loop  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco (falha isolada de BE-F1-017) / RFC-0004 R6
- **Área:** `examples/library/main.go:23 · examples/library/README.md:13 · examples/library/example_test.go:30`

**📋 Descrição**

A falha isolada do make examples não é do problem-cpu-busy-loop: é do exemplo library (BE-F1-017, fora do diff do PR #43), cuja função spin ora sai como cpu.busy_loop, ora como cpu.hot_path. O README e o teste exigem só cpu.busy_loop.

**💥 Impacto**

Ruído em make examples e no CI: 1 de 2 rodadas completas de make examples falhou na segunda rodada, e 1 de 5 rodadas isoladas do módulo library falhou. Não é carga: a rodada 4 isolada rodou com a máquina ociosa, e problem-cpu-busy-loop passou 5 de 5 + 2 de 2 no make.

**🔁 Como reproduzir**

for i in 1..5: (cd examples/library && go test -race -timeout 30s -count=1 ./...). Saída da falha: 'output of ./library does not match cpu\.busy_loop main\.spin main\.go:[0-9]+: cpu.hot_path main.spin main.go:27'.

**✅ Exemplo de correção**

```
Decidir a exclusividade entre cpu.busy_loop e cpu.hot_path para a mesma função (RFC-0004 §5, ordem de precedência no detector), ou aceitar os dois códigos em library e no README. Tarefa à parte; não é correção pequena e inequívoca.
```

**🧪 Testes de regressão**

Teste do detector com perfil gravado de laço sem espera que dispara os dois códigos; example_test de library tolerante ou exclusão mútua provada.

**🔎 Validação**

Reproduzido: make examples (rodada 2) e 1 de 5 rodadas isoladas. O PR não toca examples/library.

---

### [M3] O exemplo de mutex esconde uma limitação da biblioteca (fração ligada depois da fila)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco (mutex) / RFC-0006 §10.1
- **Área:** `examples/problem-conc-mutex-contention/main.go:64-68 · collector/contention.go:84-90 · Arch/RFC/RFC-0006-detectores-de-concorrencia.md:146`

**📋 Descrição**

A citação de runtime/sema.go:173-177 e 233 está correta no Go 1.26.5 e no 1.27.4 (conferido nas duas fontes: linhas idênticas; o exemplo também passa em 1.26.5). A decisão de ligar a fração antes dos workers deixa o exemplo estável, mas o RFC admite que a causa de 0 contenção com atraso zero em /mnt/e não está provada. Lendo sema.go:232-250 e 424: dequeue só atualiza acquiretime se ele for diferente de 0, então uma fila que nunca esvazia (caso típico de contenção real, 16 workers em laço) pode manter acquiretime 0 na cabeça por toda a janela. Se isso for verdade, a biblioteca ligada no meio de uma contenção contínua não vê nada, e o exemplo mascara o caso real. É hipótese, não provada.

**💥 Impacto**

Um usuário que chama a sessão com mutex durante uma contenção em andamento (o uso real do produto) pode receber relatório vazio, e o exemplo ensina o contrário.

**🔁 Como reproduzir**

Sonda do RFC (orderexp): fração depois dos workers, atraso 0 -> 795 contenções em /tmp e 0 em /mnt/e; atraso >= 1 ms -> 0 nos dois.

**✅ Exemplo de correção**

```
Abrir tarefa de biblioteca: o coletor liga a fração antes da janela (ou de um aquecimento) e documenta que a contenção iniciada antes não conta; ou provar a hipótese com sonda de fila sempre ocupada.
```

**🧪 Testes de regressão**

Teste de integração do coletor com contendedores já rodando e fração ligada só na janela, esperando contenção > 0 após o ajuste.

**🔎 Validação**

Leitura de sema.go (1.26.5 e 1.27.4); a hipótese não foi medida. Não corrigido no PR.

---

## 🔵 Baixo (4)

### [B1] problem-conc-deadlock: goroutines nunca liberadas, teste dependente de ordem, justificativa imprecisa  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco (deadlock e goroutine main do binário de teste)
- **Área:** `examples/problem-conc-deadlock/main.go:41-44 · examples/problem-conc-deadlock/example_test.go:20 · README.md:30`

**📋 Descrição**

O Foco de revisão da tarefa pede que o cenário libere as goroutines presas ao fim da coleta. O exemplo não libera: 52 goroutines ficam presas até o fim do processo, e o README diz que 'não há liberação segura de fora'. Isso é impreciso: sync.Mutex pode ser destravado por outra goroutine; o que não é seguro é o Unlock fora de par (fatal error). A saída honesta é usar um cobaia com travas liberáveis (canal de capacidade 1 como trava). O teste sobrevive com TestFixedClean antes de TestProblemFound e só confere main.go; com -count=2 ou -shuffle a ordem se quebra.

**💥 Impacto**

Sem efeito na execução padrão (-count=1, 3 de 3 verdes). Qualquer rodada com -count>1 ou -shuffle=on fica vermelha por razão que o leitor não vê; o desvio do Foco deveria estar registrado em RFC-0016 §10.1 (o item 4 cobre só a goroutine main).

**🔁 Como reproduzir**

cd examples/problem-conc-deadlock && go test -race -timeout 30s -count=2 ./... -> TestFixedClean falha com 'conc.deadlock in main.go with -fixed' (reproduzido).

**✅ Exemplo de correção**

```
Trocar sync.Mutex por trava de canal (chan struct{} de capacidade 1) no cobaia e fechar/drenar no fim do cenário; ou registrar em RFC-0016 §10.1 o desvio e a proibição de -count>1, e corrigir a frase do README.
```

**🧪 Testes de regressão**

TestFixedClean com -count=2 e -shuffle=on.

**🔎 Validação**

Reproduzido com -count=2.

---

### [B2] goroutine-leak: o -fixed ensina buffer de 1 sem dizer quando é a correção certa  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco (goroutine-leak corrigido com canal de buffer 1)
- **Área:** `examples/problem-conc-goroutine-leak/main.go:37-42 · examples/problem-conc-goroutine-leak/README.md:30`

**📋 Descrição**

A correção make(chan int, 1) é válida e idiomática para o caso 'um único valor, receptor pode ter ido embora', e o código está certo. Mas o README a apresenta como a correção do vazamento em geral. Para o leitor que tem um receptor ausente de verdade (laço de consumo, várias mensagens), o buffer só adia o bloqueio; a correção geral é ctx.Done num select ou um receptor garantido.

**💥 Impacto**

Risco pedagógico: o leitor copia o buffer para um canal com N envios e troca o vazamento por vazamento de memória/bloqueio tardio. Não afeta o detector.

**🔁 Como reproduzir**

Ler examples/problem-conc-goroutine-leak/README.md:30.

**✅ Exemplo de correção**

```
Acrescentar ao README uma frase: o buffer vale porque há um único envio; com vários envios ou receptor opcional, usar select com ctx.Done() ou garantir o receptor.
```

**🧪 Testes de regressão**

Nenhum (texto).

**🔎 Validação**

Leitura do código e do README.

---

### [B3] problem-io-n-plus-one: -fixed traz cpu.busy_loop artificial e commands.txt difere do report.json  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco (-fixed com reject; nenhum achado alto)
- **Área:** `examples/problem-io-n-plus-one/main.go:88-96 · examples/problem-io-n-plus-one/output/commands.txt:6 · output-fixed/report.json`

**📋 Descrição**

Para o -fixed ter CPU a amostrar, o exemplo soma quadrados (process) e a biblioteca reporta cpu.busy_loop (medium). O README explica e o RFC-0016 §10.1 registra, e o teste só proíbe io.n_plus_one em main.go e alto/crítico. Mesmo assim o 'corrigido' não é limpo, ao contrário dos outros sete. Além disso commands.txt registra main.go:92 e output-fixed/report.json diz linha 93 para o mesmo achado (o hot spot varia entre gravações).

**💥 Impacto**

O leitor vê um relatório 'corrigido' com um problema novo; a linha diferente entre os dois arquivos parece defeito de gravação. Sem impacto de correção.

**🔁 Como reproduzir**

python3 -c: output-fixed finding line = 93; output/commands.txt: 'cpu.busy_loop main.process main.go:92'.

**✅ Exemplo de correção**

```
Aceitável como está se o owner concordar (já registrado). Opcional: regravar com make examples-record para alinhar a linha, ou fazer process aguardar I/O para não virar busy_loop.
```

**🧪 Testes de regressão**

Nenhum novo.

**🔎 Validação**

Conferido nos arquivos gravados.

---

### [B4] SelfExempt: faltava o teste de que o quadro da sessão ao lado de sqltest continua excluído (corrigido na revisão)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco (autoexclusão, RFC-0003 §5 R7)
- **Área:** `analysis/self.go:16 · analysis/self_test.go:42`

**📋 Descrição**

A correção em si está certa: isSelfFrame devolve falso só para quadros dos pacotes isentos, e SelfMatcher exclui a amostra se QUALQUER quadro for da sessão; portanto um quadro de pkg/sqltest ao lado de um quadro do coletor segue excluído, e o rótulo gopherscope=1 continua valendo. SelfExempt como função e não constante é correto: depende do caminho do módulo, que a raiz conhece em tempo de execução, e a lista fica num só lugar. Faltava o teste desse caso de vazamento.

**💥 Impacto**

Sem o teste, uma troca futura do laço por 'todos os quadros exemptos' passaria despercebida.

**🔁 Como reproduzir**

go test ./analysis -run TestSelfExemptDoesNotLeakSessionFrame

**✅ Exemplo de correção**

```
Já aplicado: commit a996795 acrescenta TestSelfExemptDoesNotLeakSessionFrame (pkg/sqltest.spin + collector.(*Runner).Collect -> excluída). TestSelfExcludedDiscriminates com -tags integration: PASS.
```

**🧪 Testes de regressão**

TestSelfExemptDoesNotLeakSessionFrame, TestSelfExemptKeepsSqltest, TestSelfExcludedDiscriminates.

**🔎 Validação**

Teste novo verde; leitura de analysis/self.go.

---


## ❌ Descartados (falsos-positivos)

### [D1] Citação de runtime/sema.go:173-177 errada em alguma versão

- **Área:** `Arch/RFC/RFC-0006:146`

**Motivo:** Conferido: linhas 173-177 (acquiretime gravado só se mutexprofilerate>0) e 233 (acquiretime != 0 no release) idênticas em 1.26.5 e 1.27.4.

---

### [D2] http.Client ou rede externa nos exemplos de I/O

- **Área:** `examples/problem-io-*`

**Motivo:** Só http.Transport.RoundTrip e httptest em loopback; go.mod sem terceiros além de gopherscope e pprof (indirect).

---

### [D3] Caminhos /home ou /mnt nos exemplos

- **Área:** `examples/`

**Motivo:** grep -rn '/home\|/mnt' examples/ sem ocorrências.

---

### [D4] Driver pkg/sqltest em vez de driver no próprio exemplo (ADR-0021 item 5)

- **Área:** `examples/problem-io-n-plus-one`

**Motivo:** Divergência já registrada em RFC-0016 §10.1 item 2 com decisão deixada ao owner; sem driver de terceiro.

---


---

## Veredito: aprovado com ressalvas

Tarefa BE-F1-018 · branch `feat/BE-F1-018` · commit revisado `aabcc78` (+ `a996795` desta revisão) · base `develop`. Nenhum achado alto ou crítico. Os cinco itens abaixo ficam para o owner decidir; M1 deve ser tratado antes de o CI passar a usar runners com mais de ~19 núcleos.

## Verificações (Go 1.27.4, 8 núcleos)

| Comando | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check integration` | todos exit 0; cobertura 99,5% (limiar 98%); acervo: 58/58 tarefas, 0 dependência para frente |
| `GOFLAGS=-count=1 make examples`, rodada 1 | exit 0, 22 exemplos + `tools/examples` ok |
| `GOFLAGS=-count=1 make examples`, rodada 2 | exit 2: falha em `examples/library` (cpu.hot_path em vez de cpu.busy_loop), não nos oito novos (M2) |
| `go test -race -timeout 30s -count=1` em cada um dos 8 exemplos novos, 3 vezes | 24 de 24 ok |
| `bash tools/checktree.sh` | ok |
| `grep -rn '/home\|/mnt' examples/` | sem ocorrências |
| `go test -tags integration -run TestSelfExcludedDiscriminates .` | PASS |
| `GOMAXPROCS=32` em thread-creation | falha (M1) |
| `-count=2` em deadlock | falha (B1) |
| mutex-contention com `GOTOOLCHAIN=go1.26.5` | ok |
| problem-cpu-busy-loop e library, 5 rodadas isoladas | busy-loop 5/5; library 4/5 |

Cada `-fixed` tem `reject` do próprio código no README, e nenhum `output-fixed/` tem achado alto ou crítico (só `io-n-plus-one` tem um `cpu.busy_loop` medium, documentado). Documentação do código (§7) conferida por `make doc-check` e `lint`. Sem rede externa e sem `http.Client`.

## Não conferido

Go 1.26.5 só no exemplo de mutex (as demais suítes só em 1.27.4); hipótese de M3 não medida; CI remoto ignorado por instrução; `report.html` não traz esta seção de verificações, só o `report.md`.
