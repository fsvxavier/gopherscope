# ER — modelo do relatório

Mostra as entidades do `Report` e suas cardinalidades. Fonte: DER-02.

```mermaid
erDiagram
  REPORT ||--|| SESSION : descreve
  REPORT ||--o{ FINDING : contem
  REPORT ||--o{ PROFILE_SUMMARY : resume
  SESSION ||--o{ STEP : executa
  FINDING ||--|| LOCATION : aponta
  FINDING ||--|{ EVIDENCE : justifica
  FINDING ||--o{ FRAME : pilha
  PROFILE_SUMMARY ||--o{ FUNC_STAT : topo
  FINDING ||--o{ EXEMPLAR : correlaciona
  REPORT {
    int schema_version
  }
  SESSION {
    string id
    string state
    string recipe
    string go_version
  }
  FINDING {
    string code
    string severity
    string confidence
    string attribution
    string title
    string why
    string fix
    string runbook
  }
  EXEMPLAR {
    string label
    string value
    float share
    int samples
  }
  LOCATION {
    string function
    string file
    int line
  }
  EVIDENCE {
    string metric
    int value
    string unit
    int threshold
  }
  FRAME {
    string function
    string origin
    bool inlined
  }
  STEP {
    string kind
    int duration_ns
    string skipped
  }
  PROFILE_SUMMARY {
    string kind
    bool is_delta
  }
  FUNC_STAT {
    string function
    int flat
    int cum
  }
```
