# problem-mem-leak

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um mapa de pacote ganha uma entrada de 256 KiB a cada passo e nunca perde nenhuma, então o seu espaço em uso cresce durante toda a janela.

## O que mostra

O sintoma é memória que cresce com o tempo e nunca volta. O código plantado é `defect` em [main.go](main.go). A sessão tira dois instantâneos do
heap com 1 s de intervalo, cada um depois de uma coleta de lixo (`ForceGC`, para que o perfil não fique atrás da sessão anterior do mesmo
processo), e a regra compara o crescimento de cada ponto de alocação (RFC-0005 §5 R1, `mem.leak`, confiança média). O limiar de crescimento
`mem.leak_min_growth_bytes` é reduzido do padrão para 1 MiB em [main.go](main.go): a janela tem dois segundos, e o crescimento padrão não
apareceria nela. O limiar pertence ao exemplo; o padrão permanece na biblioteca (ADR-0013).

## Ler o relatório

O defeito deste exemplo está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="mem\.leak" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a memória que continua em uso entre os dois instantâneos: 23 MiB.

<!-- verify expect="Retained memory grows [0-9]+ MiB between snapshots" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.defect`, o arquivo `main.go` e a linha 34, que é a linha que guarda um bloco em um cache que nada
esvazia:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="cache\[i\] = block" -->
```sh
sed -n '34p' main.go
```

**Evidência.** `inuse_growth` vale 23984546 bytes frente ao limiar de 1048576: a memória em uso cresce entre os dois instantâneos do heap.

<!-- verify expect="metric.{1,5}inuse_growth" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção dê a cada cache um limite e uma validade, remova as entradas do mapa quando o seu dono termina, e
copie a fatia que segura um array grande. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.leak' || true
```

## Executar

<!-- verify expect="mem\.leak main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-leak
```

<!-- verify expect="^$" -->
```sh
./problem-mem-leak -fixed
```

Com `-fixed` o comando não imprime nada.

## Saída esperada

O defeito imprime um achado: `mem.leak`, a função `main.defect` e a linha da atribuição ao mapa em `main.go`.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre `cache[i] = block` a cada passo e `bounded[i%4] = block`: quatro chaves são preenchidas quando o programa começa e
sobrescritas em turno, então o mapa não cresce durante a sessão.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-leak
```
