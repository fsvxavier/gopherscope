# Code Review — PR #30

**PR:** [docs: ADR-0022 testes ao vivo de servidor com Docker e testcontainers-go (+ BE-F1-019)](https://github.com/fsvxavier/gopherscope/pull/30)
**Merge:** `docs/ADR-0022-testes-com-container` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 22:02:00

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **9**.

---

## 🟠 Alto (1)

### [A1] BE-F1-019 não define consulta nem esquema que funcionem contra Postgres real  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-019.md:12-13,23-29 · BE-F1-014 internal/testprog/sqlpool/main.go:47-55 · internal/testprog/nplus/main.go:33`

**📋 Descrição**

As cobaias de BE-F1-014 foram escritas para o driver falso: sqlpool consulta 'SELECT 1' (a latência de 5 s vem do driver em memória) e nplus consulta 'SELECT value FROM items WHERE id = ?' (placeholder '?' e tabela items sem esquema). Contra Postgres via pgx/stdlib, 'SELECT 1' volta em milissegundos e o pool nunca acumula esperando; '?' não é placeholder do Postgres ($1) e a tabela items não existe. A tarefa e o ADR dizem só que a conexão e a URL passam por parâmetro e que os nomes ficam para a tarefa; nada diz que a consulta ao vivo precisa segurar a conexão (por exemplo pg_sleep) nem como criar e popular items.

**💥 Impacto**

T2 e T4 ao vivo (TestSQLPoolLive, TestNPlusLive) não conseguem passar do jeito que a tarefa manda; o executor tem de inventar consulta e esquema, contra AGENTS.md §3 (não inventar) e contra o requisito de a tarefa ser executável só com as referências dela.

**🔁 Como reproduzir**

Ler as duas cobaias em feat/BE-F1-014 e comparar com o enunciado de Passo 1/Passo 3 da BE-F1-019.

**✅ Exemplo de correção**

```
Acrescentar ao Passo 3: sqlpool ao vivo usa 'SELECT pg_sleep(5)' (ou equivalente) com SetMaxOpenConns(1); nplus ao vivo usa placeholder $1, e o TestMain cria e popula items (50 linhas) com SQL próprio; dizer como a cobaia recebe a consulta (parâmetro ou constante) sem importar database/sql.
```

**🧪 Testes de regressão**

TestSQLPoolLive e TestNPlusLive exigem o achado na linha marcada; TestFixedVersionsClean exige ausência.

**🔎 Validação**

Leitura das cobaias na branch feat/BE-F1-014 (commit 66a1796) e de BE-F1-019.md. Não há execução real de container nesta revisão.

---

## 🟡 Médio (3)

### [A2] Mecanismo de 'parâmetro' das cobaias é incompatível com testprog.Program e não está especificado  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-019.md:12-13 · ADR-0022 item 10 · BE-F1-014 internal/testprog/harness.go:30-35`

**📋 Descrição**

testprog.Program tem Run e Fixed com assinatura func(ctx context.Context), registrados em init. Receber DSN ou URL 'por parâmetro' exige uma entrada exportada (construtor que devolve Program, ou Run/Fixed que recebem a conexão) em cada pacote cobaia, e o satélite precisa importá-la. O texto 'recebem o alias DB do wrapper do satélite' também induz erro: o módulo raiz não pode importar tests/live/pkg/pgdb; como pgdb.DB e sqltest.DB são o mesmo tipo (sql.DB), a cobaia só precisa aceitar *sqltest.DB.

**💥 Impacto**

O executor pode criar uma API exportada nas cobaias sem regra, ou tentar importar o satélite no raiz (proibido por ADR-0017 item 5).

**🔁 Como reproduzir**

Comparar ADR-0022 item 10 e BE-F1-019 Arquivos/Interfaces com harness.go.

**✅ Exemplo de correção**

```
Dizer na tarefa: cada cobaia ganha uma função exportada (por exemplo NewProgram(db *sqltest.DB, ...) testprog.Program), Run e Fixed continuam como estão para os testes em processo; retirar a frase 'recebem o alias DB do wrapper do satélite'.
```

**🧪 Testes de regressão**

Os testes em processo existentes continuam verdes (make integration).

**🔎 Validação**

Leitura de harness.go e das quatro cobaias na branch feat/BE-F1-014.

---

### [M1] ADR item 8 e Passo 1 supõem testcontainers.SkipIfProviderIsNotHealthy, que não atende ao próprio texto  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/ADR/backend/ADR-0022-testes-ao-vivo-com-container.md:34 · Arch/Plano/Backend/Tarefas/F1/BE-F1-019.md:30-31`

**📋 Descrição**

No código da v0.45.0 (testing.go:25-43), SkipIfProviderIsNotHealthy(t *testing.T) chama t.Skipf com texto fixo em inglês ('Docker is not running...'), não honra LIVE_REQUIRED e só pode ser chamada dentro de um teste (não no TestMain, onde a subida única acontece). O ADR pede 'Docker indisponível: <erro>' e falha com LIVE_REQUIRED=1. O ADR admite que 'a tarefa confere o comportamento real', mas a frase 'A checagem usa SkipIfProviderIsNotHealthy' fica como decisão.

**💥 Impacto**

Se o executor seguir o ADR literalmente, o motivo do pulo e o LIVE_REQUIRED não funcionam. Além disso, TestRequiredFailsWithoutDocker ('o teste falha') não pode ser um teste que passa no go test sem um processo auxiliar ou uma função pura de decisão (pular ou falhar), e a tarefa não diz como simular a falta de Docker (por exemplo DOCKER_HOST inválido).

**🔁 Como reproduzir**

go doc e leitura de testing.go na v0.45.0; comparar com ADR item 8.

**✅ Exemplo de correção**

```
Trocar a frase por: o harness guarda o erro da subida no TestMain; cada teste chama uma função de pkg/ctr que faz t.Skipf('Docker indisponível: %v', err) ou t.Fatalf se LIVE_REQUIRED=1; SkipIfProviderIsNotHealthy pode ser usada apenas como sonda.
```

**🧪 Testes de regressão**

Teste da função de decisão com tabela (erro nulo, erro e LIVE_REQUIRED vazio, erro e LIVE_REQUIRED=1); execução de make live com DOCKER_HOST inválido.

**🔎 Validação**

go doc github.com/testcontainers/testcontainers-go.SkipIfProviderIsNotHealthy e leitura da fonte em $GOMODCACHE.

---

### [M2] Conflito de merge com o PR #29 em RFC-0007 §10.1  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/RFC/RFC-0007-detectores-de-io-e-integracao.md (§10.1)`

**📋 Descrição**

O PR troca a linha 'Nenhuma.' de §10.1 por uma entrada; o PR #29 (feat/BE-F1-014) acrescenta várias entradas na mesma seção. git merge-tree --write-tree entre as duas branches reporta CONFLICT (content) nesse arquivo.

**💥 Impacto**

Quem mergear o segundo PR resolve à mão; risco de perder a entrada do ADR-0022 ou do #29.

**🔁 Como reproduzir**

git merge-tree --write-tree --name-only HEAD feat/BE-F1-014 no worktree do ADR-0022.

**✅ Exemplo de correção**

```
Ao mergear, manter as entradas do #29 e acrescentar a de 2026-11-26 (ADR-0022) depois delas.
```

**🧪 Testes de regressão**

Nenhum: conferência manual do arquivo após o merge e check_ids.py.

**🔎 Validação**

Saída do git merge-tree: 'CONFLICT (content): Merge conflict in Arch/RFC/RFC-0007-...md'.

---

## 🔵 Baixo (5)

### [B1] Totais antigos em README.md e PRD.md  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `README.md:68 · PRD.md:126`

**📋 Descrição**

README.md dizia 'fila de 57 tarefas' e PRD.md dizia '57 tarefas, 102,5 pessoas-dia'. Os totais corretos após a BE-F1-019 são 58 e 105,5 (soma dos arquivos de Tarefas/: 58 tarefas, 105,5 pd; F1 = 19 tarefas, 37 pd).

**💥 Impacto**

Documentos de entrada do projeto contradizem next_steps.md e roadmap.md.

**🔁 Como reproduzir**

grep -rnE '57 tarefas|102,5' --include=*.md .

**✅ Exemplo de correção**

```
Corrigido nesta revisão: README.md:68 para 58 tarefas; PRD.md:126 para 58 tarefas, 105,5 pessoas-dia.
```

**🧪 Testes de regressão**

check_ids.py, check_order.py e check_tarefas.py continuam verdes.

**🔎 Validação**

Soma das estimativas dos 58 arquivos de Tarefas/ por awk: 105,5 pd; por fase F0 14,5, F1 37, F2 19,5, F3 21,5, F4 13.

---

### [B2] ADR item 9 diz que o workflow é atualizado 'nesta decisão', mas ci.yml não muda no PR  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/ADR/backend/ADR-0022-testes-ao-vivo-com-container.md:32`

**📋 Descrição**

O PR é só acervo; o job de CI é criado pela BE-F1-019 (Passo 7).

**💥 Impacto**

Leitura enganosa sobre quando o CI passa a ter o job.

**🔁 Como reproduzir**

git diff --stat develop...HEAD (ci.yml ausente).

**✅ Exemplo de correção**

```
Corrigido nesta revisão: 'o workflow é atualizado na BE-F1-019'.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Texto do ADR e do Passo 7.

---

### [B3] Passo 5 da BE-F1-019 espera falha de r6 que o ADR item 12 diz que já existe  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/Plano/Backend/Tarefas/F1/BE-F1-019.md:37 · internal/archtest/archtest_test.go:191`

**📋 Descrição**

checkRules aplica r3 a r6 a todo módulo achado por findModules; logo a fixture de r6 no satélite passa de imediato, sem fase vermelha. O 'make archtest reprova antes de a regra estar ligada' não ocorre.

**💥 Impacto**

O executor pode procurar ligar uma regra que já está ligada, ou achar que o passo falhou.

**🔁 Como reproduzir**

Ler checkRules/findModules.

**✅ Exemplo de correção**

```
Reescrever o Passo 5 como teste de regressão: a fixture é nova e deve produzir r6; sem passo vermelho obrigatório.
```

**🧪 Testes de regressão**

Fixture tests/live/ com import de pgx fora de pkg/ gera 'r6'.

**🔎 Validação**

Leitura de archtest_test.go:191-240.

---

### [B4] ADR-0022 não declara a relação com ADR-0017 itens 5 e 10  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/ADR/backend/ADR-0022-testes-ao-vivo-com-container.md:7,31 · Arch/ADR/backend/ADR-0017-*.md itens 5 e 10`

**📋 Descrição**

ADR-0017 item 5 enumera os satélites (sem tests/live) e item 10 diz que as cobaias 'não são importáveis de fora'. O ADR-0022 item 11 mostra, corretamente, que o satélite dentro da árvore pode importá-las (conferi: módulo temporário compila dentro da árvore e falha em example.com/other), mas não cita os itens 5 e 10 em Referências nem diz que complementa o ADR-0017.

**💥 Impacto**

Leitor do ADR-0017 não encontra tests/live; sem conflito real.

**🔁 Como reproduzir**

Comparar os dois ADRs.

**✅ Exemplo de correção**

```
Acrescentar ADR-0017 (itens 5, 9, 10 e 11) às Referências e uma frase 'complementa ADR-0017 item 5 com tests/live'.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Teste do import interno feito nesta revisão.

---

### [B5] ADR item 7 supõe que a subida do container conta no -timeout 30s  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** pr-review (revisão manual contra a fonte)
- **Área:** `Arch/ADR/backend/ADR-0022-testes-ao-vivo-com-container.md:30 (item 7), Contexto · BE-F1-019.md:18,53`

**📋 Descrição**

O alarme de -timeout começa em m.Run, depois do TestMain. Conferi com um TestMain que dorme 3 s sob -timeout 2s: o pacote passou em 3,5 s. A subida única no TestMain portanto não conta; contam as janelas de coleta dos testes (cerca de 2 s cada, como em internal/iolive): o plano tem 8 testes com coleta, cerca de 18 s, com margem pequena. A premissa conservadora é inofensiva, mas o aceite 'tempo medido cabe em 30 s' deve medir só os testes.

**💥 Impacto**

Nenhum bloqueio; só a precisão do critério.

**🔁 Como reproduzir**

go test -timeout 2s com TestMain de 3 s.

**✅ Exemplo de correção**

```
Opcional: registrar no ADR que o TestMain fica fora do alarme e que a margem real é a soma das janelas.
```

**🧪 Testes de regressão**

Medição na entrega da BE-F1-019.

**🔎 Validação**

Experimento no scratchpad.

---


## ❌ Descartados (falsos-positivos)

### [D1] Versões citadas incorretas

- **Área:** `ADR-0022 Versões conferidas`

**Motivo:** Refutado: v0.45.0 (testcontainers-go e postgres), pgx v5.13.0, postgres:18.7-alpine, golang:1.27.4-alpine e alpine:3.24 existem; datas e GoVersion batem.

---

### [D2] APIs citadas inexistentes

- **Área:** `ADR-0022 item 6`

**Motivo:** Refutado: postgres.Run, BasicWaitStrategies, ConnectionString, WithSQLDriver, CleanupContainer, SkipIfProviderIsNotHealthy, FromDockerfile, WithDockerfile, wait.ForListeningPort, WithExposedPorts, WithWaitStrategy e Endpoint existem na v0.45.0 com as assinaturas citadas.

---

### [D3] Alias DB incoerente com pkg/sqltest

- **Área:** `ADR-0022 item 3`

**Motivo:** Refutado: pkg/sqltest/driver.go:28 declara type DB = sql.DB; o alias do satélite é o mesmo tipo.

---


## Revisado, verificações e veredito

- **Revisado:** PR #30, branch `docs/ADR-0022-testes-com-container` (head e37ecd3, base `develop`), tarefa BE-F1-019, ADR-0022. Somente acervo; nenhum `.go` alterado, então testes, lint e doc-check do Go não se aplicam.
- **Validadores do acervo (após as correções desta revisão):** `check_ids.py` OK (60 IDs registrados, 169 arquivos); `check_order.py` OK (58 tarefas, 57 dependências); `check_tarefas.py` OK (58/58).
- **Totais:** 58 tarefas e 105,5 pd conferidos pela soma dos arquivos de `Tarefas/` e nas tabelas de `next_steps.md` e `roadmap.md`; `README.md` e `PRD.md` estavam com 57 e 102,5 e foram corrigidos (B1).
- **Versões e APIs (v0.45.0, `go doc` e quickstart do site):** conferidas, ver descartados D1 a D3. Itens `SkipIfProviderIsNotHealthy` (M1) e `Endpoint`, `WithExposedPorts`, `WithWaitStrategy` batem com o quickstart.
- **Não conferido:** subida real de container e tempo de `make live` (sem execução nesta revisão); se R3 dispara contra Postgres real (CPU de `database/sql` pode ficar abaixo de `nplus_min_share`); `features/wait/` do site responde 404.
- **Correções feitas nesta revisão (texto):** `README.md:68`, `PRD.md:126`, ADR-0022 item 9.
- **Veredito: aprovado com ressalvas.** A decisão do ADR está registrada fielmente e não contradiz ADR-0002, ADR-0012, ADR-0017 §11 nem AGENTS.md §3. As ressalvas A1, A2 e M1 devem entrar na BE-F1-019 antes de ela ser executada; M2 é para o momento do merge.
