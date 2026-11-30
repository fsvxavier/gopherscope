# Criação excessiva de threads (`conc.thread_creation`)

**Problema:** PRJ-04/P-CON-06 · **Detector:** RFC-0006 §5 R6 · **Receita de coleta:** `full` (PRJ-04 §4)

## 1. Quando usar

O processo tem muito mais threads do sistema operacional que `GOMAXPROCS`.

## 2. Impacto

Memória por thread, troca de contexto e risco de bater no limite de threads do sistema.

## 3. Diagnóstico

1. Threads extras surgem quando goroutines ficam presas em chamada de sistema bloqueante ou em cgo.
2. Veja no perfil `threadcreate` as pilhas que não são só do runtime.
3. Procure cgo, resolução de DNS pelo sistema, I/O de arquivo em massa e `runtime.LockOSThread`.

## 4. Mitigação imediata

Limite a concorrência das operações que bloqueiam em chamada de sistema.

## 5. Resolução

- Ponha um semáforo em volta de chamadas cgo ou de I/O de arquivo em massa.
- Prefira o resolvedor de DNS em Go puro quando possível.
- Revise o uso de `runtime.LockOSThread`.

## 6. Verificação

Receita `full`: o número de threads fica próximo de `GOMAXPROCS`.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CON-06); RFC-0006 §5 R6; PRJ-12 §2.
