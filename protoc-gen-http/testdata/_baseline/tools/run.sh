#!/usr/bin/env bash
# Usage: run.sh [OUTDIR]
# Builds the tools (GOWORK=off), runs the old plugin's IR (protoc-gen-olddump) and
# kiln 0.4.2 on every case, and writes classify.txt, bindings.txt and naming.json
# into OUTDIR (default: _baseline, the parent of this directory). Needs protoc,
# go and the tools of the worktree's .tools. WORK, KILN and INCLUDE override paths.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
BASE=$(dirname "$HERE")
TESTDATA=$(dirname "$BASE")
ROOT=$(cd "$TESTDATA/../.." && pwd)
OUT=${1:-$BASE}
INC=${INCLUDE:-$ROOT/.tools/include}
KILN=${KILN:-$ROOT/.tools/kiln/kiln}
WORK=${WORK:-$ROOT/.tools/work-wp5}
export GOWORK=off KILN_LINT_CACHE=off

mkdir -p "$WORK/bin" "$OUT"
rm -rf "$WORK/cases"
(cd "$HERE" && go build -o "$WORK/bin/protoc-gen-olddump" ./cmd/protoc-gen-olddump \
	&& go build -o "$WORK/bin/compare" ./cmd/compare \
	&& go build -o "$WORK/bin/goldencheck" ./cmd/goldencheck && go vet ./...)

# internal/words is a copy of four functions of the old plugin: check it is verbatim
ORIG=$ROOT/.tools/orig/plugin/target/table/ident.go
if [ -f "$ORIG" ]; then
	for fn in MatchWords CaptureWords SpanWords isVersion; do
		cmp -s <(sed -n "/^func $fn(/,/^}/p" "$ORIG") <(sed -n "/^func $fn(/,/^}/p" "$HERE/internal/words/words.go") \
			|| { echo "internal/words: $fn differs from $ORIG" >&2; exit 1; }
	done
	echo "internal/words: 4 functions identical to the old plugin's"
else
	echo "internal/words: $ORIG absent, copy not checked" >&2
fi

: >"$WORK/rc.txt"
dirs=("$BASE/strict")
for d in "$TESTDATA"/*_rust; do dirs+=("$d"); done
for d in "${dirs[@]}"; do
	name=$(basename "$d"); name=${name%_rust}
	out="$WORK/cases/$name"
	mkdir -p "$out"
	files=$(cd "$d/proto" && find -L . -name '*.proto' | sed 's|^\./||' | LC_ALL=C sort)
	pfiles=(); kfiles=()
	while IFS= read -r f; do [ -n "$f" ] && { pfiles+=("$f"); kfiles+=("proto/$f"); }; done <<<"$files"
	inc=(-I proto); kinc=(-I proto)
	[ -d "$d/imports" ] && { inc+=(-I imports); kinc+=(-I imports); }
	# old side: protoc runs the plugin, which writes old.json
	(cd "$d" && protoc "${inc[@]}" -I "$INC" --plugin=protoc-gen-olddump="$WORK/bin/protoc-gen-olddump" \
		--olddump_out="$out" "${pfiles[@]}")
	# kiln side: ir-json and facts of the same files
	krc=0
	(cd "$d" && "$KILN" --emit=ir-json="$out/ir.json" --emit=facts="$out/facts.json" "${kinc[@]}" \
		"${kfiles[@]}") >"$out/kiln.out" 2>&1 || krc=$?
	echo "$name kiln_exit=$krc" >>"$WORK/rc.txt"
done
"$WORK/bin/compare" -work "$WORK/cases" -out "$OUT"
# the dumped naming strings rebuild the identifiers found in the goldens
"$WORK/bin/goldencheck" -work "$WORK/cases" -testdata "$TESTDATA"
