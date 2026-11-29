# CLI `gopherscope`

O CLI analisa perfis do pprof que já foram coletados e imprime o mesmo relatório que a biblioteca devolve (RFC-0013). Ele não coleta
nada: o `collect` ainda não existe e chega na F4. Para coletar, use a biblioteca (`gopherscope.Run`) ou a página de um exemplo, e baixe o
perfil pela rota `profiles/{kind}` (ver [`integration.md`](integration.md)).

## Instalação

O CLI tem `go.mod` próprio (`cmd/gopherscope/go.mod`), então não sai do `go build ./...` da raiz. Na raiz do repositório:

```bash
make build                     # gera bin/gopherscope
bin/gopherscope version
```

Depois da tag `cmd/gopherscope/v0.3.0` (ainda não criada), a instalação direta será:

```bash
go install github.com/fsvxavier/gopherscope/cmd/gopherscope@v0.3.0
```

## Subcomandos

| Subcomando | Função |
|---|---|
| `analyze` | analisa um ou mais arquivos de perfil e imprime o relatório (formatos JSON, HTML, CSV, DOCX e PDF) |
| `version` | imprime a versão do binário |

## `analyze`

```
gopherscope analyze [opções] arquivo.pprof [arquivo.pprof ...]
```

Opções (saída de `analyze -h`, sem mudança):

| Opção | Padrão | O que faz |
|---|---|---|
| `-format` | `json` | formato do relatório: `json`, `html`, `csv`, `docx` ou `pdf` |
| `-out` | (vazio) | arquivo de saída; sem ele, `json` e `csv` vão para a saída padrão e os demais para `gopherscope-report.<formato>` |
| `-lang` | `pt-BR` | idioma do texto: `pt-BR`, `en-US` ou `es-ES` |
| `-fail-on` | (vazio) | sai com 3 quando houver problema nesta severidade ou acima: `critical`, `high`, `medium`, `low` ou `info` |
| `-thresholds` | (vazio) | arquivo JSON com os limiares pelo nome, como `{"cpu.hot_flat_share": 0.4}` |
| `-user-pkg` | (vazio) | prefixo de import do código do usuário; pode repetir. Sem ele, o CLI tenta inferir o prefixo pelos perfis |
| `-verbose` | `false` | lista cada passo e a sua duração na saída de erro |

Os nomes das opções seguem o `flag` da biblioteca padrão: `-format` e `--format` são aceitos.

Sem `-user-pkg`, o CLI tenta inferir o prefixo e avisa na saída de erro quando não consegue; sem prefixo, a atribuição usa o quadro mais
próximo. Passe `-user-pkg` sempre que o código do seu serviço tiver um prefixo conhecido.

## Códigos de saída

| Código | Quando |
|---|---|
| 0 | a análise rodou e nenhum problema chega ao `-fail-on` |
| 1 | erro de uso: opção ou subcomando desconhecido, valor inválido, nenhum arquivo, ou `-out` apontando para um arquivo de entrada |
| 2 | nenhum arquivo pôde ser lido, ou nenhum perfil pôde ser analisado |
| 3 | um problema chega à severidade dada em `-fail-on` |

## Exemplos

Analisar um perfil de CPU e imprimir o JSON:

```bash
bin/gopherscope analyze -format json -user-pkg example.com/minhaapp cpu.pprof
```

Gerar o PDF em inglês, com a saída num arquivo:

```bash
bin/gopherscope analyze -format pdf -lang en-US -out relatorio.pdf cpu.pprof
```

Usar em pipeline, falhando a etapa quando houver problema crítico, e guardar o relatório como artefato:

```bash
bin/gopherscope analyze -format json -fail-on critical -out relatorio.json cpu.pprof
status=$?
if [ "$status" -eq 3 ]; then echo "problema crítico encontrado"; fi
exit "$status"
```

Um `-fail-on critical` com o código 3 faz o job falhar; o `-out` grava o relatório mesmo quando o código é 3.

Baixar o perfil de uma sessão e analisá-lo, com o token do exemplo:

```bash
curl -H "Authorization: Bearer $TOKEN" -o cpu.pprof \
  http://127.0.0.1:8080/debug/gopherscope/sessions/$ID/profiles/cpu
bin/gopherscope analyze -format json cpu.pprof
```

## Diferença em relação à página

O CLI analisa o perfil pelo que ele contém; a página e a API analisam a sessão, que também tem o instante, a receita e o identificador da
sessão. Por isso o campo `trigger` da sessão no relatório do CLI é `cli`, e o `instance` fica vazio: o host do processo que roda o CLI não
é o processo perfilado (ADR-0011). Os problemas, com função, arquivo e linha, são os mesmos para o mesmo perfil.
