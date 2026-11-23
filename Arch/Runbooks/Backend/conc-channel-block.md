# Bloqueio em channel (`conc.channel_block`)

**Problema:** PRJ-04/P-CON-04 · **Detector:** RFC-0006 §5 R5 · **Receita de coleta:** `latency-low-cpu` (PRJ-04 §4)

## 1. Quando usar

O perfil `block` mostra muito tempo parado em envio, recepção ou `select` de channel num ponto do seu código.

## 2. Impacto

Um estágio do processamento segura os outros; a latência acompanha o estágio mais lento.

## 3. Diagnóstico

1. Veja o subtipo: bloqueio em **envio** quer dizer consumidor lento; em **recepção**, produtor lento ou pool ocioso (que pode ser normal).
2. Vá à linha e identifique o outro lado do channel.
3. Confira o tamanho do buffer e o número de workers.

## 4. Mitigação imediata

Aumente o número de workers ou o buffer por configuração, se existir.

## 5. Resolução

- Dimensione o pool pelo gargalo real (CPU ou dependência externa).
- Use buffer para absorver rajada, não para esconder consumidor lento.
- Aplique contrapressão explícita: recuse ou enfileire com limite.
- Todo envio com `select` e `ctx.Done()`.

## 6. Verificação

Receita `latency-low-cpu`: a razão de espera no ponto cai.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CON-04); RFC-0006 §5 R5; PRJ-12 §2.
