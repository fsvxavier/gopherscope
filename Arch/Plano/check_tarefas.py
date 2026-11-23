#!/usr/bin/env python3
"""Confere as pastas Tarefas/ contra a fila de next_steps/.

Uso: python3 Plano/check_tarefas.py Plano/Backend   (ou Plano/Frontend)
     python3 Plano/check_tarefas.py Plano/Backend --parcial   (só confere os arquivos existentes)

Para cada tarefa `### <ID> — <título>` de `next_steps/F<n>.md` deve existir exatamente um
arquivo `Tarefas/F<n>/<ID>.md` que:
  - começa com o mesmo cabeçalho `### <ID> — <título>`;
  - traz a linha de status e os campos obrigatórios do modelo (Plano/README.md §9);
  - repete em `**Depende de:**` exatamente as dependências da fila;
  - tem pelo menos três passos `- [ ] Passo`, ao menos um ciclo TDD ("Teste que falha" e
    "Rodar e ver falhar"), os blocos Interfaces e Foco de revisão e as seções Verificação,
    Aceite, Fora de escopo e Estimativa;
  - não cita tarefa posterior da mesma trilha como dependência.
Sai com 1 e lista as falhas quando algo não confere.
"""
import re
import sys
from pathlib import Path

HEAD_RE = re.compile(r"^###\s+((?:BE|FE)-F(\d)-\d{3})\s+[—–-]\s+(.*\S)\s*$")
DEP_RE = re.compile(r"^\s*-\s*Depende de:\s*(.*)$")
ID_RE = re.compile(r"(?:BE|FE)-F\d-\d{3}|MS-\d{2}")
REQUIRED = [
    "> **Status:**",
    "- **Depende de:**",
    "- **Marco:**",
    "- **Requisitos:**",
    "- **Lê antes:**",
    "- **Motivo:**",
    "- **Arquivos:**",
    "- **Interfaces:**",
    "- **Foco de revisão:**",
    "**Para agentes executores:**",
    "**Verificação:**",
    "**Aceite:**",
    "**Fora de escopo:**",
    "**Estimativa:**",
]


def queue(trail: Path):
    tasks = []
    for f in sorted((trail / "next_steps").glob("F*.md")):
        cur = None
        for line in f.read_text(encoding="utf-8").splitlines():
            m = HEAD_RE.match(line)
            if m:
                cur = {"id": m.group(1), "phase": m.group(2), "title": m.group(3), "deps": None,
                       "marco": None, "est": None}
                tasks.append(cur)
                continue
            mm = re.match(r"^\s*-\s*Marco:\s*(.*\S)\s*$", line)
            if mm and cur is not None and cur["marco"] is None:
                cur["marco"] = mm.group(1)
            me = re.match(r"^\s*-\s*Estimativa:\s*(.*\S)\s*$", line)
            if me and cur is not None and cur["est"] is None:
                cur["est"] = me.group(1)
            d = DEP_RE.match(line)
            if d and cur is not None and cur["deps"] is None:
                cur["deps"] = set(ID_RE.findall(d.group(1)))
    return tasks


def main(argv):
    if len(argv) < 2:
        print(__doc__.strip().splitlines()[2])
        return 2
    trail = Path(argv[1])
    partial = "--parcial" in argv
    tasks = queue(trail)
    order = {t["id"]: i for i, t in enumerate(tasks)}
    fails = []
    done = 0
    for t in tasks:
        path = trail / "Tarefas" / f"F{t['phase']}" / f"{t['id']}.md"
        if not path.exists():
            if not partial:
                fails.append(f"{t['id']}: falta {path}")
            continue
        done += 1
        text = path.read_text(encoding="utf-8")
        first = next((l for l in text.splitlines() if l.strip()), "")
        m = HEAD_RE.match(first)
        if not m or m.group(1) != t["id"] or m.group(3) != t["title"]:
            fails.append(f"{t['id']}: cabeçalho difere da fila (esperado '### {t['id']} — {t['title']}')")
        for field in REQUIRED:
            if field not in text:
                fails.append(f"{t['id']}: falta o campo {field}")
        steps = len(re.findall(r"^- \[[ x]\] Passo", text, re.M))
        if steps < 3:
            fails.append(f"{t['id']}: só {steps} passo(s); mínimo 3")
        if not re.search(r"^- \[[ x]\] Passo \d+ — \*\*Teste que falha", text, re.M):
            fails.append(f"{t['id']}: sem passo 'Teste que falha' (ciclo TDD, README §9)")
        if not re.search(r"^- \[[ x]\] Passo \d+ — \*\*Rodar e ver falhar", text, re.M):
            fails.append(f"{t['id']}: sem passo 'Rodar e ver falhar' (ciclo TDD, README §9)")
        dm = re.search(r"^- \*\*Depende de:\*\*\s*(.*)$", text, re.M)
        deps = set(ID_RE.findall(dm.group(1))) if dm else set()
        if deps != (t["deps"] or set()):
            fails.append(f"{t['id']}: Depende de {sorted(deps)} ≠ fila {sorted(t['deps'] or set())}")
        em = re.search(r"^\*\*Estimativa:\*\*\s*(.*\S)\s*$", text, re.M)
        if t["est"] and (not em or em.group(1) != t["est"]):
            fails.append(f"{t['id']}: Estimativa '{em.group(1) if em else ''}' ≠ fila '{t['est']}'")
        mk = re.search(r"^- \*\*Marco:\*\*\s*(.*\S)\s*$", text, re.M)
        if t["marco"] and mk and set(ID_RE.findall(mk.group(1))) != set(ID_RE.findall(t["marco"])):
            fails.append(f"{t['id']}: Marco '{mk.group(1)}' ≠ fila '{t['marco']}'")
        for d in deps:
            if d in order and order[d] >= order[t["id"]]:
                fails.append(f"{t['id']}: depende de {d}, posterior ou igual na fila")
    extra = {p.stem for p in (trail / "Tarefas").rglob("*-F*-*.md")} - set(order)
    for e in sorted(extra):
        fails.append(f"{e}: arquivo em Tarefas/ sem tarefa na fila")
    for f in fails:
        print(f)
    if fails:
        print(f"FALHA: {len(fails)} problema(s); {done}/{len(tasks)} arquivos de tarefa")
        return 1
    print(f"OK: {done}/{len(tasks)} arquivos de tarefa conferidos")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
