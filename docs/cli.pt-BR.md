# CLI `gopherscope`

[English](cli.md) · [Português (Brasil)](cli.pt-BR.md) · [Español](cli.es-ES.md)

O CLI analisa perfis do pprof que já foram coletados e imprime o mesmo relatório que a biblioteca devolve (RFC-0013). O `collect`
coleta esses perfis de um processo em execução, pelo `/debug/pprof` dele, e já os analisa (seção `collect`). Para coletar de dentro do
processo, use a biblioteca (`gopherscope.Run`) ou a página de um exemplo, e baixe o perfil pela rota `profiles/{kind}` (ver
[`integration.pt-BR.md`](integration.pt-BR.md)).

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
| `collect` | coleta os perfis de uma receita de um processo em execução pelo `/debug/pprof` e os analisa |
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

## `collect`

```
gopherscope collect [opções] http://host:6060/debug/pprof
```

Coleta os perfis da receita escolhida do processo e os analisa, com o mesmo relatório do `analyze`. A URL é a base do pprof do
processo, já com o prefixo (o CLI não tenta adivinhar o caminho por framework). O processo precisa expor o `/debug/pprof` padrão: a
biblioteca `gopherscope` não é necessária no alvo.

Pré-requisitos no alvo:

- o pprof do framework montado e acessível ao CLI (tabela abaixo);
- `block` e `mutex` só têm amostras se o alvo ligou as taxas (`runtime.SetBlockProfileRate` e `runtime.SetMutexProfileFraction`). O
  CLI não liga nada no alvo: se os perfis vierem vazios, o relatório diz que o alvo não os habilitou;
- `goroutineleak` pode não existir no alvo (404): a coleta segue sem ele, com um aviso.

Caminhos do pprof por framework (PRJ-06 §5):

| Framework | Pacote | Chamada |
|---|---|---|
| `net/http` | `net/http/pprof` | importação anônima registra `/debug/pprof/` no `DefaultServeMux` |
| chi | `chi/v5/middleware` | `r.Mount("/debug", middleware.Profiler())` |
| gin | `github.com/gin-contrib/pprof` v1.5.8 | `pprof.Register(r)` |
| echo v4 | `github.com/labstack/echo-contrib/pprof` v0.50.1 | `pprof.Register(e)` |
| echo v5 | `github.com/labstack/echo-contrib/v5/pprof` v5.0.1 | `pprof.Register(e)` |
| fiber v3 | `fiber/v3/middleware/pprof` | `app.Use(pprof.New())` |
| fiber v2 | `fiber/v2/middleware/pprof` | `app.Use(pprof.New())` |
| fasthttp | `fasthttp/pprofhandler` | `pprofhandler.PprofHandler` |

Opções:

| Opção | Padrão | O que faz |
|---|---|---|
| `-recipe` | `full` | receita de PRJ-04 §4: `cpu-high`, `memory-growth`, `latency-low-cpu`, `gc-latency`, `goroutine-growth`, `stuck` ou `full` |
| `-window` | (da receita) | janela de CPU, `block`, `mutex` e `trace`, em segundos inteiros de 1s para cima; a da receita é 30 s, e 5 s para o trace |
| `-header` | (vazio) | cabeçalho `Nome: valor` enviado a cada requisição; pode repetir. O valor não aparece em saída nem em log |
| `-out-dir` | (temporário) | diretório dos perfis; sem ele, um diretório temporário cujo caminho é impresso em stderr e que fica para você |
| `-timeout` | `10s` | prazo extra de cada requisição, além da janela |
| `-format`, `-out`, `-lang`, `-user-pkg`, `-fail-on`, `-verbose` | | iguais ao `analyze`; repassados para a análise |

A coleta segue a ordem da receita: primeiro os retratos do par, depois a janela (CPU, `block` e `mutex` juntos), depois o segundo retrato
do par, que espera o `PairGap` da receita (60 s), e por último os demais perfis, um por vez. O URL do alvo não aparece no relatório.

Exemplo, com um token no cabeçalho, a receita de `heap` e `goroutine` e a saída em JSON:

```bash
bin/gopherscope collect -recipe memory-growth -header "Authorization: Bearer $TOKEN" \
  -out-dir ./perfis -format json http://127.0.0.1:6060/debug/pprof
```

Não exponha `/debug/pprof` na porta pública do serviço: o pprof mostra o código em execução e, com o cabeçalho certo, qualquer pessoa
que o alcance também o lê. Deixe-o numa porta interna, ou atrás de autenticação, e aponte o `collect` para ela.

Só `http` e `https` são aceitos. Um certificado que não verifica é erro de leitura (código 2); o CLI não tem opção para ignorá-lo.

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

## Campos de máquina do relatório

Uma `analyze` offline grava a sessão da execução do CLI, não a do processo perfilado. Estes campos descrevem o processo que roda o CLI (medidos com `gopherscope analyze -format json` sobre `analysis/testdata/hotpath.cpu.go1.27.pprof`, go1.27.4):

| Campo | O que o CLI grava |
|---|---|
| `go_version` | a versão do Go do binário do CLI (`runtime.Version()`), por exemplo `go1.27.4` |
| `gomaxprocs` | o `GOMAXPROCS` do processo do CLI |
| `num_cpu` | `runtime.NumCPU()` da máquina que roda o CLI |
| `uptime_ns` | o tempo desde que o pacote `gopherscope` iniciou no processo do CLI (7 a 15 ms medidos em várias análises offline) |
| `main_module` | vazio: numa sessão offline o CLI não toma o módulo principal do binário (seria o próprio módulo do CLI) |
| `trigger` | `cli` |
| `instance` | vazio (ADR-0011) |
| `steps` | `null`: uma análise offline não tem receita, portanto não há passo de coleta |
| `rates` | um objeto com os três campos em zero (`block_rate_ns`, `mutex_fraction`, `mem_profile_rate_bytes`): nenhuma taxa de amostragem foi definida por uma coleta |

Nenhum desses campos descreve o programa que gerou o perfil. Para os valores do processo perfilado, use os mesmos campos de uma sessão de `Run` ou da API (lá o `main_module` é preenchido, a partir do build info do binário perfilado).
