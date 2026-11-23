# Regex compilada a cada requisição (`cpu.regex_compile`)

**Problema:** PRJ-04/P-CPU-03 · **Detector:** RFC-0004 §5 R3 · **Receita de coleta:** `cpu-high` (PRJ-04 §4)

## 1. Quando usar

`regexp.Compile` ou `regexp.MustCompile` aparece em perfil colhido com o serviço em regime.

## 2. Impacto

Compilar uma expressão custa muito mais que usá-la; o custo se repete a cada chamada e gera alocação.

## 3. Diagnóstico

1. Vá à linha indicada: há uma chamada de compilação dentro de função chamada por requisição.
2. Confira se a expressão é constante. Se é montada com dado da requisição, o caso é outro (veja a resolução).

## 4. Mitigação imediata

Não há mitigação operacional; a correção é pequena e de baixo risco.

## 5. Resolução

- Mova a compilação para variável de pacote.
- Se a expressão depende de dado dinâmico, guarde as compiladas em cache com limite.
- Para casos simples, troque por `strings.Contains`, `strings.HasPrefix` ou `strings.Cut`.

Exemplo:

```go
// antes
func handler(s string) bool {
	re := regexp.MustCompile(`^[a-z0-9-]+$`)
	return re.MatchString(s)
}

// depois
var slugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

func handler(s string) bool {
	return slugRe.MatchString(s)
}
```

## 6. Verificação

Receita `cpu-high`: `regexp.Compile` não aparece mais em regime.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CPU-03); RFC-0004 §5 R3; PRJ-12 §2.
