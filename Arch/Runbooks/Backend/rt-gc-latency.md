# Latência de GC (`rt.gc_latency`)

**Problema:** PRJ-04/P-RT-01 · **Detector:** RFC-0008 §5 R1 · **Receita de coleta:** `gc-latency` (PRJ-04 §4)

## 1. Quando usar

O trace mostra fração alta do tempo em coleta de lixo ou em assistência de marcação.

## 2. Impacto

Latência de cauda: requisições param para ajudar o coletor.

## 3. Diagnóstico

1. Veja se o peso está na coleta em si ou na assistência feita pelas goroutines da aplicação.
2. Abra os problemas `mem.alloc_churn` e `cpu.gc_pressure` da mesma sessão. Sem o perfil `allocs` na sessão, o achado sai com confiança baixa e sem local: colete `allocs` junto com o trace (RFC-0008 §5 R1).
3. Confira o tamanho do heap vivo contra o limite de memória.

## 4. Mitigação imediata

Ajuste `GOGC` e `GOMEMLIMIT` se houver memória disponível.

## 5. Resolução

- Reduza a taxa de alocação (guia `mem-alloc-churn`).
- Reduza o heap vivo: menos ponteiros, estruturas mais compactas.
- Reutilize objetos de vida curta.

## 6. Verificação

Receita `gc-latency`: as frações caem abaixo dos limiares.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-RT-01); RFC-0008 §5 R1; PRJ-12 §2.

Cobaia (RFC-0008 §9 T4): `internal/testprog/gcheavy`; a versão corrigida reusa um buffer e não aloca no laço.
