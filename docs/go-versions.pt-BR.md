# Versões do Go suportadas e perfis gravados

[English](go-versions.md) · [Português (Brasil)](go-versions.pt-BR.md) · [Español](go-versions.es-ES.md)

Este documento diz quais versões do Go o GopherScope suporta, o que muda entre elas nos perfis que os detectores leem, e o
procedimento para acrescentar uma versão nova. Base: ADR-0012 (versão mínima e política de suporte), RFC-0003 §5 R6 (símbolos
versionados), PRJ-08 §3 (cobaias e perfis gravados) e PRJ-12 §2 V9 (nomes do runtime conferidos).

## 1. Versões suportadas

| Versão | Papel | Perfis gravados | Toolchain usada na gravação |
|---|---|---|---|
| go1.26 | mínima (ADR-0012) | `make record` com `GOTOOLCHAIN=go1.26.5` | go1.26.5 |
| go1.27 | suportada | `make record` com `GOTOOLCHAIN=go1.27.4` | go1.27.4 |

A versão mínima é a do ADR-0012. Retirar a go1.26 do suporte é decisão do owner, por ADR novo; a tarefa não faz isso.
A toolchain de gravação é a última correção disponível de cada linha no momento da regravação (BE-F4-007). Cada entrada do
`MANIFEST.json` registra a versão exata que gravou o arquivo, com patch.

## 2. O que muda entre as versões

- **Perfis disponíveis.** O perfil `goroutineleak` existe só no go1.27, com o experimento do runtime (ADR-0008 §5). No go1.26 ele
  está marcado como `unavailable` no `MANIFEST.json`, e não como arquivo ausente. Os testes por pacote de detector lêem
  `goroutineleak` só na versão que o tem (`detector/conc/recorded_test.go`).
- **Nomes do runtime e da biblioteca padrão.** Os nomes da tabela V9 (PRJ-12 §2) que as cobaias amostram aparecem nos perfis das
  duas versões. Duas exceções: `runtime.scanobject`, que não aparece em nenhum dos dois, e `queueForIdleConn`, que nenhuma cobaia
  amostrou (ver o próximo item). `internal/sync.(*Mutex)` e `sync.(*Mutex).Lock` aparecem nas duas. Nenhuma entrada do catálogo tem limite de versão hoje (`Since` e `Until` vazios): o
  `symcheck` não apontou nenhum símbolo que precise de variante por versão.
- **Presença em perfil não prova ausência no binário.** `net/http.(*Transport).queueForIdleConn` não aparece em nenhum
  perfil gravado. Isso só diz que a cobaia não o amostrou. Para um nome do runtime ou da biblioteca padrão, a conferência na
  fonte da versão (`go doc` ou o código do Go) continua valendo.

## 3. Gravar, conferir e checar

```bash
GOTOOLCHAIN=go1.26.5 make record     # grava os perfis e traces de go1.26 e atualiza internal/testprog/MANIFEST.json
GOTOOLCHAIN=go1.27.4 make record     # idem para go1.27
make record-check                    # confere os sha256 do MANIFEST e roda go run ./tools/symcheck
go run ./tools/symcheck              # só os catálogos de símbolos contra os perfis de cada versão suportada
```

- Perfil gravado não se edita à mão (AGENTS.md §6). `make record-check` falha se o `sha256` de um arquivo não bater com o do
  `MANIFEST.json`.
- O binário do gravador usa a toolchain com que foi construído, e `GOTOOLCHAIN` define essa toolchain no `go build`. Confira a
  versão exata no `MANIFEST.json` (campo `go`) depois de cada gravação.
- `make record` regrava os arquivos de todas as cobaias. Para uma cobaia só, `tools/record only <prog>` (BE-F4-006).

### Entradas que o symcheck não confere

O `symcheck` confere os símbolos de runtime e da biblioteca padrão contra os perfis. Duas situações ficam fora do bloqueio e
aparecem na saída como `não conferido`:

- **Bibliotecas de terceiros** (`go.uber.org/zap`, `github.com/rs/zerolog`, `github.com/sirupsen/logrus`,
  `github.com/json-iterator/go`, `github.com/goccy/go-json`, `github.com/bytedance/sonic`, `google.golang.org/protobuf`). Nenhuma
  cobaia as usa.
- **`encoding/xml` e `encoding/gob`** (biblioteca padrão). Nenhuma cobaia as usa. Estão em `notSampled` em `tools/symcheck/main.go`,
  com o motivo.

Uma entrada sai dessa lista quando uma cobaia passa a chamar a função. Acrescentar cobaia é mudança de corpus, com revisão.

## 4. Procedimento para uma versão nova do Go

1. Obter a toolchain da versão nova pela versão fixada (a mesma regra de dependência do ADR-0015 e do AGENTS.md §6: nada de
   `@latest`) e conferir com `GOTOOLCHAIN=go1.28.X go version`.
2. Gravar com a versão nova: `GOTOOLCHAIN=go1.28.X make record`. Conferir no `MANIFEST.json` que o campo `go` traz `go1.28.X`.
3. Rodar `make record-check`. Se o `symcheck` apontar um símbolo que não aparece na versão nova, ele mudou de nome ou saiu do
   perfil. Conferir na fonte da versão (`go doc` ou o código do runtime) e criar a variante com `Since` e `Until` no catálogo de
   `detector/symbols.go`, sem regex (RFC-0003 §5 R6). Regra de detector não muda por causa disso.
4. Rodar a matriz: `GOTOOLCHAIN=go1.28.X go test -race -timeout 30s ./...` e `GOTOOLCHAIN=go1.28.X go test -tags=integration -race -timeout 30s ./...`.
   Os testes `recorded_test.go` de cada detector precisam passar na versão nova.
5. Atualizar `Arch/Projeto/PRJ-12-*.md` §2 V9 com os nomes conferidos na versão nova, e este documento (tabela da seção 1).
6. Incluir a versão em:
   - `supportedVersions` em `tools/symcheck/main.go`;
   - `supportedGoVersions` em `internal/testprog/recorded_matrix_test.go`;
   - a matriz `go:` dos jobs `test` e `go-matrix` em `.github/workflows/ci.yml`;
   - a tabela de versões do README, se houver.
   As duas listas no código são a mesma informação em dois lugares. Enquanto não houver uma só, as duas mudam juntas.
7. Rodar os validadores do acervo (`make acervo-check`) e abrir o PR com o ID da tarefa e os ADRs e RFCs citados.

## 5. Fora de escopo

Versões anteriores à mínima do ADR-0012. O aviso de "versão do Go não suportada" quando um perfil traz uma versão anterior à
mínima ainda não existe no código: a tarefa BE-F4-007 previa o teste, mas o aviso não está em `Arquivos:` dela.
