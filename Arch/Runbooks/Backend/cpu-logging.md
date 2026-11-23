# Log em caminho crítico (`cpu.logging`)

**Problema:** PRJ-04/P-CPU-05 · **Detector:** RFC-0004 §5 R5 · **Receita de coleta:** `cpu-high` (PRJ-04 §4)

## 1. Quando usar

Formatação e escrita de log somam fração relevante da CPU a partir de uma linha sua.

## 2. Impacto

O serviço gasta CPU e alocação para produzir texto que quase ninguém lê; em pico, o log vira o gargalo.

## 3. Diagnóstico

1. Vá à linha indicada e veja o nível do log e se está dentro de laço.
2. Confira se o argumento é formatado mesmo quando o nível está desligado (`fmt.Sprintf` antes da chamada de log).

## 4. Mitigação imediata

Suba o nível de log em produção por configuração.

## 5. Resolução

- Tire log de dentro de laço; registre um resumo depois.
- Use log estruturado com campos em vez de `fmt.Sprintf`.
- Proteja log caro com checagem de nível.
- Amostre logs repetitivos.

Exemplo:

```go
// antes: formata sempre
logger.Debug(fmt.Sprintf("item %v", item))

// depois: so formata se o nivel estiver ligado
if logger.Enabled(ctx, slog.LevelDebug) {
	logger.Debug("item", "item", item)
}
```

## 6. Verificação

Receita `cpu-high` com a mesma carga.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CPU-05); RFC-0004 §5 R5; PRJ-12 §2.
