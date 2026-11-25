#!/usr/bin/env bash
# check.sh confere que todo .go fora de testdata/ começa por um comentário de cabeçalho,
# seguido de linha em branco e só então da cláusula package (PRJ-08 §7, AGENTS.md §7).
# Sai com 0 e imprime "ok" quando todos conferem; sai com 1 e lista os que não conferem.
# O comentário de cada exportado é conferido pelo golangci-lint (regra exported do revive).
set -euo pipefail

cd "$(dirname "$0")/../.."

falhas=0
while IFS= read -r arq; do
	motivo=$(awk '
		function falha(msg) { print msg; erro = 1; exit 1 }
		NR == 1 && $0 !~ /^\/\// { falha("falta o comentário de cabeçalho na linha 1") }
		blank == 0 && NR > 1 && $0 == "" { blank = NR; next }
		blank == 0 && NR > 1 && $0 !~ /^\/\// { falha("o cabeçalho é interrompido na linha " NR " sem linha em branco") }
		/^package / {
			if (blank == 0) { falha("falta linha em branco entre o cabeçalho e package") }
			found = 1; exit
		}
		END { if (!erro && !found) { print "falta a cláusula package"; exit 1 } }
	' "$arq") || {
		echo "$arq: $motivo"
		falhas=1
	}
done < <(find . -name '*.go' -not -path './.git/*' -not -path '*/testdata/*' | LC_ALL=C sort)

if [ "$falhas" -ne 0 ]; then
	exit 1
fi
echo "ok"
