#!/usr/bin/env bash
# checktree.sh confere a árvore de pacotes do módulo raiz contra a lista de
# RFC-0001 §3.1 e PRJ-05 §3: caminho do módulo, diretiva go e pacotes.
# Sai com 0 e imprime "ok" quando a árvore confere; sai com 1 e lista o que falta ou sobra.
set -euo pipefail

cd "$(dirname "$0")/.."

# Pacotes esperados, sem o prefixo do módulo; "." é a raiz.
expected=$(cat <<'EOF'
.
analysis
analysis/analysistest
collector
detector
detector/conc
detector/cpu
detector/ioint
detector/mem
detector/rt
httpapi
internal/archtest
internal/testprog
render/csv
render/docx
render/html
report
tracex
EOF
)

want_module="github.com/fsvxavier/gopherscope"
want_go="go 1.26.0"

module=$(go list -m)
go_line=$(grep '^go ' go.mod || true)

falhas=0
if [ "$module" != "$want_module" ]; then
	echo "caminho do módulo: esperado '$want_module', obtido '$module'"
	falhas=1
fi
if [ "$go_line" != "$want_go" ]; then
	echo "diretiva go: esperada '$want_go', obtida '${go_line:-ausente}'"
	falhas=1
fi

actual=$(go list ./... | while IFS= read -r pkg; do
	rel=${pkg#"$module"}
	rel=${rel#/}
	echo "${rel:-.}"
done | LC_ALL=C sort)

expected_sorted=$(printf '%s\n' "$expected" | LC_ALL=C sort)

falta=$(comm -23 <(printf '%s\n' "$expected_sorted") <(printf '%s\n' "$actual"))
# Pacotes de apoio (tools/, internal/, pkg/) nascem em tarefas próprias e não contam como sobra.
sobra=$(comm -13 <(printf '%s\n' "$expected_sorted") <(printf '%s\n' "$actual") | grep -Ev '^(tools|internal|pkg)/' || true)

if [ -n "$falta" ]; then
	echo "pacotes faltando:"
	printf '  %s\n' $falta
	falhas=1
fi
if [ -n "$sobra" ]; then
	echo "pacotes sobrando:"
	printf '  %s\n' $sobra
	falhas=1
fi

if [ "$falhas" -ne 0 ]; then
	exit 1
fi
echo "ok"
