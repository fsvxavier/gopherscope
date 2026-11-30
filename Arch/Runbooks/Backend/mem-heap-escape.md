# Escape desnecessário para o heap (`mem.heap_escape`)

**Problema:** PRJ-04/P-MEM-04 · **Detector:** RFC-0005 §5 R4 · **Receita de coleta:** `gc-latency` (PRJ-04 §4)

## 1. Quando usar

Uma linha aloca muitos objetos pequenos no heap, com a alocação feita diretamente pelo auxiliar de objeto (`runtime.newobject` no Go 1.26, `runtime.mallocgc*` no Go 1.27) segundo o perfil de CPU da mesma coleta. A confiança é sempre baixa: o perfil mostra que foi para o heap, não que poderia não ir. Sem o perfil de CPU o detector não avalia.

## 2. Impacto

Alocação e coleta que poderiam não existir.

## 3. Diagnóstico

1. Rode `go build -gcflags='-m' ./<pacote>` e procure a linha: a saída diz `escapes to heap` ou `moved to heap` e o motivo.
2. Causas comuns: devolver ponteiro para variável local, guardar em interface, capturar em closure que sobrevive à função.

## 4. Mitigação imediata

Não há; é otimização.

## 5. Resolução

- Devolva valor em vez de ponteiro para struct pequena.
- Evite converter para interface no caminho quente.
- Passe o destino como parâmetro em vez de alocar dentro.

## 6. Verificação

Benchmark com `-benchmem` antes e depois; `allocs/op` cai.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-MEM-04); RFC-0005 §5 R4; PRJ-12 §2.
