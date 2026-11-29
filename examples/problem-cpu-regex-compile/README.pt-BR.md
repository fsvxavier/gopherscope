# problem-cpu-regex-compile

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço compila a mesma expressão regular a cada rodada, então a janela é gasta em `regexp.MustCompile`.

## O que mostra

O sintoma é um serviço cuja CPU e alocações vão para montar a mesma expressão de novo e de novo. O código plantado é `defect` em
[main.go](main.go). A biblioteca informa `cpu.regex_compile` quando `regexp.MustCompile` está na pilha de um perfil tirado sob carga (RFC-0004
§5 R3). A regra lê a CPU e as alocações, então a sessão tira os dois.

## Ler o relatório

O defeito deste exemplo está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.regex_compile" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a parcela da CPU que a compilação consome: 55%, durante o aquecimento. O relatório tem um segundo achado,
`cpu.gc_pressure`, que esta seção não cobre.

<!-- verify expect="Regex compilation during warm-up uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.defect`, o arquivo `main.go` e a linha 31, que é a linha que compila a expressão com
`regexp.MustCompile` a cada passada do laço:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="regexp\.MustCompile\(pattern\)" -->
```sh
sed -n '31p' main.go
```

**Evidência.** `share` vale 0,5549 frente ao limiar de 0,02. O subtipo `warmup` e a confiança `low` dizem que o perfil foi tirado logo após o
início, como a regra espera.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção compile a expressão uma vez, em uma variável de nível de pacote, quando o trabalho se repete; na
inicialização ela pode continuar como está. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu\.regex_compile' || true
```

## Executar

<!-- verify expect="cpu\.regex_compile main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-regex-compile
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-regex-compile -fixed
```

Com `-fixed` o comando não imprime nada.

## Saída esperada

O defeito imprime `cpu.regex_compile` na chamada de `regexp.MustCompile` em `main.go`. Algumas execuções também imprimem
`cpu.gc_pressure (process)`: as compilações alocam, e a parcela do coletor fica perto do limite de 25% (RFC-0004 §5 R4), então esse achado
aparece e some entre as execuções. Ele não tem local, por desenho (RFC-0004 §10.1). Os arquivos gravados abaixo são de uma execução sem ele.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em
[output/commands.txt](output/commands.txt).

A correção é a diferença entre `regexp.MustCompile` dentro do laço e uma variável de pacote compilada uma vez, com `MatchString` no laço.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-regex-compile
```
