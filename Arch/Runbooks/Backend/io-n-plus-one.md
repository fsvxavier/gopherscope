# N+1 de consultas (`io.n_plus_one`)

**Problema:** PRJ-04/P-IO-03 · **Detector:** RFC-0007 §5 R3 · **Receita de coleta:** `cpu-high` (PRJ-04 §4)

## 1. Quando usar

Um ponto do seu código concentra as chamadas ao banco. A confiança é baixa: o perfil mostra concentração, não prova o laço.

## 2. Impacto

Uma requisição faz dezenas ou centenas de consultas; a latência cresce com o tamanho da lista.

## 3. Diagnóstico

1. Vá à linha e veja se a consulta está dentro de `for`.
2. Confirme no log de consultas do banco ou no tracing: muitas consultas iguais, mudando só o parâmetro.

## 4. Mitigação imediata

Limite o tamanho da lista (paginação).

## 5. Resolução

- Busque tudo de uma vez: `WHERE id = ANY($1)` ou `IN (...)`, ou `JOIN`.
- Carregue em lote e monte um `map` por chave.
- Para leitura repetida, cache com expiração.

## 6. Verificação

Conte as consultas por requisição antes e depois (tracing ou log do banco).

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-IO-03); RFC-0007 §5 R3; PRJ-12 §2.
