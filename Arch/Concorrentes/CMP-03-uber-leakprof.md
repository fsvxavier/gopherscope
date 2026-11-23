# CMP-03 — Uber LeakProf · Dossiê

**Projeto GopherScope** · v0.1 · 2026-11-22 · Categoria: Detector especializado (interno)

**Legenda de confiança:** **ALTA** = página oficial do projeto ou da empresa, lida em 2026-11-22; **MÉDIA** = fonte secundária única; `[não verificado]` = não consta na página lida ou não foi consultado.

---

## 1 O que é

Ferramenta interna da Uber para detectar vazamento de goroutines em produção, descrita em artigo de 2022. Confiança ALTA para o que o artigo diz.

## 2 Como funciona

Coleta periodicamente as pilhas de goroutines por pprof, seleciona as bloqueadas em envio, recepção ou `select` de channel, agrupa pelo local da operação e trata como suspeito o local cuja contagem passa de um limiar configurável.

## 3 O que detecta sozinho

Goroutines bloqueadas em operação de channel. Um filtro heurístico descarta casos como `select` com temporizador. Notifica os donos do serviço.

## 4 Saída e exportação

Notificação aos donos. Formato de relatório: não consta na página.

## 5 Limites

O próprio artigo diz que a abordagem não é correta nem completa: tem falso negativo (vazamento abaixo do limiar) e falso positivo (bloqueio intencional). Disponibilidade pública do código: `[não verificado]`.

## 6 Implicações para o GopherScope

Valida a heurística de agrupamento por local com limiar, usada em RFC-0006 §5 R2, e o filtro de espera com temporizador. O perfil `goroutineleak` do Go 1.27 resolve o que a heurística não prova, daí a combinação das duas fontes (ADR-0008).

## 7 Fontes

- https://www.uber.com/en-US/blog/leakprof-featherlight-in-production-goroutine-leak-detection/ (2026-11-22)
