# Deadlock ou travamento parcial (`conc.deadlock`)

**Problema:** PRJ-04/P-CON-02 · **Detector:** RFC-0006 §5 R3 · **Receita de coleta:** `stuck` (PRJ-04 §4)

## 1. Quando usar

O serviço não responde ou responde só em parte, com CPU baixa; grande fração das goroutines espera em lock ou channel há minutos.

## 2. Impacto

Indisponibilidade total ou parcial.

## 3. Diagnóstico

1. Guarde o relatório e o dump bruto antes de reiniciar: depois, a evidência some.
2. Veja o grupo que espera há mais tempo, que é o destacado. Ele pode ser só a vítima: com minutos iguais (a granularidade é de 1 minuto), o destaque cai no grupo de maior contagem, e quem segura o lock está em outro grupo. Quem espera é o sintoma; procure o dono.
3. Para lock: ache quem **segura**. Procure uma goroutine que está dentro da seção crítica e parada em outra coisa (outro lock, I/O, channel). No exemplo `deadlock-ab`, o grupo de 50 goroutines espera o primeiro mutex, que a dupla segura: a dupla é a origem, e as 50 são o efeito.
3a. Sem minutos no cabeçalho do dump (`[... N minutes]`), a regra não conta a espera: o runtime só mostra o tempo depois de um GC durante ela. Colete de novo com a espera maior antes de concluir que não há travamento.
4. Padrões: dois locks adquiridos em ordens diferentes; `Lock` sem `Unlock` num caminho de erro; `RLock` reentrante com escritor esperando; chamada externa feita com o lock na mão.

## 4. Mitigação imediata

Reinicie o processo depois de guardar o dump. Se o travamento volta sob carga, reduza a concorrência ou desligue a funcionalidade envolvida.

## 5. Resolução

- Defina uma ordem única de aquisição de locks.
- Use `defer mu.Unlock()` logo após o `Lock`.
- Nunca faça I/O nem envie em channel segurando lock.
- Reduza o estado compartilhado: uma goroutine dona do dado, as outras conversam por channel.

## 6. Verificação

Receita `stuck` sob a mesma carga: nenhuma espera de minutos em sincronização. Rode os testes com `-race`.

## 7. Comunicação

Anexe o relatório exportado (PDF ou DOCX) ao incidente ou ao PR da correção, com as sessões de antes e de depois.

## 8. Pós-incidente

Se o defeito chegou à produção, acrescente um caso de teste ou de benchmark que o reproduza. Se o detector errou (falso positivo ou linha errada), registre conforme `Arch/Runbooks/README.md` §6.

## 9. Referências

PRJ-04 §3 (P-CON-02); RFC-0006 §5 R3; PRJ-12 §2.
