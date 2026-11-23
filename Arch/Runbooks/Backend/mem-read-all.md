# Leitura inteira em memória (`mem.read_all`)

**Problema:** PRJ-04/P-MEM-03 · **Detector:** RFC-0005 §5 R3 · **Receita de coleta:** `memory-growth` (PRJ-04 §4)

## 1. Quando usar

`io.ReadAll` ou `os.ReadFile` aparece com volume alto e objetos grandes.

## 2. Impacto

Memória proporcional ao tamanho do arquivo ou do corpo; uma entrada grande derruba o processo.

## 3. Diagnóstico

1. Vá à linha e veja o que é lido: corpo de requisição, resposta de outro serviço, arquivo.
2. Confira se existe limite de tamanho na entrada.

## 4. Mitigação imediata

Imponha limite de tamanho na borda (`http.MaxBytesReader`) para conter o pior caso.

## 5. Resolução

- Processe em fluxo: `io.Copy`, `json.Decoder`, `bufio.Scanner`.
- Quando precisar do conteúdo inteiro, limite o tamanho antes de ler.

Exemplo:

```go
// antes: o corpo inteiro vai para a memoria
b, err := io.ReadAll(resp.Body)
if err != nil {
	return err
}
_, err = dst.Write(b)

// depois: em fluxo
_, err := io.Copy(dst, resp.Body)
```

## 6. Verificação

Receita `memory-growth` com entrada grande: o ponto não aparece.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-MEM-03); RFC-0005 §5 R3; PRJ-12 §2.
