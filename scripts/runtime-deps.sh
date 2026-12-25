#!/usr/bin/env bash
# runtime-deps.sh
#
# Checks that the two runtimes do not depend on the generator side. Exits 1,
# naming the offender, if one does; 0 if both are clean; 2 for a wrong call.
#
#   transcode-go  its go.mod requires and "go list -deps ./..." (GOWORK=off) must
#                 not hold the kiln module, protokit, protoc-gen-transcode or plugin.
#   transcode-rs  "cargo tree" of the packages transcode and transcode-build must
#                 hold no crate named kiln*, protokit* or protoc-gen-transcode.
#
# Read-only on the runtimes (cargo may download crates into its own cache; it
# never writes Cargo.lock, because of --locked). protoc-gen-transcode/runtimes_test.go makes the same
# check with the standard library alone.
#
# Environment:
#   ROOT   the repository to check (default: the one this script is in); a
#          scratch copy with a planted dependency shows the check can fail
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=${ROOT:-$here/..}
[ $# -eq 0 ] || { echo "usage: [ROOT=DIR] $0" >&2; exit 2; }
[ -d "$root/transcode-go" ] && [ -d "$root/transcode-rs" ] || { echo "$0: $root has no transcode-go and transcode-rs" >&2; exit 2; }
root=$(cd "$root" && pwd)
for t in go cargo; do
	command -v "$t" >/dev/null || { echo "MISSING tool: $t" >&2; exit 1; }
done

status=0
fail() { status=1; echo "FAIL $1"; }
indent() { while IFS= read -r l; do echo "    $l"; done; }

# Go module paths and prefixes that a runtime must not use.
go_banned='github.com/the-protobuf-project/(kiln|protokit|http|transcode/protoc-gen-transcode)'

# go_check LABEL: stdin is a list of module or package paths, one per line.
go_check() {
	local hit
	hit=$(grep -E "^$go_banned(/|$| )" || true)
	[ -z "$hit" ] || while IFS= read -r l; do fail "transcode-go $1 holds ${l%% *}"; done <<<"$hit"
}

# go.mod requires: single-line and block form, "// indirect" included.
go_check "go.mod" < <(awk '
	/^require[ \t]*\(/ { inblock = 1; next }
	inblock && /^\)/ { inblock = 0; next }
	inblock { print $1 }
	/^require[ \t]+[^(]/ { print $2 }
' "$root/transcode-go/go.mod")

if deps=$(cd "$root/transcode-go" && GOWORK=off go list -deps ./... 2>&1); then
	go_check "go list -deps" <<<"$deps"
else
	fail "transcode-go: go list -deps failed:"; indent <<<"$deps"
fi

# Rust: names of every crate below each package, all targets and features.
for pkg in transcode transcode-build; do
	if tree=$(cd "$root" && cargo tree -p "$pkg" --locked --prefix none -e normal,build,dev --all-features 2>&1); then
		hit=$(awk '{ print $1 }' <<<"$tree" | grep -E '^(kiln|protokit|protoc-gen-transcode|protoc-gen-http)' | sort -u || true)
		for c in $hit; do fail "transcode-rs: $pkg depends on crate $c"; done
	else
		fail "transcode-rs: cargo tree -p $pkg failed:"; indent <<<"$tree"
	fi
done

[ "$status" != 0 ] || echo "ok      runtimes do not depend on kiln, protokit or the plugin"
exit $status
