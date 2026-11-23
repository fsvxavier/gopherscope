# Chamada externa lenta (`io.slow_external_call`)

**Problema:** PRJ-04/P-IO-01 · **Detector:** RFC-0007 §5 R1 · **Receita de coleta:** `latency-low-cpu` (PRJ-04 §4)

## 1. Quando usar

Muitas goroutines paradas esperando resposta de HTTP ou de banco, a partir de uma linha sua.

## 2. Impacto

A lentidão da dependência vira lentidão do serviço; sem timeout, vira vazamento de goroutine.

## 3. Diagnóstico

1. Veja se o destino é HTTP ou banco e há quanto tempo esperam. Minutos indicam falta de timeout.
2. Vá à linha da chamada e confira: há `context` com prazo? O cliente HTTP tem `Timeout`?
3. O perfil não mede a dependência: confirme a latência dela pelo tracing distribuído ou pelas métricas do outro lado.

## 4. Mitigação imediata

Defina timeout por configuração. Se a dependência está degradada, ative circuit breaker ou resposta de contingência.

## 5. Resolução

- Toda chamada externa com `context.WithTimeout`.
- `http.Client` com `Timeout` e `Transport` configurado; nunca o cliente padrão sem prazo.
- Banco: `QueryContext` e `ExecContext` sempre.
- Circuit breaker e limite de concorrência por dependência.

Exemplo:

```go
// antes: sem prazo
resp, err := http.Get(url)

// depois: prazo pelo contexto
ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
defer cancel()
req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
if err != nil {
	return err
}
resp, err := client.Do(req)
```

## 6. Verificação

Receita `latency-low-cpu` com a dependência lenta simulada: as goroutines não se acumulam.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-IO-01); RFC-0007 §5 R1; PRJ-12 §2.
