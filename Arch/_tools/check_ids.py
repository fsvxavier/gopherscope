#!/usr/bin/env python3
"""check_ids.py — valida o registro de IDs do acervo.

Uso: python3 _tools/check_ids.py <raiz>

1. Lê `<raiz>/_meta/ids.tsv` (colunas: ID, caminho relativo, título) e falha se
   algum caminho registrado não existir.
2. Varre todo `.md` sob a raiz (exceto `_design/`, `_tools/fixtures/`,
   `.superpowers/` e `.git/`) e falha para todo ID citado que não esteja em
   `ids.tsv`, imprimindo `arquivo:linha ID`.

Convenções:
- IDs de tarefa (`BE-Fx-NNN`, `FE-Fx-NNN`) e marco (`MS-NN`) podem se
  autodeclarar por cabeçalho (`### BE-F1-014 — ...`, `## MS-03 ...`) ou por
  linha de tabela iniciada por `| MS-NN`. ADR, RFC, DER, PRJ e CMP precisam
  estar em `ids.tsv`.
- `TODO-ID` é placeholder permitido: ocorrências são contadas e impressas.
- Trechos entre `<!-- check-ids:off -->` e `<!-- check-ids:on -->` e blocos de
  código cercados (``` ou ~~~) são ignorados (exemplos, modelos, SQL, Go).
- Nos pacotes por repositório , `_meta/ids_externos.tsv` lista os IDs
  de tarefa e de marco da outra trilha, aceitos como referência externa.

Só biblioteca padrão. Exit 0 quando tudo é válido, 1 em falha.
"""
import re
import sys
from pathlib import Path

ID_RE = re.compile(
    r"(?<![A-Za-z0-9_-])"
    r"(ADR-\d{4}|RFC-\d{4}|DER-\d{2}|PRJ-\d{2}|(?:BE|FE)-F\d-\d{3}|MS-\d{2}|CMP-\d{2})"
    r"(?!\d)"
)
SELF_DECLARING_RE = re.compile(r"^(?:BE|FE)-F\d-\d{3}$|^MS-\d{2}$")
HEADING_RE = re.compile(r"^\s{0,3}#{1,6}\s+((?:BE|FE)-F\d-\d{3}|MS-\d{2})(?![A-Za-z0-9])")
TABLE_MS_RE = re.compile(r"^\s*\|\s*(MS-\d{2})(?![A-Za-z0-9])")
OFF_MARK = "<!-- check-ids:off -->"
ON_MARK = "<!-- check-ids:on -->"
TODO = "TODO-ID"
FENCE_RE = re.compile(r"^\s*(```|~~~)")
EXCLUDED_DIRS = ("_design", "_tools/fixtures", ".superpowers", ".git")


def load_registry(root: Path):
    tsv = root / "_meta" / "ids.tsv"
    if not tsv.is_file():
        print(f"ERRO: {tsv.relative_to(root)} não encontrado")
        return None, True
    ids = {}
    failed = False
    for n, raw in enumerate(tsv.read_text(encoding="utf-8-sig").splitlines(), start=1):
        if not raw.strip():
            continue
        parts = raw.split("\t")
        if n == 1 and parts[0].strip().upper() == "ID":
            continue
        if len(parts) < 2:
            print(f"_meta/ids.tsv:{n} linha malformada (esperado ID<TAB>caminho<TAB>título)")
            failed = True
            continue
        ident, path = parts[0].strip(), parts[1].strip()
        if ident in ids:
            print(f"_meta/ids.tsv:{n} {ident} duplicado")
            failed = True
        ids[ident] = path
        if not (root / path).exists():
            print(f"_meta/ids.tsv:{n} {ident} caminho inexistente: {path}")
            failed = True
    return ids, failed


def load_external(root: Path):
    """IDs de tarefa da outra trilha, que vive no outro repositório .

    `_meta/ids_externos.tsv` (colunas: ID, repositório, título) só existe nos pacotes
    de repositório; no acervo único o arquivo não existe.
    """
    tsv = root / "_meta" / "ids_externos.tsv"
    if not tsv.is_file():
        return set()
    out = set()
    for raw in tsv.read_text(encoding="utf-8-sig").splitlines():
        parts = raw.split("\t")
        if parts and SELF_DECLARING_RE.match(parts[0].strip()):
            out.add(parts[0].strip())
    return out


def is_excluded(rel: str) -> bool:
    return any(rel == d or rel.startswith(d + "/") for d in EXCLUDED_DIRS)


def md_files(root: Path):
    for p in sorted(root.rglob("*.md")):
        rel = p.relative_to(root).as_posix()
        if not is_excluded(rel):
            yield p, rel
    # Arquivos da raiz do repositório (o acervo fica em Arch/) também citam IDs: README.md,
    # AGENTS.md e os documentos de síntese .
    for name in ("README.md", "AGENTS.md", "PRD.md", "Architecture.md"):
        p = root.parent / name
        if p.is_file():
            yield p, "../" + name
    # No acervo único, as fontes por repositório ficam em repos/<backend|frontend>/.
    repos = root.parent / "repos"
    if repos.is_dir():
        for p in sorted(repos.rglob("*.md")):
            yield p, "../" + p.relative_to(root.parent).as_posix()


def active_lines(text: str):
    """Gera (nº linha, conteúdo) fora dos trechos check-ids:off e de blocos de código."""
    active = True
    in_fence = False
    for n, line in enumerate(text.splitlines(), start=1):
        if FENCE_RE.match(line):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        if OFF_MARK in line:
            active = False
            continue
        if ON_MARK in line:
            active = True
            continue
        if active:
            yield n, line


def main(argv):
    if len(argv) != 2:
        print(__doc__.strip().splitlines()[2])
        return 2
    root = Path(argv[1]).resolve()
    if not root.is_dir():
        print(f"ERRO: {root} não é diretório")
        return 2

    registry, failed = load_registry(root)
    if registry is None:
        return 1

    files = [(p, rel, p.read_text(encoding="utf-8-sig")) for p, rel in md_files(root)]

    declared = set()
    for _, _, text in files:
        for _, line in active_lines(text):
            m = HEADING_RE.match(line) or TABLE_MS_RE.match(line)
            if m:
                declared.add(m.group(1))

    external = load_external(root)
    known = set(registry) | declared | external
    todo_count = 0
    for _, rel, text in files:
        for n, line in active_lines(text):
            todo_count += line.count(TODO)
            for m in ID_RE.finditer(line):
                ident = m.group(1)
                if ident not in known:
                    print(f"{rel}:{n} {ident}")
                    failed = True

    print(f"TODO-ID: {todo_count} ocorrência(s)")
    if failed:
        print("FALHA: IDs inválidos ou caminhos ausentes")
        return 1
    ext = f", {len(external)} externos" if external else ""
    print(f"OK: {len(registry)} IDs registrados, {len(declared)} autodeclarados{ext}, {len(files)} arquivos verificados")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
