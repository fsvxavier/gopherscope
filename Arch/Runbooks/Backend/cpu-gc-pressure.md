# Pressão do coletor de lixo (`cpu.gc_pressure`)

**Problema:** PRJ-04/P-CPU-04 · **Detector:** RFC-0004 §5 R4 · **Receita de coleta:** `gc-latency` (PRJ-04 §4)

## 1. Quando usar

O coletor (`runtime.gcBgMarkWorker`, `runtime.gcAssistAlloc`, `runtime.gcDrain`, `runtime.bgsweep`) soma fração alta da CPU. `runtime.mallocgc` é medido à parte, como custo de alocar (`malloc_share`); a amostra de um assist do coletor sob `mallocgc` conta nas duas somas.

## 2. Impacto

CPU gasta sem fazer trabalho útil; latência de cauda sobe porque goroutines da aplicação são chamadas a ajudar o coletor.

## 3. Diagnóstico

1. O problema é do processo: veja na evidência os locais do seu código que mais alocam.
2. Abra os problemas `mem.alloc_churn` da mesma sessão: são a causa mais provável.
3. Confira o tamanho do heap e o limite de memória do contêiner: heap pequeno com muita alocação faz o coletor rodar o tempo todo.

## 4. Mitigação imediata

Se há memória sobrando, aumentar `GOGC` ou definir `GOMEMLIMIT` reduz a frequência de coleta sem mudar código. Meça antes e depois.

## 5. Resolução

- Corrija os maiores alocadores (guia `mem-alloc-churn`).
- Reutilize buffers com `sync.Pool` no caminho quente.
- Pré-aloque slices e maps com capacidade conhecida.

## 6. Verificação

Receita `gc-latency`: a fração de CPU em coleta cai abaixo do limiar; confira também `rt.gc_latency`.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CPU-04); RFC-0004 §5 R4; PRJ-12 §2.
