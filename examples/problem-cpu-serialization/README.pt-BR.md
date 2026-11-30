# problem-cpu-serialization

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço codifica a mesma carga útil em JSON de novo a cada rodada, então a janela é gasta em `encoding/json`.

## O que mostra

O sintoma é um serviço cuja CPU vai para a serialização. O código plantado é `defect` em [main.go](main.go): ele chama `json.Marshal` em uma carga
útil de 512 registros a cada rodada. A biblioteca soma o `cum` dos pacotes de serialização e o atribui ao chamador de usuário (RFC-0004 §5 R2,
limiar em ADR-0013), então o relatório aponta para `defect`.

## Ler o relatório

O defeito deste exemplo está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.serialization" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a parcela da CPU que a serialização consome: 94%.

<!-- verify expect="Serialization uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.defect`, o arquivo `main.go` e a linha 50, que é a linha que serializa a mesma carga útil em JSON a
cada passada do laço:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="json\.Marshal\(payload\)" -->
```sh
sed -n '50p' main.go
```

**Evidência.** `share` vale 0,9386 frente ao limiar de 0,15. `reflect_share` (0,0877) mostra que parte do tempo vai para a reflexão, que uma
struct tipada evita.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção serialize uma vez e reutilize os bytes, e use uma struct tipada no lugar de `map[string]any` no
caminho quente. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.serialization' || true
```

## Executar

<!-- verify expect="cpu\.serialization main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-serialization
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-serialization -fixed
```

Com `-fixed` o comando não imprime nada: a versão corrigida não tem achado.

## Saída esperada

O defeito imprime um achado: `cpu.serialization`, a função `main.defect` e a linha da chamada `json.Marshal` em `main.go`.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em
[output/commands.txt](output/commands.txt).

A correção é a diferença entre `json.Marshal` dentro do laço e um único `json.Marshal` antes dele: os bytes são mantidos, e o laço não codifica de
novo. A janela então continua ocupada com uma ordenação que não é serialização.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-serialization
```
