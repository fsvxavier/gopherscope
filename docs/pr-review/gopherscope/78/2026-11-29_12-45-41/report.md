# Code Review — PR #78

**PR:** [BE-F4-006: calibrar os limiares padrão](https://github.com/fsvxavier/gopherscope/pull/78)
**Merge:** `feat/BE-F4-006` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 12:45:41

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

### [M1] Limiares com perfil gravado e cobaia ficam como 'não calibrado' (io.nplus_share medível)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `detector/calibration_integration_test.go:61-68 · detector/calibration_integration_test.go:229-241`

**📋 Descrição**

A tarefa pede margem em todo cobaia. O teste calibra só 6 limiares e lista ~40 como 'não calibrado', com um motivo genérico ('a métrica do limiar não foi mapeada a um par'). Há perfil gravado que permite medir: nplus.cpu e nplus.fixed.cpu (detector/ioint/testdata) com a evidência sql_share de io.n_plus_one. Acrescentando {prog:nplus, code:io.n_plus_one, thr:io.nplus_share, metric:sql_share, cpu:true} à tabela samples, TestMargins passa: padrão 0,6; defeito 1,0 (margem 1,67); corrigida sem evidência; referência 0 (sem SQL).

**💥 Impacto**

A calibração de io.* fica sem número e sem revisão em RFC-0007 §10.1; a margem 1,67 está perto do piso de 1,5 e só se sabe medindo.

**🔁 Como reproduzir**

Acrescentar a linha acima em samples (e o import do cobaia nplus) e rodar go test -tags=integration -run TestMargins/io.nplus_share -v ./detector/.

**✅ Exemplo de correção**

```
{prog: "nplus", code: "io.n_plus_one", thr: "io.nplus_share", metric: "sql_share", cpu: true},
```

**🧪 Testes de regressão**

O próprio TestMargins; registrar a margem em RFC-0007 §10.1.

**🔎 Validação**

Medido na revisão com a alteração acima (revertida depois); saída: 'io.nplus_share: padrão 0.6; defeito 1 (margem 1.67); corrigida 0; referência 0 (margem ∞)'. Outros candidatos (cpu.busy_core_fraction com busyloop, mem.leak_*, conc.*) não foram verificados: a tentativa com busyloop não disparou o trecho marcado e não há versão corrigida gravada.

---

### [M2] A causa dada para a margem não medida da versão corrigida não se sustenta  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `Arch/RFC/RFC-0004-detectores-de-cpu.md (§10.1, linha 'margem da versão corrigida') · detector/calibration_integration_test.go:176-193`

**📋 Descrição**

O §10.1 diz que a versão corrigida dá zero achado 'porque a sessão fica abaixo de cpu.min_cpu_total'. Na revisão, com cpu.min_cpu_total = 0 além do limiar em 0, o resultado é o mesmo (corrigida 0, sem evidência) nas seis linhas. Logo o piso de sessão não é a causa, ou não é a única. A conta 'fixed > padrão/1,5' do TestMargins é vacuamente verdadeira (0 > x nunca).

**💥 Impacto**

O leitor do RFC recebe uma explicação não verificada (ADR-0015); a margem do lado corrigido não está medida, só o 'fica quieto'.

**🔁 Como reproduzir**

Em measured, defina th["cpu.min_cpu_total"] = 0 e rode go test -tags=integration -run TestMargins -v ./detector/: 'corrigida 0 (com evidência: false)' em todas as linhas.

**✅ Exemplo de correção**

```
Trocar a frase do §10.1 por 'a versão corrigida não tem sítio acima de zero com o limiar em 0; a causa não foi investigada' (revisão em §10.1, sem tocar a tabela), ou medir a fração do mesmo sítio no corrigido e registrá-la.
```

**🧪 Testes de regressão**

TestMargins passa a registrar, na versão corrigida, o maior valor de qualquer sítio (não só o dos achados).

**🔎 Validação**

Experimento local na revisão (revertido).

---

## 🔵 Baixo (3)

### [B1] Lacuna PRJ-11 pula também as checagens que passam (defeito e corrigida)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `detector/calibration_integration_test.go:190-192 · detector/calibration_integration_test.go:261-263`

**📋 Descrição**

Para cpu.serialization_share e mem.churn_share o subteste faz t.Skipf antes de checar defeito >= 1,5*padrão e corrigida <= padrão/1,5, e TestFixedStaysQuiet também pula. Só a referência é a lacuna; as outras duas condições valem e hoje não são testadas para esses dois limiares (medidas: defeito 6,57 e 10,0).

**💥 Impacto**

Regressão no lado do defeito ou da corrigida desses dois limiares passa despercebida.

**🔁 Como reproduzir**

Alterar o padrão de cpu.serialization_share para 0,9 e rodar TestMargins: o subteste continua 'SKIP'.

**✅ Exemplo de correção**

```
Mover o Skipf para depois dos dois t.Errorf, ou conferir só a referência quando s.gap != "".
```

**🧪 Testes de regressão**

TestMargins/cpu.serialization_share e mem.churn_share falham com padrão 0,9.

**🔎 Validação**

Leitura do código nas linhas citadas.

---

### [B2] TestReferenceHealthy e TestReferenceStable rodam ao vivo  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `internal/testprog/reference/reference_integration_test.go:46 · :61`

**📋 Descrição**

Os dois testes colhem perfis ao vivo (janelas de 2 s, três sessões); levam ~9,5 s com -race, dentro dos 30 s, mas dependem da carga da máquina de CI. O foco pedia testes determinísticos: os de margem, de versão corrigida e de tabela são (perfis gravados); estes dois são o requisito do Passo 1 da tarefa, então é uma observação, não um desvio.

**💥 Impacto**

Possível intermitência em CI lento; sem falha observada (ok em 9,5 s).

**🔁 Como reproduzir**

go test -tags=integration -race -timeout 30s -count=1 ./internal/testprog/reference/

**✅ Exemplo de correção**

```
Nenhuma correção pedida; se houver flake, usar o perfil gravado de reference.cpu para o Healthy.
```

**🧪 Testes de regressão**

Repetir em -count=3 no CI.

**🔎 Validação**

go test ... ok (9,504 s).

---

### [B3] Parser de tabela: limitações não declaradas no código  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `detector/calibration_integration_test.go:300-340 · :386-420`

**📋 Descrição**

readTable só lê a tabela que começa por '| Limiar | Padrão |' e pára na primeira linha sem '|'; TestDefaultsMatchRFC não lê §10.1 (o comentário de TestDefaultsMatchRFC diz que a revisão de §10.1 é aplicada depois da tabela, mas nada a aplica); só limiares de detector com sufixo único dentro da área. A tabela do RFC é a fonte e, como os padrões não mudaram, o teste é coerente hoje. Se um padrão mudar por §10.1, o teste falhará a favor da tabela, ao contrário do que o comentário afirma. TestEveryThresholdDocumented basta o nome em qualquer lugar do texto de qualquer RFC (substring com crases), por isso é fraco: um nome citado em prosa conta como 'linha'.

**💥 Impacto**

Comentário promete mais que o teste faz; a segunda direção ('toda linha tem limiar') é de TestDefaultsMatchRFC, o que está dito.

**🔁 Como reproduzir**

Mudar um padrão no código para o valor de uma revisão de §10.1 sem editar a tabela: o teste falha.

**✅ Exemplo de correção**

```
Corrigir o comentário de TestDefaultsMatchRFC ('não lê §10.1; ao mudar um padrão, a tabela recebe a marca') e declarar as limitações (só tabela; só limiares de detector; documentação por menção) no comentário de TestEveryThresholdDocumented.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Leitura do código; testes passam hoje.

---


## ❌ Descartados (falsos-positivos)

### [D1] Lacuna de cpu.serialization_share seria falsa (existe t entre 0,61 e 0,66 em go1.27)

- **Área:** `Arch/RFC/RFC-0004 §10.1`

**Motivo:** Em go1.26 a referência dá 0,517 e o intervalo é vazio (t >= 0,775 e t <= 0,66); a lacuna vale nas duas versões.

---

### [D2] Perfis defeituosos existentes alterados

- **Área:** `testdata`

**Motivo:** git diff origin/develop --stat: todos os .pprof são arquivos novos (0 -> N bytes); nenhum existente mudou.

---

### [D3] RFC editado fora de §10.1

- **Área:** `Arch/RFC`

**Motivo:** O diff de RFC-0004/0005 e PRJ-11 só acrescenta linhas (8, 4 e 1).

---

### [D4] tools/record quebra make record

- **Área:** `tools/record/main.go`

**Motivo:** O modo 'only <prog>' é aditivo; sem argumento o fluxo é o mesmo (recordDeadlock e todo o plano); go test de tools/record verde.

---


## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas** (M1 e M2 a tratar ou registrar; B1 a B3 opcionais). PR 78, branch feat/BE-F4-006, tarefa BE-F4-006.

- `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check`: todos exit 0 (cobertura 98,7%; lint 0 issues; acervo OK; rbcheck 22 códigos).
- `go test -tags=integration -race -timeout 30s -count=1 ./detector/ ./internal/testprog/...`: ok (detector 4,1 s; testprog 6,9 s; reference 9,5 s).
- Margens medidas (go atual): hot_flat 6,45/18,45; regex 41,4/∞; logging 9,8/∞; gc 1,82/10,25; serialization 6,57/0,37 (lacuna); churn 10,0/0,21 (lacuna). Margem do código: defeito >= 1,5x e referência <= padrão/1,5 (correto).
- Perfis novos: todos arquivos novos (git diff origin/develop --stat); nenhum perfil existente mudou; vieram de `tools/record only <prog>`.
- RFC: só acréscimos em §10.1 de RFC-0004/0005 e uma linha em PRJ-11 (R-DET-05); padrões inalterados, coerentes com a tabela.
- Documentação godoc e cabeçalhos: `make doc-check` ok; sem número mágico além de minMargin e calWindow, nomeados.
