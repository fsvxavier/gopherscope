#!/usr/bin/env python3
"""
Posta o relatório de code review (report.md) como comentário(s) na PR via `gh`.

Um único comentário com o markdown inteiro; se exceder o limite de tamanho do GitHub
(~65.536 caracteres), divide em partes sequenciais ("parte i/N").

Requer o GitHub CLI (`gh`) autenticado — sem ele, a postagem falha com erro claro
(a skill nunca infere/silencia).

Uso:
    python3 post_comment.py --repo <owner/repo> --pr <N> --body-file report.md \
        [--limit 65000] [--title "Code Review PR #<N>"] [--dry-run]
"""
import argparse
import subprocess
import sys
from pathlib import Path

GITHUB_COMMENT_LIMIT = 65536
DEFAULT_LIMIT = 65000       # margem de segurança
HEADER_RESERVE = 80         # espaço reservado p/ o cabeçalho "parte i/N"


def chunk_text(text: str, size: int) -> list:
    """Quebra o texto em pedaços <= size, preferindo limites de linha.
    Garante que ''.join(chunks) == text."""
    if len(text) <= size:
        return [text]
    chunks, cur = [], ""
    for ln in text.splitlines(keepends=True):
        if len(ln) > size:
            if cur:
                chunks.append(cur)
                cur = ""
            for i in range(0, len(ln), size):
                chunks.append(ln[i:i + size])
            continue
        if len(cur) + len(ln) > size:
            chunks.append(cur)
            cur = ln
        else:
            cur += ln
    if cur:
        chunks.append(cur)
    return chunks


def build_comments(text: str, limit: int, title: str) -> list:
    """Retorna a lista de corpos de comentário prontos para postar."""
    if len(text) <= limit:
        return [text]
    chunks = chunk_text(text, limit - HEADER_RESERVE)
    n = len(chunks)
    return [f"> 🧩 **{title} — parte {i + 1}/{n}**\n\n{c}" for i, c in enumerate(chunks)]


def _post(repo: str, pr: int, body: str) -> None:
    """Posta um comentário via gh. Levanta em falha (gh ausente/não autenticado)."""
    try:
        subprocess.run(
            ["gh", "pr", "comment", str(pr), "--repo", repo, "--body-file", "-"],
            input=body, text=True, check=True,
        )
    except FileNotFoundError:
        raise RuntimeError("`gh` não encontrado no PATH. Instale/auth o GitHub CLI para postar.")
    except subprocess.CalledProcessError as e:
        raise RuntimeError(
            f"Falha ao postar na PR via gh (código {e.returncode}). gh está autenticado?"
        )


def main(argv=None):
    ap = argparse.ArgumentParser(description="Posta o report.md como comentário(s) na PR.")
    ap.add_argument("--repo", required=True, help="owner/repo")
    ap.add_argument("--pr", required=True, type=int)
    ap.add_argument("--body-file", required=True)
    ap.add_argument("--limit", type=int, default=DEFAULT_LIMIT)
    ap.add_argument("--title", default=None)
    ap.add_argument("--dry-run", action="store_true", help="não posta; só mostra o plano")
    args = ap.parse_args(argv)

    if args.limit > GITHUB_COMMENT_LIMIT:
        print(f"AVISO: --limit {args.limit} acima do máximo do GitHub ({GITHUB_COMMENT_LIMIT}).",
              file=sys.stderr)

    text = Path(args.body_file).read_text(encoding="utf-8")
    title = args.title or f"Code Review PR #{args.pr}"
    comments = build_comments(text, args.limit, title)

    for i, body in enumerate(comments, 1):
        if args.dry_run:
            print(f"[dry-run] parte {i}/{len(comments)} — {len(body)} chars")
            continue
        _post(args.repo, args.pr, body)
        print(f"OK: comentário {i}/{len(comments)} postado ({len(body)} chars)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
