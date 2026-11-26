# Concatenação de strings em laço (`mem.string_concat`)

**Problema:** PRJ-04/P-MEM-05 · **Detector:** RFC-0005 §5 R5 · **Receita de coleta:** `gc-latency` (PRJ-04 §4)

## 1. Quando usar

Muitas alocações de string a partir de uma linha sua, e o perfil de CPU da mesma coleta mostra a concatenação (`runtime.concatstring2` a `concatstring5` ou `concatstrings`) nessa linha. Sem o perfil de CPU o detector não avalia.

## 2. Impacto

Cada `+=` cria uma string nova e copia a anterior: custo quadrático no tamanho final.

## 3. Diagnóstico

1. Vá à linha: há `+=` ou `a + b` dentro de laço.

## 4. Mitigação imediata

Não há; a correção é pequena.

## 5. Resolução

- Use `strings.Builder`, com `Grow` quando o tamanho é previsível.
- Para juntar uma lista, use `strings.Join`.

Exemplo:

```go
// antes
var s string
for _, p := range parts {
	s += p + ","
}

// depois
var b strings.Builder
for _, p := range parts {
	b.WriteString(p)
	b.WriteByte(',')
}
s := b.String()
```

## 6. Verificação

Receita `gc-latency`: o ponto sai da lista.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-MEM-05); RFC-0005 §5 R5; PRJ-12 §2.
