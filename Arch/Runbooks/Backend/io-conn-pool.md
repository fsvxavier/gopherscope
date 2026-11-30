# Pool de conexões mal dimensionado (`io.conn_pool_starvation`)

**Problema:** PRJ-04/P-IO-02 · **Detector:** RFC-0007 §5 R2 · **Receita de coleta:** `latency-low-cpu` (PRJ-04 §4)

## 1. Quando usar

Goroutines esperando em `database/sql.(*DB).conn` ou na fila de conexões do `net/http.Transport`.

## 2. Impacto

As requisições fazem fila por conexão, mesmo com o banco ou o serviço de destino ociosos.

## 3. Diagnóstico

1. Confirme pelo cartão quantas goroutines esperam conexão.
2. Confira `db.Stats()`: `WaitCount` e `WaitDuration` crescendo, `InUse` igual a `MaxOpenConnections`.
3. Antes de aumentar o pool, procure vazamento de conexão: `rows` sem `Close`, transação sem `Commit` ou `Rollback`, `resp.Body` sem `Close`.
4. Procure transação longa que segura conexão enquanto faz outra coisa.

## 4. Mitigação imediata

Aumente o limite do pool por configuração, respeitando o limite do banco.

## 5. Resolução

- Ajuste `SetMaxOpenConns`, `SetMaxIdleConns` e `SetConnMaxLifetime` à concorrência real.
- HTTP: ajuste `MaxConnsPerHost` e `MaxIdleConnsPerHost`.
- Feche `rows` e `resp.Body` com `defer`.
- Encurte transações; não faça chamada externa dentro delas.

Exemplo:

```go
rows, err := db.QueryContext(ctx, q)
if err != nil {
	return err
}
defer rows.Close() // devolve a conexao ao pool
for rows.Next() {
	// ...
}
return rows.Err()
```

## 6. Verificação

Receita `latency-low-cpu`: nenhuma goroutine esperando conexão; `WaitCount` estável.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-IO-02); RFC-0007 §5 R2; PRJ-12 §2.
