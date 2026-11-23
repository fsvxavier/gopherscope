# Vazamento de goroutine (`conc.goroutine_leak`)

**Problema:** PRJ-04/P-CON-01 · **Detector:** RFC-0006 §5 R1, R2 · **Receita de coleta:** `goroutine-growth` (PRJ-04 §4)

## 1. Quando usar

O número de goroutines só cresce, ou o relatório mostra goroutines vazadas pelo perfil `goroutineleak` ou um grupo que cresce entre retratos.

## 2. Impacto

Memória e descritores presos; no limite, o processo cai.

## 3. Diagnóstico

1. Veja a confiança: `high` veio do runtime (prova); `medium` veio do crescimento entre retratos.
2. Vá à linha onde as goroutines estão paradas e à linha que as criou (`created by`, na evidência).
3. Identifique o que elas esperam: envio em channel sem leitor, recepção em channel que ninguém fecha, chamada externa sem prazo.
4. Se o perfil do runtime não acusa e o grupo cresce, suspeite de I/O sem timeout: o perfil `goroutineleak` não vê bloqueio em rede.

## 4. Mitigação imediata

Reiniciar libera. Se a causa é dependência lenta, um timeout por configuração estanca o crescimento.

## 5. Resolução

- Toda goroutine precisa de um caminho de saída: `context` cancelável em todo `select`.
- Quem envia fecha o channel; quem recebe usa `for range` ou confere o fechamento.
- Use channel com buffer de 1 quando o receptor pode desistir.
- Toda chamada externa com `context` e prazo.

Exemplo:

```go
// antes: se o chamador desistir, a goroutine fica presa no envio
ch := make(chan Result)
go func() { ch <- work() }()
select {
case r := <-ch:
	return r, nil
case <-ctx.Done():
	return Result{}, ctx.Err()
}

// depois: buffer de 1 deixa a goroutine terminar
ch := make(chan Result, 1)
go func() { ch <- work() }()
```

## 6. Verificação

Receita `goroutine-growth`: nenhum grupo cresce; o perfil `goroutineleak` vem vazio. Em teste, use `go.uber.org/goleak`.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CON-01); RFC-0006 §5 R1, R2; PRJ-12 §2.
