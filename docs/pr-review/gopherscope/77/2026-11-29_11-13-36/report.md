# Code Review — PR #77

**PR:** [BE-F4-005: custo de coleta e de análise medido](https://github.com/fsvxavier/gopherscope/pull/77)
**Merge:** `feat/BE-F4-005` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 11:13:36

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **7**.

---

## 🟡 Médio (3)

### [M1] Texto de PRJ-09 §2 e docs/overhead.md podia levar a ler +190 a +270 pontos como custo de uso  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desempenho
- **Área:** `Arch/Projeto/PRJ-09_OPERACAO_E_CUSTO_DE_COLETA.md:11-15 · docs/overhead.md:73-77`

**📋 Descrição**

A tabela trazia Δ CPU de sessão contínua (heap +196, goroutineleak +268, threadcreate +269) com uma frase de ressalva em meio ao texto. As fases de perfil instantâneo repetem a sessão sem parar (1 185 a 29 196 sessões em 60 s); isso é pior caso artificial, não custo de uso.

**💥 Impacto**

Quem decide ligar a ferramenta em produção leria que goroutine ou heap custam 2 núcleos.

**🔁 Como reproduzir**

Ler a tabela de PRJ-09 §2 sem a ressalva.

**✅ Exemplo de correção**

```
Aviso em destaque antes da tabela e estimativa de uso real (CPU por sessão x sessões por minuto / 60 000): heap 0,12 ponto, goroutine 0,01 ponto a 1 sessão por minuto.
```

**🧪 Testes de regressão**

Revisão de texto; grep por 'pior caso artificial' em PRJ-09 §2 e docs/overhead.md §3.

**🔎 Validação**

Corrigido no commit desta revisão. CPU por sessão vem de docs/overhead/overhead.json; a estimativa de uso real é calculada, não medida, e o texto diz isso.

---

### [M2] Ambiguidade de '5% de CPU' sem leitura proposta  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desempenho
- **Área:** `docs/overhead.md:143`

**📋 Descrição**

O texto listava as linhas nas duas leituras (pontos de um núcleo e aumento relativo) sem explicar que a leitura relativa depende da carga de referência (linha de base de 13,5%).

**💥 Impacto**

A decisão do owner ficava sem critério.

**🔁 Como reproduzir**

Ler §6.

**✅ Exemplo de correção**

```
Acrescentado: leitura A (pontos, independente da carga) e B (relativa, dependente da carga), com a proposta de usar A sobre o uso real estimado; full a 1 sessão por minuto dá 0,8 ponto (A) e cerca de 6% (B). A decisão continua do owner.
```

**🧪 Testes de regressão**

Revisão de texto.

**🔎 Validação**

Contas conferidas contra overhead.json (484 ms por sessão de full; linha de base 13,5%).

---

### [M3] TestOverheadSmoke levava cerca de 25 s sob -race (limite 30 s)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão de desempenho
- **Área:** `tools/overhead/main_test.go:14`

**📋 Descrição**

Duração de 2 s por fase, mais aquecimento, linha de base inicial e final: 24 s de parede mais o excesso das sessões.

**💥 Impacto**

Teste instável perto do -timeout 30s em máquina mais lenta.

**🔁 Como reproduzir**

go test -race -timeout 30s ./tools/overhead/ com a duração antiga.

**✅ Exemplo de correção**

```
Duração de 500 ms por fase; o teste passou a exigir também sessões > 0 em cada linha, para manter a prova.
```

**🧪 Testes de regressão**

O próprio TestOverheadSmoke: 9 linhas, linha de base presente e ao menos uma sessão por perfil.

**🔎 Validação**

go test -race -timeout 30s ./tools/overhead/ -> ok 7,2 s.

---

## 🔵 Baixo (4)

### [B1] syscall.Getrusage sem build tag; falha silenciosa devolvia CPU 0  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão de portabilidade
- **Área:** `tools/overhead/main.go (cpuTime) · tools/overhead/cpu_unix.go · tools/overhead/cpu_other.go`

**📋 Descrição**

Em sistema sem Getrusage o pacote não compilava; em erro de Getrusage devolvia 0 sem aviso.

**💥 Impacto**

go build ./... quebrava no Windows; CPU zero silencioso.

**🔁 Como reproduzir**

GOOS=windows go vet ./tools/overhead

**✅ Exemplo de correção**

```
cpu_unix.go (linux || darwin) e cpu_other.go, que compila e faz run parar com erro claro.
```

**🧪 Testes de regressão**

GOOS=windows|darwin go vet ./tools/overhead.

**🔎 Validação**

go vet nos três GOOS: ok.

---

### [B2] Dois números do texto não batiam com o dado bruto  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Rastreabilidade
- **Área:** `docs/overhead.md:75,143 · PRJ-09 tabela do trace`

**📋 Descrição**

'até 1,3 ponto de CPU' entre linha de base inicial e final: r1-C dá 1,7 (13,7 para 15,4). 'Δ p99 do trace de 0% a +65%': r3-D dá +67% (1,54 para 2,56 ms).

**💥 Impacto**

Afirmação numérica sem lastro exato.

**🔁 Como reproduzir**

Ler baseline e baseline_end em docs/overhead/r1-C.json e with_session do trace em r3-D.json.

**✅ Exemplo de correção**

```
Trocado por 1,7 e +67%.
```

**🧪 Testes de regressão**

Revisão de texto contra os JSON.

**🔎 Validação**

Recalculado com python3 sobre os doze lotes.

---

### [B3] Medições anteriores à troca de http.Client por Transport.RoundTrip  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Método
- **Área:** `docs/overhead.md:136`

**📋 Descrição**

As três rodadas usaram http.Client.Post; o código atual usa RoundTrip (regra r6 do archtest). Já registrado como limite, com verificação de 6 s sem erro.

**💥 Impacto**

A diferença é pequena e igual com e sem sessão, mas os números não são do código final.

**🔁 Como reproduzir**

git log tools/overhead/main.go

**✅ Exemplo de correção**

```
Pendência do owner: refazer a rodada (cerca de 1 h por rodada) se quiser o número exato.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Limite escrito em docs/overhead.md §5.

---

### [B4] BenchmarkAnalyzeFull usa 2 perfis, não os nove da tarefa  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Aderência à tarefa
- **Área:** `gopherscope_benchmark_test.go:17`

**📋 Descrição**

A tarefa pede os nove perfis do cobaia mais pesado; as fixtures só têm cpu e allocs de gcpressure. O desvio está em docs/overhead.md §6.

**💥 Impacto**

O número de análise ponta a ponta subestima uma sessão completa.

**🔁 Como reproduzir**

Ler o benchmark.

**✅ Exemplo de correção**

```
Gravar os demais perfis em tarefa futura.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Diferença registrada na entrega e em §6.

---


## ❌ Descartados (falsos-positivos)

### [D1] Setup dentro do laço nos benchmarks

- **Área:** `*_benchmark_test.go`

**Motivo:** Todos carregam fixture antes do laço e usam for b.Loop(); o resultado de cada chamada é checado com b.Fatal, e b.Loop impede a eliminação pelo compilador.

---

### [D2] tools/overhead usa rede externa

- **Área:** `tools/overhead/main.go`

**Motivo:** Só httptest.NewServer em loopback; Transport.RoundTrip; archtest verde. Sem hostname ou usuário em docs/overhead (grep limpo).

---


## Veredito e verificação

**Aprovado com ressalvas.** Ressalvas: B3 (medições anteriores à troca do cliente HTTP, pendência do owner) e B4 (`BenchmarkAnalyzeFull` com 2 perfis). Decisão sobre o limiar "5% de CPU" é do owner (`docs/overhead.md` §6).

Revisado: PR #77, branch `feat/BE-F4-005`, tarefa BE-F4-005, commit da revisão b6f8273. Verificação: `make build test lint archtest doc-check acervo-check coverage-check tidy-check rbcheck` verde (cobertura 98,7%); `go test -race -timeout 30s -run '^$' -bench . -benchtime 1x ./...` verde (e em `integrations/otel`); `TestOverheadSmoke` 7,2 s sob `-race`; `go vet` de `tools/overhead` em linux, darwin e windows ok. Documentação do código (§7): cabeçalho e godoc nos arquivos novos conferidos. Não foram feitas novas medições longas.
