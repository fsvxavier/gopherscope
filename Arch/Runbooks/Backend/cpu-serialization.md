# Serialização ou parsing caro (`cpu.serialization`)

**Problema:** PRJ-04/P-CPU-02 · **Detector:** RFC-0004 §5 R2 · **Receita de coleta:** `cpu-high` (PRJ-04 §4)

## 1. Quando usar

`encoding/json`, `reflect` ou outro pacote de serialização concentra a CPU a partir de uma chamada sua.

## 2. Impacto

Cada requisição paga o custo de reflexão; a vazão do serviço fica limitada pela serialização.

## 3. Diagnóstico

1. Veja no cartão quanto da fração é `reflect`: se for a maior parte, o custo é da reflexão, não do tamanho do dado.
2. Confira se o mesmo objeto é serializado mais de uma vez por requisição (log, cache e resposta).
3. Confira o tamanho do que é serializado: resposta sem paginação, campo grande que ninguém lê.

## 4. Mitigação imediata

Reduza o tamanho da resposta (paginação, remoção de campos) ou guarde em cache a resposta já serializada.

## 5. Resolução

- Serialize uma vez e reutilize os bytes.
- Use `json.Encoder` direto no `io.Writer` em vez de montar tudo em memória.
- Em caminho muito quente, avalie serializador com geração de código; decida com benchmark.
- Evite `map[string]any` e `interface{}` no caminho quente; use struct tipada.

## 6. Verificação

Receita `cpu-high` com a mesma carga; compare a fração do problema entre as duas sessões.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CPU-02); RFC-0004 §5 R2; PRJ-12 §2.
