# Latência de escalonador (`rt.sched_latency`)

**Problema:** PRJ-04/P-RT-02 · **Detector:** RFC-0008 §5 R2 · **Receita de coleta:** `gc-latency` (PRJ-04 §4)

## 1. Quando usar

Goroutines prontas para rodar esperam processador por tempo alto no percentil 99.

## 2. Impacto

Latência que não aparece em nenhum perfil pprof: a goroutine não está bloqueada nem rodando.

## 3. Diagnóstico

1. Confira `GOMAXPROCS` contra o limite de CPU do contêiner: valor acima do limite causa estrangulamento.
2. Veja se há `cpu.busy_loop` ou trabalho de CPU longo que não cede o processador.
3. Confira se há mais goroutines de CPU intensiva que processadores.
4. Se o local aponta uma função que ocupa o processador e não quem espera, leia RFC-0008 §10.1 (2026-12-01 e a entrada de implementação de BE-F5-014): o p99 não conta mais as esperas de goroutines do runtime e do leitor do trace, e o local vem só das esperas com quadro de usuário. Ainda assim, com GOMAXPROCS saturado pela carga, o achado pode apontar a carga quando quem espera é outra goroutine do programa, ou da própria biblioteca (que continua contando: O1, decidido pelo owner em 2026-12-01).
5. Limitação conhecida (RFC-0008 §10.1, decisão do owner de 2026-12-02): com cota de CPU baixa (1 ou 2 CPUs), o local pode apontar a função que cria as goroutines em vez da que espera, em cerca de 15% das execuções medidas. Se o local cair numa função que só dispara goroutines, olhe as goroutines que ela cria.

## 4. Mitigação imediata

Aumente o limite de CPU ou reduza a carga por instância.

## 5. Resolução

- Alinhe `GOMAXPROCS` ao limite real de CPU.
- Limite a concorrência de trabalho de CPU ao número de processadores.
- Separe trabalho pesado em fila própria, com poucos workers.

## 6. Verificação

Trace com a mesma carga: o percentil 99 de espera por processador cai abaixo do limiar.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-RT-02); RFC-0008 §5 R2 e a entrada de implementação de BE-F5-014 em §10.1; PRJ-12 §2.

Cobaia (RFC-0008 §9 T5): `internal/testprog/oversub`; a versão corrigida usa dois trabalhadores para dois processadores.
