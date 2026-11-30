# Code Review — PR #8

**PR:** [BE-F0-005: atribuição ao quadro do usuário](https://github.com/fsvxavier/gopherscope/pull/8)
**Merge:** `feat/BE-F0-005` → `feat/BE-F0-004` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 12:57:29

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (3)

### [M1] Pacote de teste externo (<módulo>_test) é classificado como dependency  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: exemplos F1 em go test
- **Área:** `analysis/origin.go:56-67 · analysis/origin.go:71-73`

**📋 Descrição**

originOf compara por elemento inteiro (correto para example.com/app2), mas o pacote de teste externo de um módulo raiz tem o caminho <módulo>_test, que não é igual ao módulo nem começa por <módulo>/. Sonda: com MainModule example.com/gopherscope-examples/leak, 'example.com/gopherscope-examples/leak.f' e '.leak.TestX.func1' dão user; 'example.com/gopherscope-examples/leak_test.TestX' dá dependency. O caso pedido (função .f dentro do módulo, teste no mesmo pacote) funciona; o de 'package leak_test' não. A regra R2 do RFC não cobre o sufixo _test (furo do acervo).

**💥 Impacto**

Se um exemplo ou detector da F1 colocar a função plantada em package <nome>_test, o quadro não vira user, o site cai em nearest e a atribuição ao usuário falha em silêncio.

**🔁 Como reproduzir**

originOf("example.com/gopherscope-examples/leak_test.TestX", Options{MainModule:"example.com/gopherscope-examples/leak"}) devolve dependency.

**✅ Exemplo de correção**

```
Registrar em RFC-0003 §10.1 que o sufixo _test do último elemento é removido antes de comparar, e em originOf: pkg = strings.TrimSuffix(pkg, "_test") antes do switch (depois da regra runtime).
```

**🧪 Testes de regressão**

Linha em TestOrigin: <módulo>_test.TestX => user; <módulo>2.F e <módulo>_testing.F => dependency.

**🔎 Validação**

Sonda executada em teste temporário (removido). Não corrigido por ser extensão de R2 que exige revisão registrada do RFC.

---

### [M2] Caminho relativo: primeira ocorrência de /<último-elemento-do-módulo>/ pode deixar diretório da máquina de build  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: R5 / PRJ-07 §3
- **Área:** `analysis/path.go:20-24`

**📋 Descrição**

relPath usa strings.Index e a primeira ocorrência de '/app/' (último elemento de MainModule). Sonda: MainModule example.com/app e arquivo /home/app/build/app/pkg/a.go dá 'build/app/pkg/a.go' (o esperado é pkg/a.go); /home/ci/build/app/pkg/a.go dá pkg/a.go. O atalho documentado cobre só checkout com nome diferente ou /v2, não este caso. O ramo /pkg/mod/ também vence o do módulo.

**💥 Impacto**

Diretórios da máquina de build vazam no relatório (PRJ-07 §3) quando o nome do módulo coincide com um diretório pai; o local mostrado fica errado.

**🔁 Como reproduzir**

relPath("/home/app/build/app/pkg/a.go", Options{MainModule:"example.com/app"}).

**✅ Exemplo de correção**

```
Preferir a ocorrência mais profunda que ainda deixe um caminho de pacote conhecido, ou, melhor, usar o diretório do módulo vindo de debug.BuildInfo/-trimpath; no mínimo documentar o limite no atalho e acrescentar o caso ao TestRelPath.
```

**🧪 Testes de regressão**

Caso em TestRelPath com o diretório pai de mesmo nome do módulo.

**🔎 Validação**

Sonda executada em teste temporário (removido). Não há resposta inequívoca (LastIndex quebra módulo com subdiretório de mesmo nome), então não corrigi.

---

### [M3] RFC-0003 §8 e DER-02 divergem no sentido de UserAttributedRatio; o código segue o DER  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: RFC-0003 §8 / DER-02
- **Área:** `analysis/attribution.go:102-122 · Arch/RFC/RFC-0003-analise-e-atribuicao.md:108,132 · Arch/DER/DER-02-entidades-do-relatorio.md:112`

**📋 Descrição**

RFC §8 (linha 108): 'fração de amostras sem quadro do usuário', em que fração alta sinaliza prefixo errado. DER-02 (linha 112): user_attributed_ratio = 'amostras com quadro do usuário'. O código devolve o lado 'com quadro', ponderado por valor, e a entrada §10.1 registra a escolha como 'decisão pendente do owner'. A autoridade é RFC > DER, então o RFC vale até revisão; o texto do RFC (alta = problema) fica invertido em relação ao nome do campo.

**💥 Impacto**

Um consumidor (detector de alerta de configuração, renderizador) que siga o RFC lerá a razão ao contrário.

**🔁 Como reproduzir**

Comparar as três fontes.

**✅ Exemplo de correção**

```
Recomendação: manter 'com quadro do usuário' (casa com o nome do campo e do DER-02) ponderado por valor (para heap, bytes e contagem de objetos divergem; contar amostras ignoraria a magnitude e não cabe na assinatura por nome de valor), e revisar RFC §8 para 'fração do valor atribuída ao usuário; fração baixa é sinal de prefixo errado'. O alerta passa a disparar por razão baixa. Atualizar DER-02 para 'fração do valor com quadro do usuário'.
```

**🧪 Testes de regressão**

Os testes atuais já cobrem 0, total zero, valor desconhecido; nada a acrescentar.

**🔎 Validação**

Leitura das três fontes. Decisão final é do owner.

---

## 🔵 Baixo (1)

### [B1] UserAttributedRatio fora de [0,1] com valores negativos (Delta, R8)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Revisão de borda
- **Área:** `analysis/attribution.go:111-121`

**📋 Descrição**

R8 mantém valores negativos em Delta; a soma com sinais mistos pode dar razão negativa, maior que 1 ou divisão por total próximo de zero. Hoje não há Delta em ProfileView, então não dispara.

**💥 Impacto**

Latente: razão sem sentido em perfil diferencial.

**🔁 Como reproduzir**

Amostras com valores +10 (usuário) e -5 (sem usuário): 10/5 = 2.

**✅ Exemplo de correção**

```
Considerar só valores positivos, ou documentar o limite no godoc.
```

**🧪 Testes de regressão**

Teste com valor negativo quando Delta existir.

**🔎 Validação**

Leitura do código.

---


## ❌ Descartados (falsos-positivos)

### [D1] Linha da função inlinada

- **Área:** `analysis/view.go · analysis/inline_test.go`

**Motivo:** go tool pprof -top -lines mostra main.hot nas linhas 18 a 21 (inline) e main.caller:31/32, igual a inline.expect.txt; Inlined marca toda Line menos a última.

---

### [D2] example.com/app2 sob example.com/app

- **Área:** `analysis/origin.go:71`

**Motivo:** Comparação por elemento inteiro; sonda confirma leak2.F como dependency.

---

### [D3] runtime antes de stdlib

- **Área:** `analysis/origin.go:59`

**Motivo:** internal/runtime/maps classificado como runtime; ordem R2 respeitada.

---


---

## Escopo, verificações e veredito (complemento da rodada 1)

**Revisado:** PR 8, branch `feat/BE-F0-005` (base `feat/BE-F0-004`), commit `4a76561`, tarefa BE-F0-005. Fundamentos: ADR-0005, RFC-0003 §10.1, §5 R2–R5, §8, DER-02, PRJ-07 §3. Skills: `.claude/skills/anti-hallucination`, `.claude/skills/pr-review/SKILL.md`, `.claude/skills/go-pprof-profiling/SKILL.md`.

**Verificações (todas verdes):**
- `make build test lint archtest doc-check acervo-check coverage-check`: exit 0; golangci-lint 0 issues; check_ids OK (58 IDs, 165 arquivos); check_order OK (56 tarefas); check_tarefas OK (56/56).
- `go vet ./...`, `gofmt -l .` sem saída; `go mod tidy && go mod verify` sem diff, `go 1.26.0`.
- `go test -race -timeout 30s -cover ./analysis/... -count=1`: 100.0%.
- Linha inlinada: `go tool pprof -top -lines analysis/testdata/inline.go1.27.pprof` mostra `main.hot` nas linhas 18-21 (inline) e `main.caller` em 31/32, igual ao gabarito `inline.expect.txt`.
- `ErrUnknownValue`: `ByUserFrame` e `UserAttributedRatio` testados (attribution_test.go:201, :217); `Total`, `TopFlat`, `TopCum` em view_test.go.
- Exemplos F1: com `MainModule=example.com/gopherscope-examples/<nome>`, `<módulo>.f`, `.f.func1`, `.(*T).M` e subpacotes são `user`; `<módulo>2.F` é `dependency`. `<módulo>_test.X` é `dependency` (achado M1).

**Documentação do código (AGENTS.md §7):** todo `.go` novo tem cabeçalho e godoc em inglês; atalhos documentados com `Shortcut:`. Sem ressalva.

**Sem conferência:** comportamento com módulos `/v2`, `vendor/` e `-trimpath` em perfis reais; perfis de heap/goroutine com Delta.

**Veredito: aprovado com ressalvas.** Nenhum defeito bloqueante. M1 e M2 são lacunas de regra/atalho a tratar antes da F1 ou registrar; M3 exige decisão do owner e revisão do RFC §8/DER-02. Nenhuma correção de código foi commitada nesta rodada.
