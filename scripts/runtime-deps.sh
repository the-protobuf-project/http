#!/usr/bin/env bash
# runtime-deps.sh
#
# Checks that the two runtimes do not depend on the generator side. Exits 1,
# naming the offender, if one does; 0 if both are clean; 2 for a wrong call.
# The runtimes live in runtime-go and runtime-rs; what is checked is the
# released version this repository uses.
#
#   runtime-go/transcode  "go mod graph" and "go list -deps" of the module, seen
#                         from examples/music-go (GOWORK=off), must not hold
#                         kiln, protokit or anything of this repository.
#   tpp-transcode         "cargo tree" of it and of transcode-build must hold no
#                         crate named kiln*, protokit* or protoc-gen-*.
#
# It never writes Cargo.lock, because of --locked.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/.." && pwd)
[ $# -eq 0 ] || { echo "usage: $0" >&2; exit 2; }
for t in go cargo; do
	command -v "$t" >/dev/null || { echo "MISSING tool: $t" >&2; exit 1; }
done

status=0
fail() { status=1; echo "FAIL $1"; }
indent() { while IFS= read -r l; do echo "    $l"; done; }

# Go module paths and prefixes that a runtime must not use.
go_banned='github.com/the-protobuf-project/(kiln|protokit|http|transcode)'
go_runtime=github.com/the-protobuf-project/runtime-go/transcode

# go_check LABEL: stdin is a list of module or package paths, one per line.
go_check() {
	local hit
	hit=$(grep -E "^$go_banned(/|$| )" || true)
	[ -z "$hit" ] || while IFS= read -r l; do fail "runtime-go/transcode: $1 holds ${l%% *}"; done <<<"$hit"
}

cd "$root/examples/music-go"
export GOWORK=off
if graph=$(go mod graph 2>&1); then
	go_check "go mod graph" < <(awk -v m="$go_runtime@" 'index($1, m) == 1 { sub(/@.*/, "", $2); print $2 }' <<<"$graph")
else
	fail "runtime-go: go mod graph failed:"; indent <<<"$graph"
fi
if deps=$(go list -deps "$go_runtime/..." 2>&1); then
	go_check "go list -deps" <<<"$deps"
else
	fail "runtime-go: go list -deps failed:"; indent <<<"$deps"
fi

# Rust: names of every crate below each package. tpp-transcode has the features
# this workspace turns on: cargo selects features only of its members.
for pkg in tpp-transcode transcode-build; do
	if tree=$(cd "$root" && cargo tree -p "$pkg" --locked --prefix none -e normal,build,dev 2>&1); then
		hit=$(awk '{ print $1 }' <<<"$tree" | grep -E '^(kiln|protokit|protoc-gen-transcode|protoc-gen-http)' | sort -u || true)
		for c in $hit; do fail "rust: $pkg depends on crate $c"; done
	else
		fail "rust: cargo tree -p $pkg failed:"; indent <<<"$tree"
	fi
done

[ "$status" != 0 ] || echo "ok      runtimes do not depend on kiln, protokit or the plugin"
exit $status
