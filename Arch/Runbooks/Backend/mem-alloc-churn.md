# Alocações excessivas (`mem.alloc_churn`)

**Problema:** PRJ-04/P-MEM-02 · **Detector:** RFC-0005 §5 R2 · **Receita de coleta:** `gc-latency` (PRJ-04 §4)

## 1. Quando usar

Um ponto do código aloca muito e retém pouco: `alloc_space` alto, `inuse_space` baixo, num volume de pelo menos `mem.churn_min_bytes` (16 MiB) na janela. O perfil de CPU da mesma coleta dá o subtipo; sem ele o achado sai como `pool`, com confiança média (RFC-0005 §10.1, 2026-11-26).

## 2. Impacto

Pressão no coletor de lixo, CPU desperdiçada e latência de cauda.

## 3. Diagnóstico

1. Veja o subtipo no cartão: `growslice` (o crescimento de slice aparece na CPU do local), conversão entre `string` e `[]byte` (idem), ou `pool` (genérico, sem amostras de CPU que deem o tipo).
2. Vá à linha e veja se está em laço ou em caminho por requisição.
3. Confira o tamanho médio por objeto na evidência: muitos pequenos ou poucos grandes pedem correções diferentes.

## 4. Mitigação imediata

Como em `cpu-gc-pressure`: ajustar `GOGC` ou `GOMEMLIMIT` alivia enquanto a correção não sai.

## 5. Resolução

- Pré-aloque: `make([]T, 0, n)` quando `n` é conhecido.
- Reutilize buffers com `sync.Pool`.
- Evite conversão repetida entre `string` e `[]byte`; trabalhe num tipo só.
- Use `strings.Builder` ou `bytes.Buffer` com `Grow`.

Exemplo:

```go
// antes: realoca varias vezes
var out []Item
for _, r := range rows {
	out = append(out, convert(r))
}

// depois: uma alocacao
out := make([]Item, 0, len(rows))
for _, r := range rows {
	out = append(out, convert(r))
}
```

## 6. Verificação

Receita `gc-latency`: o ponto sai da lista; confirme com benchmark usando `-benchmem`.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-MEM-02); RFC-0005 §5 R2; PRJ-12 §2.
