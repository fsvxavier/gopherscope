# Laço sem bloqueio (`cpu.busy_loop`)

**Problema:** PRJ-04/P-CPU-06 · **Detector:** RFC-0004 §5 R6 · **Receita de coleta:** `cpu-high` (PRJ-04 §4)

## 1. Quando usar

Uma função sua ocupa pelo menos 0,9 de um núcleo durante a janela (`cpu.busy_core_fraction`), com até 4 quadros abaixo dela, no máximo 3 pilhas distintas e sem espera por nenhuma amostra. A regra cobre goroutines de trabalho com pilha rasa: um laço sob handler HTTP (`net/http`, `serverHandler`, `ServeHTTP`) tem pilha mais funda e não dispara.

## 2. Impacto

Um núcleo desperdiçado por goroutine nesse estado; atrasa as demais e aumenta a latência de escalonador.

## 3. Diagnóstico

1. Vá à linha: procure `for` com `select` que tem `default`, laço de espera por condição sem bloqueio, ou nova tentativa sem intervalo. Um laço apertado que só faz conta, sem `select` nem espera, também aparece aqui: a linha é a do corpo que gira (o programa-cobaia `busyloop` mostra o caso).
2. Confira se é cálculo legítimo: o detector não distingue (confiança média). Se for, o problema é `cpu.hot_path`.

## 4. Mitigação imediata

Reinício só adia. Se houver opção de configuração que desligue a rotina, use.

## 5. Resolução

- Troque espera ativa por bloqueio em channel, `sync.Cond` ou `time.Ticker`.
- Em nova tentativa, use intervalo com recuo exponencial e respeite o `context`.
- Remova o `default` do `select` que não precisa dele.

Exemplo:

```go
// antes: gira sem parar
for {
	select {
	case v := <-ch:
		handle(v)
	default:
	}
}

// depois: bloqueia ate ter trabalho ou cancelamento
for {
	select {
	case v := <-ch:
		handle(v)
	case <-ctx.Done():
		return
	}
}
```

## 6. Verificação

Receita `cpu-high` com o serviço ocioso: a CPU fica perto de zero.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CPU-06); RFC-0004 §5 R6; PRJ-12 §2.
