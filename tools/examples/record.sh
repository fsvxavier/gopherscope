#!/usr/bin/env bash
# record.sh regrava output/, output-fixed/ e output/commands.txt dos exemplos de examples/ (RFC-0016 §5 R5, ADR-0020 item 4).
# Uso: tools/examples/record.sh [nome]. Sem nome, regrava todos. O binário é construído com -trimpath, em bin/examples/<nome>
# (ignorado pelo git), para que o caminho do arquivo no relatório seja o do módulo e não o da máquina de quem grava.
# Nunca é chamado pelo CI.
set -euo pipefail

cd "$(dirname "$0")/../.."
mkdir -p bin/examples

if [ -n "${1:-}" ]; then
	dirs=("examples/$1")
else
	dirs=(examples/*/)
fi

for d in "${dirs[@]}"; do
	d=${d%/}
	n=$(basename "$d")
	if [ ! -f "$d/go.mod" ]; then
		echo "$d sem go.mod" >&2
		exit 1
	fi
	echo "regravando $n"
	bin="$PWD/bin/examples/$n"
	(cd "$d" && go build -trimpath -o "$bin" .)
	# The binaries run inside their folder: analyze-offline reads input/ from its working directory.
	if [ "$n" = analyze-offline ]; then
		(cd "$d" && "$bin" -collect input)
	fi
	(cd "$d" && "$bin" -record output)
	# The examples with a corrected version take -fixed (RFC-0016 §4.1): the problem-* and the servers with a planted route.
	if grep -q 'flag.Bool("fixed"' "$d/main.go"; then
		(cd "$d" && "$bin" -fixed -record output-fixed)
	fi
	(cd "$d" && GS_EXAMPLE_RECORD=1 go test -count=1 -timeout 30s -run '^TestReadmeCommands$' .)
done
