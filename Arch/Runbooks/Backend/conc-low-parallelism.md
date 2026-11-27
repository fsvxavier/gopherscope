# Falta de paralelismo (`conc.low_parallelism`)

**Problema:** PRJ-04/P-CON-05 · **Detector:** RFC-0008 §5 R3 · **Receita de coleta:** `gc-latency` (PRJ-04 §4)

## 1. Quando usar

Sob carga, os processadores ficam pouco ocupados e as goroutines esperam num mesmo ponto de sincronização.

## 2. Impacto

O serviço não usa os núcleos que tem; latência alta com máquina ociosa.

## 3. Diagnóstico

1. Confirme que havia carga na janela: sem carga, baixa ocupação é normal (confiança baixa).
2. Vá ao ponto indicado: é o que serializa o trabalho (lock global, channel único, pool de 1).
3. Baixe o `trace.out` e abra com `go tool trace` para ver a linha do tempo por processador.
4. Confira `GOMAXPROCS` contra o limite de CPU do contêiner.

## 4. Mitigação imediata

Não há mitigação operacional genérica.

## 5. Resolução

- Divida o trabalho em partes independentes com `errgroup` e limite de concorrência.
- Troque o lock global por locks por chave.
- Tire do caminho serial o que não precisa de ordem.

## 6. Verificação

Trace com a mesma carga: a ocupação dos processadores sobe e a espera no ponto cai.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CON-05); RFC-0008 §5 R3; PRJ-12 §2.

Cobaia (RFC-0008 §9 T3): `internal/testprog/serial`; o achado aponta a linha do lock global, e a versão corrigida dá um lock por trabalhador.
