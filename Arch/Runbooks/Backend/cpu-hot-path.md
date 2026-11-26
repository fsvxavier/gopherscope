# Função quente (`cpu.hot_path`)

**Problema:** PRJ-04/P-CPU-01 · **Detector:** RFC-0004 §5 R1 · **Receita de coleta:** `cpu-high` (PRJ-04 §4)

## 1. Quando usar

O relatório aponta uma função sua com fração alta de CPU própria, ou a CPU do serviço está alta sem causa aparente. Com subtipo `data_structure`, o local chama mapa, hash ou cópia de memória dentro de laço, com fração acima de `cpu.hot_cum_share` (30%).

## 2. Impacto

Latência sobe com a carga; o serviço escala em máquinas para compensar um algoritmo.

## 3. Diagnóstico

1. Abra o cartão do problema e vá à linha indicada: é a linha com mais amostras dentro da função. Se essa linha for o cabeçalho de um `for`, a causa está no corpo do laço, que recebe as amostras do próprio laço (o programa-cobaia `hotpath` mostra isso: a linha do corpo recebe a maior parte das amostras).
2. Olhe a pilha resumida: quem chama essa função e com que frequência (o acumulado do chamador).
3. No flame graph de `cpu`, veja se a largura está na própria função (laço) ou no que ela chama (estrutura de dados).
4. Procure o padrão: busca linear dentro de laço, ordenação repetida, laço aninhado sobre a mesma coleção.

## 4. Mitigação imediata

Se o caminho é opcional (relatório, exportação), desligue-o por configuração ou limite o tamanho da entrada.

## 5. Resolução

- Troque busca linear por `map` ou por índice montado uma vez.
- Tire do laço o que não muda entre iterações.
- Limite ou pagine a entrada.
- Guarde em cache o resultado, com limite de tamanho e expiração.

Exemplo:

```go
// antes: O(n*m)
for _, o := range orders {
	for _, c := range customers {
		if c.ID == o.CustomerID { /* ... */ }
	}
}

// depois: O(n+m)
byID := make(map[int64]Customer, len(customers))
for _, c := range customers {
	byID[c.ID] = c
}
for _, o := range orders {
	c := byID[o.CustomerID]
	_ = c
}
```

## 6. Verificação

Rode a receita `cpu-high` com a mesma carga: o problema some ou a fração cai abaixo do limiar.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CPU-01); RFC-0004 §5 R1; PRJ-12 §2.
