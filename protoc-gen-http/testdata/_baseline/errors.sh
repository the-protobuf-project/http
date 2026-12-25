#!/usr/bin/env bash
# Usage: errors.sh BIN [--update]
# Reruns every error case, the strict matrix and the refusals with the plugin BIN,
# and compares the result with what is stored under testdata. Exit 1 on a difference.
# --update rewrites the stored files from the run (use it only for a new baseline).
# Needs protoc, buf and shasum (or sha256sum). INCLUDE overrides the protoc include dir.
set -u

[ $# -ge 1 ] || { echo "usage: errors.sh BIN [--update]" >&2; exit 2; }
BIN=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
UPDATE=0
[ "${2:-}" = "--update" ] && UPDATE=1
HERE=$(cd "$(dirname "$0")" && pwd)
TESTDATA=$(dirname "$HERE")
INC=${INCLUDE:-$(cd "$TESTDATA/../.." && pwd)/.tools/include}
PARAMS=domain=example.com,lang=go

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
GEN=$TMP/gen
mkdir -p "$GEN/_errors" "$TMP/bin"
ln -s "$BIN" "$TMP/bin/protoc-gen-http"

sha_list() { # dir: "hash  path" for every file, sorted; "(none)" when empty
	local dir=$1 f n=0
	[ -d "$dir" ] || { echo "(none)"; return; }
	while IFS= read -r -d '' f; do
		if command -v shasum >/dev/null 2>&1; then (cd "$dir" && shasum -a 256 "$f"); else (cd "$dir" && sha256sum "$f"); fi
		n=1
	done < <(cd "$dir" && find . -type f -print0 | LC_ALL=C sort -z)
	[ "$n" = 1 ] || echo "(none)"
}

run_protoc() { # casedir params outdir: merged output, then "protoc exit=N"
	local dir=$1 params=$2 out=$3 f rc files=()
	mkdir -p "$out"
	while IFS= read -r f; do files+=("$f"); done < <(cd "$dir/proto" && find . -name '*.proto' | sed 's|^\./||' | LC_ALL=C sort)
	(cd "$dir" && protoc -I proto -I "$INC" --plugin=protoc-gen-http="$BIN" --http_opt="$params" --http_out="$out" "${files[@]}" 2>&1)
	rc=$?
	echo "protoc exit=$rc"
}

# 1. _errors/NAME/error
# A case with a file NEW is the new plugin's own (http.yaml, streaming input): the old
# plugin has no answer for it. refused/ keeps the cases the new plugin no longer refuses.
for d in "$TESTDATA"/_errors/*/ "$HERE"/refused/*/; do
	[ -f "$d/NEW" ] && continue
	n=$(basename "$d")
	mkdir -p "$GEN/_errors/$n"
	run_protoc "${d%/}" "$(head -n1 "$d/params")" "$TMP/out" >"$GEN/_errors/$n/error"
done

# 2. strict.txt
{
	echo "# strict matrix on _baseline/strict/proto: GET /v1/{name}/x is shadowed by GET /v1/y/{id}"
	echo "# the parameters are one --http_opt value; protoc splits it at commas"
	for s in "" "strict=true" "strict=route:error" "strict=route:warn" "strict=aip:error" "strict=banana" "strict=route:error,aip:warn"; do
		echo
		echo "## http_opt=$PARAMS${s:+,$s}"
		rm -rf "$TMP/out"
		run_protoc "$HERE/strict" "$PARAMS${s:+,$s}" "$TMP/out" | sed 's/^/| /'
		echo "outputs:"
		sha_list "$TMP/out" | sed 's/^/  /'
	done
} >"$GEN/strict.txt"

# 3. refusals.txt
{
	echo "# inputs the old plugin cannot run, under protoc (and buf for the optional one)"
	for n in edition2023 edition2024 proto3-optional; do
		echo
		echo "## $n: protoc -I proto --plugin=protoc-gen-http=BIN --http_opt=$PARAMS --http_out=OUT t/v1/t.proto"
		rm -rf "$TMP/out"
		run_protoc "$HERE/refusals/$n" "$PARAMS" "$TMP/out" | sed 's/^/| /'
		echo "outputs:"
		sha_list "$TMP/out" | sed 's/^/  /'
	done
	echo
	echo "## proto3-optional: buf generate --output OUT (buf.gen.yaml: local protoc-gen-http, opt domain and lang=go)"
	(
		cd "$HERE/refusals/proto3-optional" || exit 1
		NO_COLOR=1 PATH="$TMP/bin:$PATH" buf generate --output "$TMP/bufout" 2>&1
		echo "buf exit=$?"
	) | sed 's/^/| /'
	mkdir -p "$TMP/bufout"
	echo "outputs:"
	sha_list "$TMP/bufout" | sed 's/^/  /'
	echo
	cat "$HERE/refusals/NOTES.txt"
} >"$GEN/refusals.txt"

# Compare or update.
status=0
cmp_file() { # generated stored
	if [ "$UPDATE" = 1 ]; then cp "$1" "$2"; return; fi
	if ! diff -u "$2" "$1"; then echo "DIFFERS: $2" >&2; status=1; fi
}
for d in "$GEN"/_errors/*/; do
	n=$(basename "$d")
	if [ -d "$HERE/refused/$n" ]; then cmp_file "$d/error" "$HERE/refused/$n/error"; else cmp_file "$d/error" "$TESTDATA/_errors/$n/error"; fi
done
cmp_file "$GEN/strict.txt" "$HERE/strict.txt"
cmp_file "$GEN/refusals.txt" "$HERE/refusals.txt"
if [ "$status" = 0 ]; then echo "ok"; else exit 1; fi
