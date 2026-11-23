# Estados — sessão de coleta

Mostra os estados de uma sessão e as transições permitidas. Fontes: RFC-0002 §6; DER-02 §2; RFC-0012 §5 R7.

```mermaid
stateDiagram-v2
  [*] --> pending: POST aceito
  pending --> collecting: semaforo obtido
  pending --> failed: ocupado ou limite
  collecting --> analyzing: perfis coletados
  collecting --> canceled: DELETE ou contexto cancelado
  collecting --> failed: erro de coleta
  analyzing --> done: Report montado
  analyzing --> failed: erro ou panico recuperado
  analyzing --> canceled: DELETE
  done --> [*]: descartada por limite de retencao
  failed --> [*]
  canceled --> [*]
```
