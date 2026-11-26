# Code Review — PR #16

**PR:** [fix(analysis): relPath pelo caminho do pacote](https://github.com/fsvxavier/gopherscope/pull/16)
**Merge:** `fix/relpath-pacote` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 15:20:59

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] Pacote main sem Options.MainPackage ainda vaza o diretório do checkout (prefixo GOPATH/src)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** QA / sonda de bordas de relPath
- **Área:** `analysis/path.go:19-33 · analysis/path.go:44-47`

**📋 Descrição**

Para função de package main sem MainPackage, moduleDir('main', módulo) falha e inModule só acha o módulo pela última ocorrência de '/<último elemento do módulo>/'. Se o checkout não tem esse nome (o caso do worktree), inModule devolve false e relPath cai na regra GOROOT '/src/', que casa com o '/src/' do GOPATH do desenvolvedor. O mesmo ocorre para arquivo de pacote do módulo que não termina no diretório do pacote (ex.: //line, gerado). O resultado não é absoluto, mas carrega o caminho do checkout.

**💥 Impacto**

Em checkout dentro de GOPATH/src com nome diferente do módulo, Location.File de função de main sai com prefixo da máquina de build (PRJ-07 §3 trata isso como vazamento). Exatamente o sintoma original do PR, restrito a main sem MainPackage. Hoje nenhum chamador monta Options (MainPackageFromBuildInfo só é usado em teste), então o caminho de produção ainda não existe.

**🔁 Como reproduzir**

relPath('/mnt/e/go/src/github.com/me/wt/cmd/main.go','main',Options{MainModule:'example.com/app'}) devolve 'github.com/me/wt/cmd/main.go'. Também relPath('/home/u/src/proj/other/a.go','example.com/app/pkg',o) devolve 'proj/other/a.go'.

**✅ Exemplo de correção**

```
Opção A: só aplicar a regra '/src/' quando o pacote não for do módulo principal nem main (pkg fora de hasPathPrefix(pkg, MainModule)); do contrário cair no nome-base.
Opção B: manter e exigir que o chamador (BE-F1 que monta Options) sempre preencha MainPackage via MainPackageFromBuildInfo, registrando isso como critério de aceite.
Opção C: aceitar o atalho já documentado em RFC-0003 §10.1.
```

**🧪 Testes de regressão**

Caso de tabela em TestRelPath: ('/mnt/e/go/src/github.com/me/wt/cmd/main.go','main',o) deve dar 'main.go' (opção A) e ('/home/u/src/proj/other/a.go','example.com/app/pkg',o) deve dar 'a.go'.

**🔎 Validação**

Reproduzido com sonda temporária em analysis (removida). O atalho está declarado no godoc e no RFC-0003 §10.1, por isso Médio e não Alto; decisão de desenho, não corrigida neste PR.

---

## 🔵 Baixo (2)

### [B1] Options.MainPackage e MainPackageFromBuildInfo ainda sem chamador de produção  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** QA
- **Área:** `analysis/origin.go:37-47`

**📋 Descrição**

A correção depende de o chamador preencher Options.MainPackage, mas nenhum código fora de teste monta Options. Sem o preenchimento, valem os atalhos de M1.

**💥 Impacto**

Nenhum hoje; vira M1 quando o BE-F1 que monta Options for escrito sem usar MainPackageFromBuildInfo.

**🔁 Como reproduzir**

grep -rn MainPackageFromBuildInfo --include=*.go . mostra só teste e definição.

**✅ Exemplo de correção**

```
Registrar nos Critérios de aceite da tarefa que montar Options: MainModule: MainModuleFromBuildInfo(), MainPackage: MainPackageFromBuildInfo().
```

**🧪 Testes de regressão**

Teste da tarefa que monta Options conferindo os dois campos.

**🔎 Validação**

Leitura do código e grep.

---

### [B2] TestDeltaViewBadPortrait fora do escopo e com texto em espanhol  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Escopo
- **Área:** `analysis/bundle_test.go:354-366`

**📋 Descrição**

O teste cobre o ramo de erro de deltaView, que não pertence à correção de relPath. Justificado: sem ele a cobertura de ./analysis cai para 99,2% (medido ao restaurar bundle_test.go de origin/develop), abaixo dos 100% mantidos no pacote. O dado inválido é 'no es un perfil', em espanhol, num projeto pt-BR/en.

**💥 Impacto**

Só estilo e rastreabilidade de escopo.

**🔁 Como reproduzir**

git checkout origin/develop -- analysis/bundle_test.go && go test -cover ./analysis/ dá 99.2%.

**✅ Exemplo de correção**

```
Trocar a string por 'not a profile' e registrar o teste na entrega como diferença justificada em relação a Arquivos:.
```

**🧪 Testes de regressão**

O próprio teste.

**🔎 Validação**

Cobertura medida com e sem o arquivo.

---


## ❌ Descartados (falsos-positivos)

### [D1] pkg 'x.test' (main gerado de go test) cai no nome-base

- **Área:** `analysis/path.go:44`

**Motivo:** Arquivo gerado, sem caminho de usuário; nome-base é seguro.

---

### [D2] Módulo /v2, subdiretório de mesmo nome (M2 do PR #8), -trimpath, Windows, GOROOT, cache

- **Área:** `analysis/path.go`

**Motivo:** Verificados por sonda: /home/app/build/app/pkg/a.go dá pkg/a.go; example.com/app/v2/pkg dá pkg/a.go em qualquer checkout; caminho relativo de -trimpath fica relativo ao módulo; E:/ e E:\ não vazam; sem defeito.

---


## Veredito e evidências (QA)

**Veredito: aprovado com ressalvas.** A correção resolve o defeito (prova abaixo); M1 é decisão de desenho, B1 e B2 são menores.

Revisado: PR #16, branch `fix/relpath-pacote`, commit 31b7577, base `develop`. Fundamentos: RFC-0003 §5 R5 e §10.1 (2026-11-26), PRJ-07 §3. Skills lidas: `.claude/skills/anti-hallucination/SKILL.md`, `.claude/skills/pr-review/SKILL.md`.

Comandos (worktree `gopherscope-wt/fix-relpath`, diretório que não se chama gopherscope):

- `make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?` → `0 issues.`, `ok` do doc-check, check_ids OK (59 IDs), check_order OK (57 tarefas), check_tarefas OK (57/57), `cobertura 94.8%`, **EXIT=0**.
- `go vet ./...` limpo; `gofmt -l .` sem saída; `go mod tidy && go mod verify` → `all modules verified`, `git status` sem diff.
- Cobertura de `./analysis/...`: **100.0%** (99,2% sem o `TestDeltaViewBadPortrait`).
- `go test -tags=integration -race -timeout 30s ./... -count=1`: tudo `ok`. Não há teste com tag `integration` em develop (`detector/cpu` e `detector/mem` não têm arquivos de teste), então a prova foi uma sonda temporária (removida) que coleta um perfil de CPU real de `internal/testprog/hotpath` e passa por `analysis.Load`:
  - develop: `Hot -> github.com/fsvxavier/gopherscope-wt/fix-relpath/internal/testprog/hotpath/main.go` (vaza o checkout);
  - PR: `Hot -> internal/testprog/hotpath/main.go`, também com `-trimpath`.
- Sonda de bordas de `relPath` (removida): `/home/app/build/app/pkg/a.go` (módulo `example.com/app`) → `pkg/a.go`; `/home/app/build/app/app/x.go` → `app/x.go`; módulo `/v2` → `pkg/a.go` em qualquer checkout; `C:/...` e `E:\` sem vazamento; `pkg_test` → diretório de `pkg`; GOROOT `net/http/x.go`. Exceção: M1.

Sem conferência: execução em Windows real e `go build -trimpath` de um binário `main` completo (só o caminho relativo do perfil de teste foi exercitado); CI do GitHub.
