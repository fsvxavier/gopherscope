# Contenção de mutex (`conc.mutex_contention`)

**Problema:** PRJ-04/P-CON-03 · **Detector:** RFC-0006 §5 R4 · **Receita de coleta:** `latency-low-cpu` (PRJ-04 §4)

## 1. Quando usar

Latência alta com CPU baixa, e o perfil `mutex` mostra muito tempo de espera acumulado num ponto.

## 2. Impacto

As goroutines fazem fila; a vazão não cresce com mais núcleos.

## 3. Diagnóstico

1. A linha indicada é a do `Unlock`: a seção crítica **termina** ali. Suba no código até o `Lock` correspondente.
2. Veja o que há dentro da seção: I/O, serialização, log, alocação, chamada a outro pacote.
3. Na evidência, compare a espera média com a quantidade de contenções: poucas e longas indicam seção lenta; muitas e curtas, lock muito disputado.

## 4. Mitigação imediata

Reduzir a concorrência de entrada diminui a fila, à custa de vazão.

## 5. Resolução

- Encurte a seção crítica: calcule fora, proteja só a troca.
- Se há muito mais leitura que escrita, use `sync.RWMutex`.
- Divida o lock (sharding) por chave.
- Para contador e flag, use `sync/atomic`.
- Para dado quase só de leitura, troque o valor inteiro com `atomic.Pointer`.

Exemplo:

```go
// antes: serializa com o lock na mao
mu.Lock()
b, _ := json.Marshal(state)
mu.Unlock()

// depois: copia sob o lock, serializa fora
mu.Lock()
snap := state.Clone()
mu.Unlock()
b, _ := json.Marshal(snap)
```

## 6. Verificação

Receita `latency-low-cpu` com a mesma carga: a razão de espera cai abaixo do limiar.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CON-03); RFC-0006 §5 R4; PRJ-12 §2.
