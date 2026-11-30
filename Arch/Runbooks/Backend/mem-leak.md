# Vazamento de memória (`mem.leak`)

**Problema:** PRJ-04/P-MEM-01 · **Detector:** RFC-0005 §5 R1 · **Receita de coleta:** `memory-growth` (PRJ-04 §4)

## 1. Quando usar

A memória do processo sobe sem voltar, ou o relatório mostra um ponto de alocação cujo `inuse_space` cresceu entre dois retratos.

## 2. Impacto

O processo é morto por falta de memória; antes disso, o coletor trabalha cada vez mais.

## 3. Diagnóstico

1. Veja no cartão os dois valores e a taxa de crescimento.
2. Vá à linha: é onde a memória é **alocada**, não onde fica retida. Procure quem guarda a referência: map ou slice de pacote, cache, campo de struct de vida longa.
3. Repita a receita com intervalo maior (10 minutos). Cache enchendo estabiliza; vazamento continua crescendo.
4. Se o subtipo aparecer (`map_growth` ou `slice_growth`), procure a coleção que só recebe inserção. No Go 1.27.4 o subtipo de map não aparece no perfil de heap (a pilha da inserção traz só o quadro do usuário, RFC-0005 §10.1): nesse caso a ausência de subtipo não quer dizer nada, e a coleção se acha pela linha.
5. Se a memória do processo cresce e o heap não, a causa está fora do heap do Go (cgo, mmap) e o perfil não vê.

## 4. Mitigação imediata

Reiniciar o processo libera a memória e dá tempo. Defina `GOMEMLIMIT` para o coletor agir antes do limite do contêiner.

## 5. Resolução

- Dê limite e expiração a todo cache.
- Remova entradas de map quando o dono termina.
- Ao guardar um pedaço de slice ou de string grande, copie o pedaço para soltar o original.
- Pare `time.Ticker` e cancele `context` que não são mais usados.

Exemplo:

```go
// antes: o subslice mantem vivo o array inteiro
head := big[:16]
cache[key] = head

// depois: copia so o que precisa
cache[key] = slices.Clone(big[:16])
```

## 6. Verificação

Receita `memory-growth` com o mesmo intervalo: o ponto não cresce acima do limiar. Acompanhe a memória do processo por algumas horas.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-MEM-01); RFC-0005 §5 R1; PRJ-12 §2.
