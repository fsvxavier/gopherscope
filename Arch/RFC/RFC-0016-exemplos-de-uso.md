# RFC-0016 — Exemplos de uso: forma de `examples/<nome>/`, relatórios gerados e gate no CI

- **Status:** rascunho
- **Data:** 2026-11-26
- **Decisões que implementa:** ADR-0020, ADR-0002, ADR-0011, ADR-0009, ADR-0005
- **Origem:** pedido do owner em 2026-11-26 (ADR-0020, Origem)
- **Referências:** RFC-0001, RFC-0009, RFC-0010, RFC-0011, RFC-0015, DER-02, PRJ-01, PRJ-05 §3, PRJ-06, PRJ-08 §2

## 1. Problema

Quem avalia o GopherScope quer, em poucos minutos, ver três coisas: como ele entra no código, que comando rodar e que relatório sai. Os exemplos são o primeiro contato (PRJ-01) e o modelo que o usuário copia. Exemplo que não compila, comando que não funciona ou relatório que não bate com a versão atual custa mais do que não ter exemplo.

Este RFC fixa a forma de cada `examples/<nome>/`, como os relatórios de exemplo são gerados e conferidos, e o gate que impede os exemplos de envelhecerem.

## 2. Escopo e fora de escopo

- **Escopo:** a estrutura de pasta e de módulo; o conteúdo do `README.md`; a interface comum dos exemplos de servidor; `output/` e a regravação; o teste de cada exemplo; os alvos `make examples` e `make examples-record`; o passo do CI; os exemplos até a F2 (ADR-0020 item 8).
- **Fora de escopo:**
  - o teste ponta a ponta por framework (BE-F2-010, RFC-0009 §9 T7), que usa os binários deste RFC;
  - os exemplos godoc (`example_test.go` nos pacotes, PRJ-08 §7);
  - os exemplos dos guias de `Arch/Runbooks/` (BE-F2-008);
  - os exemplos `otel` (RFC-0014) e `custom-detector` (F4), que seguem este RFC quando nascerem.

## 3. Modelo

Um exemplo é uma pasta com estes arquivos:

| Arquivo | Obrigatório | Conteúdo |
|---|---|---|
| `go.mod`, `go.sum` | sim | módulo `github.com/fsvxavier/gopherscope/examples/<nome>`; `replace github.com/fsvxavier/gopherscope => ../..` e, se usar adaptador, `replace .../adapters/<x> => ../../adapters/<x>`; diretiva `go` igual à do módulo raiz (`go 1.26.0`, ADR-0012, RFC-0001 §10.1) |
| `main.go` | sim | programa com cabeçalho de arquivo e comentário de pacote `Command <nome> …` (PRJ-08 §7) |
| `README.md` | sim | seções de §5 R2, em inglês (idioma da documentação do código, `README.md` da raiz) |
| `example_test.go` | sim | invariantes de §5 R4 e comandos de §5 R6 |
| `output/` | sim | gerado por `make examples-record` (§5 R5) |
| `input/` | só `analyze-offline` | `.pprof` de entrada, regravados por `make examples-record` |

Invariantes:

- **I1.** Nenhum arquivo do módulo raiz importa pacote de `examples/`, e nenhum exemplo importa pacote `internal/` do raiz. O Go proíbe essa importação entre módulos, e o teste de arquitetura confere.
- **I2.** `output/` só muda por `make examples-record`. O teste não exige igualdade de bytes (ADR-0020 item 4).
- **I3.** Todo exemplo de servidor tem autorizador (ADR-0011).
- **I4.** O código que o exemplo quer mostrar no relatório (o defeito plantado) fica no pacote `main` do exemplo, e os quadros saem como `main.<função>`. Um pacote não-`main` do exemplo teria caminho sob `github.com/fsvxavier/gopherscope/` e cairia na autoexclusão de RFC-0003 §5 R7.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Exemplos não exportam API. O contrato está na linha de comando, em §5 R3.

```go
// Flags comuns de todo exemplo que sobe servidor (§5 R3).
// -addr  string  endereço de escuta; padrão "127.0.0.1:0"
// -token string  se não vazio, exige "Authorization: Bearer <token>"; se vazio, só 127.0.0.1
// -record dir    (opcional, só exemplos que geram relatório sem servidor) grava output/ em dir e sai
```

### 4.2 Rotas HTTP

Não se aplica. As rotas são as do handler (RFC-0009 §4.2), montadas pelo exemplo.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — Nome.** `<nome>` segue `^[a-z][a-z0-9]*(-[a-z0-9]+)*$` e diz o que o exemplo mostra: framework (`gin`), tema (`auth-prefix`) ou defeito (`defect-cpu`). Nome repetido ou fora do padrão reprova `TestExampleLayout` (§9 T1).
- **R2 — README.** Seções, nesta ordem:
  1. `# <nome>`, com uma frase sobre o que mostra;
  2. `## What it shows`: o recurso e o ADR ou RFC que o rege;
  3. `## Run`: comandos em blocos `sh`, e o bloco que o teste executa vem logo após a linha `<!-- verify -->`;
  4. `## Expected output`: o que cada comando devolve, com ponteiro para o arquivo de `output/`;
  5. `## Regenerate`: `make examples-record EXAMPLE=<nome>`.

  Seção faltando reprova `TestReadmeSections` (§9 T2).
- **R3 — Interface de servidor.** Todo exemplo que sobe servidor:
  - aceita `-addr` e `-token` (§4.1);
  - imprime `listening on <host:porta>` como primeira linha da saída padrão, com a porta real quando `-addr` termina em `:0`;
  - monta o GopherScope num prefixo (`/debug/gopherscope`, salvo o `auth-prefix`, que mostra outro);
  - sem `-token`, recusa com `403` qualquer cliente que não seja `127.0.0.1`, e com `-token` exige o cabeçalho (ADR-0011);
  - encerra com `SIGINT` chamando `Scope.Close()`.
- **R4 — Invariantes do relatório.** `example_test.go` roda o cenário do exemplo dentro do teste (sem compilar outro binário) e confere:
  - (a) o JSON passa em `report.Decode` e `report.Validate` (DER-02);
  - (b) nos exemplos `defect-*`, cada código esperado aparece com `location.function` e `location.file` do `main.go` do exemplo (ADR-0005), e a versão corrigida, chamada com `-fixed`, não traz o código (PRJ-08 §3);
  - (c) o HTML, quando existir, não contém `http://` nem `https://` em `src`, `href` de folha de estilo ou `@import` (ADR-0009);
  - (d) o texto humanizado está no idioma pedido (RFC-0015).

  O teste respeita `-race -timeout 30s`. Janela de coleta de no máximo 2 s por cenário.
- **R5 — Regravação.** `make examples-record [EXAMPLE=<nome>]` roda cada exemplo com `-record output/` (ou o cenário equivalente, nos de servidor) e grava:
  - `output/report.json`;
  - `output/report.html`, a partir da BE-F2-004;
  - os formatos de exportação que existirem na versão (RFC-0011);
  - `output/commands.txt`, a saída real de cada bloco `<!-- verify -->`.

  Antes de gravar, o JSON tem os campos de instante e de duração da sessão normalizados para valores fixos, para que o diff mostre só mudanças de conteúdo (DER-02 §2). Os números da evidência ficam os medidos. O `output/` regravado entra no commit da tarefa que mudou o formato.
- **R6 — Comandos verificáveis.** O teste extrai do README cada bloco `sh` que vem depois de `<!-- verify -->`, roda-o com o binário do exemplo e confere a saída por expressão regular, declarada no comentário `<!-- expect: <regex> -->`, posto logo antes do bloco. Comando que sai com código diferente de 0 ou cuja saída não casa reprova (§9 T4).
- **R7 — Descoberta.** `make examples` percorre `examples/*/go.mod`, sem lista fixa. Em cada módulo:
  - roda `go build -o ../../bin/examples/<nome> .`, `go vet ./...` e `go test -race -timeout 30s ./...`;
  - para no primeiro erro, citando `<nome>`.

  O CI roda `make examples` em todo PR. A BE-F2-010 consome `bin/examples/<nome>`.
- **R8 — Sem dependência nova no raiz.** `go mod tidy` no raiz depois de `make examples` não muda `go.mod` nem `go.sum` (PRJ-05 §3). O teste de arquitetura reprova `replace` para `examples/` no raiz.

Não há limiar de detector neste RFC (ADR-0013 não se aplica).

## 6. Estados e erros

Não se aplica: exemplo não tem estado persistente. Erros de linha de comando saem com código 2 e mensagem em `stderr`. Erro de coleta ou de análise sai com código 1, mensagem do `error`.

## 7. Segurança

- Nenhum exemplo abre endpoint sem autorizador (R3, ADR-0011), nem escuta em `0.0.0.0` por padrão.
- O token de `-token` não aparece em `output/`, em log nem em `commands.txt`. O teste confere a ausência do valor usado (§9 T5).
- Nome de serviço, de cliente ou de host real não entra em exemplo nem em `output/` (`AGENTS.md` §3).

## 8. Observabilidade

Não se aplica. O exemplo `otel` (F3) é regido por RFC-0014.

## 9. Plano de teste

- **T1 — Layout.** `internal/archtest` (ou `tools/examples/layout_test.go`) confere, para cada `examples/*/`, o nome (R1), os arquivos obrigatórios (§3), o `replace` para a raiz e a diretiva `go` igual à do raiz.
- **T2 — README.** As seções de R2 existem e estão na ordem.
- **T3 — Invariantes.** O `example_test.go` de cada exemplo cobre R4 (a) a (d), no que se aplica ao exemplo.
- **T4 — Comandos.** Os blocos `<!-- verify -->` rodam e casam com o `<!-- expect -->` (R6).
- **T5 — Token fora da saída.** Rodando com `-token` aleatório, o valor não aparece na saída padrão nem em `output/`.
- **T6 — Sem dependência no raiz.** `go mod tidy && git diff --exit-code go.mod go.sum` no raiz, depois de `make examples` (R8).
- **T7 — Prova negativa.**
  - Apagar `README.md` de um exemplo faz T1 falhar.
  - Trocar a linha esperada no `-fixed` de `defect-cpu` faz T3 falhar.
  - Mudar o `<!-- expect -->` para um texto que não sai faz T4 falhar.

## 10. Abertos

- Formato de exportação em `output/` na F3 (CSV, DOCX, PDF): cada tarefa de exportador da F3 regrava `output/` dos exemplos. Dono: owner, ao abrir a F3.
- Exemplo de gorilla/mux (lacuna da BE-F2-006): fora desta linha de base. Dono: owner.

### 10.1 Revisões registradas

Nenhuma.
