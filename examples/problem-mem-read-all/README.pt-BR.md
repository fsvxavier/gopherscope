# problem-mem-read-all

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um arquivo de 16 MiB é lido inteiro na memória a cada rodada, quando lê-lo em fluxo manteria apenas um pequeno buffer.

## O que mostra

O sintoma é uma alocação do tamanho do arquivo, uma vez por requisição. O código plantado é `defect` em [main.go](main.go): `os.ReadFile` em um
arquivo temporário de 16 MiB. A regra lê a alocação do tamanho do arquivo e nomeia a chamada (RFC-0005 §5 R3); só contam as amostras da própria
leitura. O exemplo cria e remove o seu arquivo temporário no diretório temporário do sistema. O limiar de crescimento
`mem.leak_min_growth_bytes` é elevado para 64 MiB em [main.go](main.go), para que o buffer transitório não seja relatado como vazamento; o
limiar pertence ao exemplo (ADR-0013).

## Ler o relatório

O defeito deste exemplo está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="mem\.read_all" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a memória que as leituras alocam: até 7,2 GiB.

<!-- verify expect="Reading whole inputs into memory adds up to [0-9.]+ GiB" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.defect`, o arquivo `main.go` e a linha 50, que é a linha que lê um arquivo inteiro para um só buffer:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="os\.ReadFile\(name\)" -->
```sh
sed -n '50p' main.go
```

**Evidência.** `alloc_space` vale 7721287680 bytes frente ao limiar de 8388608, com `avg_object_bytes` em 16785408: cada leitura toma um buffer do
tamanho do arquivo.

<!-- verify expect="metric.{1,5}alloc_space" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção processe a entrada como um fluxo com `io.Copy`, `json.Decoder` ou `bufio.Scanner`; se o conteúdo
inteiro for necessário, limite o tamanho antes da leitura. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.read_all' || true
```

## Executar

<!-- verify expect="mem\.read_all main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-read-all
```

<!-- verify expect="(?s).*" reject="mem\.read_all" -->
```sh
./problem-mem-read-all -fixed
```

Com `-fixed` o comando pode imprimir outros códigos, e o teste confere que `mem.read_all` está ausente.

## Saída esperada

O defeito imprime um achado: `mem.read_all`, a função `main.defect` e a linha da chamada `os.ReadFile` em `main.go`. A regra conta a própria
leitura: a pequena alocação que `os.ReadFile` faz para o caminho fica abaixo da leitura e não conta (RFC-0005 §10.1).

A correção é a diferença entre `os.ReadFile` e `io.Copy` para `io.Discard` em um arquivo aberto: os bytes são lidos em fluxo, e nenhuma cópia do
arquivo é mantida.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-read-all
```
