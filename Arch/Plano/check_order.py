#!/usr/bin/env python3
"""check_order.py — garante que nenhuma tarefa do Plano depende para frente.

Uso: python3 Plano/check_order.py <next_steps.md | diretório>

- Lê os cabeçalhos `### BE-Fx-NNN — ...` / `### FE-Fx-NNN — ...` na ordem de
  aparição (num diretório, os `.md` são lidos em ordem de nome, recursivamente).
  Aceita `—`, `–` ou `-` como travessão; cabeçalho `BE-/FE-` fora dessa forma é
  `(formato inválido)`. Blocos de código (``` ou ~~~) são ignorados.
- Em cada tarefa lê a linha `- Depende de:` (IDs separados por vírgula; `—` ou
  `nenhuma` significa sem dependência).
- Falha quando uma dependência é tarefa posterior ou inexistente na mesma
  trilha, ou quando é um marco `MS-NN` não declarado em
  `Plano/Backend/roadmap.md` (cabeçalho `## MS-NN` ou linha de tabela
  `| MS-NN`). O `Plano/` é localizado subindo a partir do caminho informado.

Saída em falha, uma linha por problema:
  BE-F1-014 depende de BE-F1-020 (posterior)
  BE-F1-014 depende de BE-F1-021 (inexistente)
  FE-F1-003 depende de MS-07 (marco não declarado)

Só biblioteca padrão. Exit 0 quando tudo é válido, 1 em falha.
"""
import re
import sys
from pathlib import Path

TASK_HEADING_RE = re.compile(r"^###\s+((?:BE|FE)-F\d-\d{3})\s+[—–-]")
BAD_HEADING_RE = re.compile(r"^#{1,6}\s+((?:BE|FE)-F\d-\d{3})(?![A-Za-z0-9])")
HEADING_LINE_RE = re.compile(r"^#{1,6}\s")
FENCE_RE = re.compile(r"^\s*(```|~~~)")
DEPENDS_RE = re.compile(r"^\s*-\s*Depende de:\s*(.*)$")
TASK_ID_RE = re.compile(r"(?:BE|FE)-F\d-\d{3}")
MS_ID_RE = re.compile(r"MS-\d{2}")
ANY_DEP_RE = re.compile(r"(?:BE|FE)-F\d-\d{3}|MS-\d{2}")
MS_DECL_RE = re.compile(r"^(?:#{1,6}\s+|\s*\|\s*)(MS-\d{2})(?![A-Za-z0-9])")
NONE_TOKENS = {"", "—", "–", "-", "nenhuma", "nenhum"}


def collect_files(target: Path):
    if target.is_dir():
        # Tarefas/ repete os IDs da fila em formato de execução; a ordem vem só de next_steps.
        return sorted(p for p in target.rglob("*.md") if "Tarefas" not in p.relative_to(target).parts)
    return [target]


def parse_tasks(files):
    """Retorna lista de (id, arquivo, linha, deps|None) em ordem de aparição."""
    tasks = []
    bad_headings = []
    for path in files:
        current = None
        in_fence = False
        for n, line in enumerate(path.read_text(encoding="utf-8-sig").splitlines(), start=1):
            if FENCE_RE.match(line):
                in_fence = not in_fence
                continue
            if in_fence:
                continue  # blocos de código não contêm tarefas nem dependências
            m = TASK_HEADING_RE.match(line)
            if m:
                current = {"id": m.group(1), "file": path, "line": n, "deps": None}
                tasks.append(current)
                continue
            if HEADING_LINE_RE.match(line):
                current = None  # outro cabeçalho encerra a tarefa
                b = BAD_HEADING_RE.match(line)
                if b:
                    bad_headings.append(f"{b.group(1)} cabeçalho fora do modelo \"### ID — título\" ({path.name}:{n}) (formato inválido)")
                continue
            if current is None or current["deps"] is not None:
                continue
            d = DEPENDS_RE.match(line)
            if d:
                current["deps"] = parse_deps(d.group(1))
    return tasks, bad_headings


def parse_deps(text: str):
    text = text.split("#", 1)[0]  # comentário à direita
    deps = []
    for token in text.split(","):
        token = token.strip()
        if token.lower() in NONE_TOKENS:
            continue
        m = ANY_DEP_RE.search(token)
        deps.append(m.group(0) if m else token)
    return deps


def find_roadmap(start: Path):
    for p in [start] + list(start.parents):
        if p.name == "Plano":
            return p / "Backend" / "roadmap.md"
    return None


def declared_milestones(roadmap: Path):
    if roadmap is None or not roadmap.is_file():
        return set()
    found = set()
    for line in roadmap.read_text(encoding="utf-8-sig").splitlines():
        m = MS_DECL_RE.match(line)
        if m:
            found.add(m.group(1))
    return found


def main(argv):
    if len(argv) != 2:
        print("Uso: python3 Plano/check_order.py <next_steps.md | diretório>")
        return 2
    target = Path(argv[1]).resolve()
    if not target.exists():
        print(f"ERRO: {target} não existe")
        return 2

    tasks, failures = parse_tasks(collect_files(target))
    milestones = declared_milestones(find_roadmap(target))

    position = {}
    for i, t in enumerate(tasks):
        if t["id"] in position:
            failures.append(f"{t['id']} duplicado ({t['file'].name}:{t['line']})")
        position.setdefault(t["id"], i)

    checked = 0
    for i, t in enumerate(tasks):
        if t["deps"] is None:
            failures.append(f"{t['id']} sem linha \"Depende de\" ({t['file'].name}:{t['line']})")
            continue
        for dep in t["deps"]:
            checked += 1
            if MS_ID_RE.fullmatch(dep):
                if dep not in milestones:
                    failures.append(f"{t['id']} depende de {dep} (marco não declarado)")
            elif TASK_ID_RE.fullmatch(dep):
                if dep not in position:
                    failures.append(f"{t['id']} depende de {dep} (inexistente)")
                elif position[dep] >= i:
                    failures.append(f"{t['id']} depende de {dep} (posterior)")
            else:
                failures.append(f"{t['id']} depende de {dep} (formato inválido)")

    for f in failures:
        print(f)
    if failures:
        print(f"FALHA: {len(failures)} problema(s) em {len(tasks)} tarefa(s)")
        return 1
    print(f"OK: {len(tasks)} tarefa(s), {checked} dependência(s) verificada(s), {len(milestones)} marco(s) declarado(s)")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
