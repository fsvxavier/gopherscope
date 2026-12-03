# healthy

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um serviço sem defeito, sob uma carga sintética constante, gera um relatório sem nenhum achado.

## O que mostra

Este é o exemplo de sucesso: a biblioteca não inventa um problema onde não existe (ADR-0021 item 1, RFC-0016 §5 R4 c). O serviço em
[main.go](main.go) atende cerca de uma requisição por milissegundo. Cada requisição é um laço curto e limitado sobre um buffer alocado uma
única vez, e a goroutine dorme entre uma e outra, então a CPU fica ociosa na maior parte do tempo. Ela dorme em vez de esperar um ticker
dentro de um `select`: uma goroutine parada em uma operação de canal é contabilizada no perfil de bloqueio, e a regra `conc.channel_block`
dispararia em um serviço saudável (RFC-0006 §5 R5). A sessão coleta os seis perfis da receita completa: `cpu`, `heap`, `allocs`,
`goroutine`, `block` e `mutex`. O perfil de heap é coletado duas vezes, com 1 s de intervalo, para que `mem.leak` compare dois retratos
(RFC-0005 §5 R1). Nenhuma das regras de PRJ-04 §3 se aplica a este programa, então o relatório precisa estar vazio.

## Ler o relatório

Este exemplo não tem achado, e esse é o seu resultado esperado: o relatório é válido e o seu array `findings` está vazio. Os comandos
abaixo o leem de `output/report.json`.

<!-- verify expect="findings.{1,3}\[\]" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json
```

Para ler um achado com os mesmos comandos, abra a seção "Ler o relatório" de
[problem-cpu-hot-path](../problem-cpu-hot-path/README.pt-BR.md): o relatório dele tem um achado, com código, título, local e evidência.

## Executar

<!-- verify expect="^no findings\n$" -->
```sh
./healthy
```

## Saída esperada

O comando imprime `no findings`. O relatório, com os seis perfis e as suas funções principais, mas sem achado, está em
[output/report.json](output/report.json). A saída do comando está em [output/commands.txt](output/commands.txt).

## Regenerar

```sh
make examples-record EXAMPLE=healthy
```
