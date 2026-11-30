# Code Review — PR #38

**PR:** [BE-F2-003: autorização, limites, máscara de rótulos e recuperação de pânico](https://github.com/fsvxavier/gopherscope/pull/38)
**Merge:** `feat/BE-F2-003` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 03:45:03

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **6**.

---

## 🟠 Alto (1)

### [A1] Perfis brutos de sessão cancelada ou com erro saem sem máscara no download  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Segurança adversarial: caminho de erro de Collect
- **Área:** `gopherscope.go:105-110 · httpapi/routes.go:280-290 · collector/session.go:92`

**📋 Descrição**

Scope.session chamava maskRaws só depois do `if err != nil { return nil, raws, ... }`. Collect devolve os perfis já colhidos junto com ctx.Err() (cancelamento por DELETE ou timeout), e o runner guarda esses raws no Entry. GET /sessions/{id}/profiles/{kind} serve raw.Data em qualquer estado final, sem máscara.

**💥 Impacto**

Valor de rótulo sensível (user_id etc.) vaza pelo download do perfil bruto de uma sessão cancelada, contrariando RFC-0012 §5 R5 e T5.

**🔁 Como reproduzir**

Goroutine com pprof.Labels("user_id","secret"), sessão cpu-high janela 3s, ctx com timeout 1,5s: raws[cpu].Data contém "secret" (TestMaskOnCanceledSession falhava).

**✅ Exemplo de correção**

```
mover s.maskRaws(raws) para antes do `if err != nil` em Scope.session (aplicado no commit desta revisão).
```

**🧪 Testes de regressão**

TestMaskOnCanceledSession em gopherscope_maskcancel_test.go.

**🔎 Validação**

Repro empírico: teste falhou antes da correção e passa depois (go test -race -run TestMaskOnCanceledSession). CORRIGIDO na branch.

---

## 🟡 Médio (2)

### [M1] maskRaws faz parse de todo perfil antes do limite max_profile_bytes  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** R9: memória antes de recusar
- **Área:** `gopherscope.go:117-134 · analysis/bundle.go:85-98`

**📋 Descrição**

Em Load o perfil acima do limite é pulado antes do parse, mas no caminho de sessão maskRaws chama MaskProfileBytes (ParseData + Write) em todo raw, sem olhar maxProfileBytes. O perfil grande é inflado e reescrito na memória; depois continua baixável (Raw.Skipped só vem do coletor).

**💥 Impacto**

R9 (orçamento de memória) não vale no caminho de sessão; custo de memória 2x o perfil, mais descompressão sem limite.

**🔁 Como reproduzir**

Sessão com perfil bruto acima de WithMaxProfileBytes: maskRaws o decodifica por inteiro.

**✅ Exemplo de correção**

```
em maskRaws, se int64(len(r.Data)) > s.cfg.maxProfileBytes, descartar r.Data (nil) em vez de parsear; decisão do owner se o download some.
```

**🧪 Testes de regressão**

teste com WithMaxProfileBytes(1024) e raw de 4 KiB: maskRaws não chama ParseData e o raw não sai no download.

**🔎 Validação**

Leitura de código; não corrigido por mudar o comportamento do download (não inequívoco).

---

### [M2] Traço de execução sem máscara e baixável  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco: trace sem máscara
- **Área:** `gopherscope.go:121-124 · httpapi/routes.go:280-290`

**📋 Descrição**

maskRaws pula KindTrace e o download serve o traço inteiro. O próprio RFC-0012 §10.1(c) registra a lacuna (trace.Log tem rótulos próprios). O conteúdo exato de um traço do Go 1.26 não foi conferido por mim.

**💥 Impacto**

Mensagens de trace.Log, nomes de task e region podem carregar dado sensível e saem por /profiles/trace para quem passa no autorizador.

**🔁 Como reproduzir**

Receita com trace e programa que chama trace.Log(ctx,"k","user@x"); baixar /profiles/trace.

**✅ Exemplo de correção**

```
ou não servir o traço por padrão (404 salvo opção explícita), ou documentar o risco no guia de segurança; registrar como decisão do owner.
```

**🧪 Testes de regressão**

teste de rota: GET /profiles/trace conforme a decisão.

**🔎 Validação**

Lacuna documentada no RFC; risco avaliado por leitura, não reproduzido.

---

## 🔵 Baixo (3)

### [B1] WithMaskedLabels() sem argumentos desliga a máscara e substitui o padrão  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: máscara
- **Área:** `options.go (WithMaskedLabels) · analysis/mask.go:25-27`

**📋 Descrição**

Lista vazia é aceita; MaskLabels e maskRaws tratam lista vazia como 'não mascara nada'. WithMaskedLabels("user") também deixa de mascarar token, email, authorization.

**💥 Impacto**

Desligamento acidental da proteção por engano de configuração; o godoc diz 'em lugar de' mas não avisa.

**🔁 Como reproduzir**

New(WithMaskedLabels()) e sessão com rótulo user_id.

**✅ Exemplo de correção**

```
rejeitar lista vazia com erro, ou documentar que WithMaskedLabels() desliga a máscara.
```

**🧪 Testes de regressão**

TestMaskedLabelsEmpty em options_test.go.

**🔎 Validação**

Leitura de código.

---

### [B2] TestClosedByDefault usa tabela escrita à mão  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão da tarefa
- **Área:** `httpapi/auth_test.go:93-125`

**📋 Descrição**

A tarefa pede teste 'gerado a partir da tabela de rotas'. O ServeMux não enumera padrões; a lista é manual e uma rota nova não entra no teste sozinha. Mitiga: authorize envolve todo o handler, antes do mux.

**💥 Impacto**

Regressão futura de ordem dos middlewares é pega (404/405 testados), mas rota nova não é listada.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
manter a lista de padrões em uma variável usada por routes() e pelo teste.
```

**🧪 Testes de regressão**

o mesmo teste, lendo a variável.

**🔎 Validação**

Leitura de código.

---

### [B3] max_profile_bytes mede bytes comprimidos; limite de janela sem guarda de estouro  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: MaxProfileBytes / limites
- **Área:** `analysis/bundle.go:86 · httpapi/runner.go:63 · httpapi/limits.go:52`

**📋 Descrição**

O limite compara len(Data) (gzip), então um perfil pequeno pode inflar muito. Com MaxCPUWindow zero (só via httpapi.Config direto) uma janela de centenas de anos estoura Window+PairGap+margem. O Scope nunca zera esses limites.

**💥 Impacto**

Só atinge uso direto de httpapi ou perfis de origem não confiável (Analyze offline).

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
limitar a descompressão em MaskProfileBytes/parse; validar janela > 0 e < máximo absoluto em New.
```

**🧪 Testes de regressão**

fuzz de gzip inflado; janela 9999999h com limite zero.

**🔎 Validação**

Leitura de código.

---


## ❌ Descartados (falsos-positivos)

### [D1] Autorização depois do corpo ou do Busy

- **Área:** `httpapi/handler.go:70`

**Motivo:** authorize é o primeiro middleware; TestAuthBeforeBody e TestDeniedLearnsNothing (novo) provam 0 bytes lidos e 403 genérico mesmo com sessão ocupada.

---

### [D2] Ator forjável pelo cliente

- **Área:** `options.go · gopherscope.go:164-180`

**Motivo:** O ator vem de slot no contexto do servidor preenchido só pelo autorizador; TestActorNotFromRequest (novo) com X-Actor forjado dá ator vazio.

---

### [D3] Corrida no limitador

- **Área:** `httpapi/runner.go:55-80`

**Motivo:** checagem de Busy, intervalo e registro na mesma seção crítica; TestConcurrentStartsOnePasses (novo) com 16 POSTs: um 202, 15 409.

---

### [D4] Comparação de token em tempo constante

- **Área:** `-`

**Motivo:** Não há token na biblioteca: o autorizador é do serviço. Nada a comparar.

---

### [D5] Pânico do autorizador abre rota

- **Área:** `httpapi/auth.go`

**Motivo:** Falha fechada: nada é escrito nem chamado (TestAuthorizerPanicFailsClosed, novo).

---


---

## Veredito e verificação (revisão de segurança, BE-F2-003)

**Veredito: aprovado com ressalvas.** O achado Alto (A1) foi corrigido nesta revisão (commit na branch, com teste); M1 e M2 ficam como ressalvas para decisão do owner; B1 a B3 são recomendações.

Revisado: PR #38, branch `feat/BE-F2-003`, tarefa BE-F2-003, contra RFC-0012 (§10.1, R1 a R5, R7, R9), ADR-0011, PRJ-07 e RFC-0009.

Verificações rodadas no worktree (saída resumida):

| Comando | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check integration` | todos exit 0; lint 0 issues; cobertura 99,4% (limiar 98%); acervo OK (60 IDs, 58 tarefas) |
| `go test -race -timeout 30s -count=5 ./httpapi/ ./analysis/ .` | httpapi e analysis ok; o módulo raiz estoura os 30 s porque 5 repetições somam mais de 40 s (cada uma leva cerca de 8 s); com `-timeout 120s` passa (`ok 40.4s`). Não é falha de teste |
| `bash tools/checktree.sh`; `go vet ./...`; `gofmt -l .`; `go mod tidy && go mod verify` | ok; sem saída; sem diff; all modules verified |

Provas de segurança conferidas ou acrescentadas: fechado por padrão em todas as rotas, `/healthz` e 404/405 incluídos (T1); `authorize` é o primeiro middleware, antes do corpo (0 bytes lidos) e do Busy; corpo da recusa genérico, motivo só no log; ator vem de slot do servidor, não forjável por cabeçalho; limitador sob um mutex (16 POSTs simultâneos: 1 aceito); `Retry-After` arredondado para cima; pânico de detector vira `not_evaluated`, de análise vira erro, processo vive. Novos testes: `TestMaskOnCanceledSession`, `TestActorNotFromRequest`, `TestDeniedLearnsNothing`, `TestAuthorizerPanicFailsClosed`, `TestConcurrentStartsOnePasses`.

Documentação do código (§7): godoc das rotas em inglês, cabeçalho de arquivo presente (`make doc-check` ok). Arquivos fora de `Arquivos:` (`gopherscope.go`, `httpapi/handler.go`, `routes.go`, `runner.go`, `analysis/bundle.go`, `origin.go`, `example_test.go`, 3 RFCs): justificados em RFC-0012 §10.1 (um store e um runner por Scope, máscara em `Load`); a tarefa dizia "Nenhum outro arquivo", então a diferença deve constar na entrega.

Sem conferência: conteúdo real de um traço do Go 1.26 (M2); CI remoto (ignorado por instrução); `make live`.
