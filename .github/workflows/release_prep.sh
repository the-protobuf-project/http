#!/usr/bin/env bash
# Run by bazel-contrib's release_ruleset workflow (release.yaml) at the release
# tag, from the repository root, after the Bazel tests pass. release_ruleset
# runs this exact path, so it stays a shell script.
#
# Writes the source archive of the Bazel module tpp_transcode,
# tpp_transcode-<version>.tar.gz, which that workflow attests
# (tpp_transcode-<version>.tar.gz.intoto.jsonl) and attaches to the release, and
# prints the release notes on stdout.
#
# Usage: .github/workflows/release_prep.sh v0.9.0

set -euo pipefail

TAG="$1"
VERSION="${TAG#v}"
if [[ "$TAG" != v* || ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "release tag must look like v1.2.3, got '$TAG'" >&2
  exit 1
fi
REPO="${GITHUB_REPOSITORY:-the-protobuf-project/transcode}"
PREFIX="tpp_transcode-$VERSION"
ARCHIVE="$PREFIX.tar.gz"

# The BCR rejects an archive whose MODULE.bazel names another version.
# (The verify job runs scripts/set-version.sh --check too.)
if ! grep -q "^    version = \"$VERSION\",$" MODULE.bazel; then
  echo "MODULE.bazel does not name version $VERSION; run scripts/set-version.sh first" >&2
  exit 1
fi

# What the module needs, as it is at the tag, and nothing else: go.mod and
# go.sum (go_deps reads them), the plugin and e2e. Not the examples. git archive leaves out what is not committed.
git archive --format=tar --prefix="$PREFIX/" HEAD -- \
  MODULE.bazel BUILD.bazel .bazelignore .bazelrc .bazelversion \
  go.mod go.sum LICENSE NOTICE protoc-gen-transcode e2e \
  | gzip -n > "$ARCHIVE"
sha256sum "$ARCHIVE" > "$ARCHIVE.sha256"

cat <<EOF
## transcode $TAG

\`protoc-gen-transcode\` is a kiln plugin that turns \`google.api.http\` rules into
REST and WebSocket route tables for Go and Rust. The runtimes those tables call are
[runtime-go/transcode](https://github.com/the-protobuf-project/runtime-go/tree/main/transcode)
and [runtime-rs/transcode](https://github.com/the-protobuf-project/runtime-rs/tree/main/transcode). Under protoc and buf the plugin runs kiln, so kiln
must be installed or \`KILN\` must name it.

### Install

Homebrew:

\`\`\`sh
brew install the-protobuf-project/tap/protoc-gen-transcode
\`\`\`

Go:

\`\`\`sh
go install github.com/the-protobuf-project/transcode/protoc-gen-transcode@$TAG
\`\`\`

Or download a binary for your platform below and check it against \`SHA256SUMS\`.

### Bazel

\`tpp_transcode\` on the Bazel Central Registry:

\`\`\`starlark
bazel_dep(name = "tpp_transcode", version = "$VERSION")
\`\`\`

| Target | What it is |
| - | - |
| \`@tpp_transcode//protoc-gen-transcode\` | the plugin |
| \`@tpp_transcode//protoc-gen-transcode/bazel:kiln\` | the kiln the plugin runs |
| \`@tpp_transcode//protoc-gen-transcode/bazel:defs.bzl\` | \`http_compile\` |

The archive carries SLSA build provenance (\`$ARCHIVE.intoto.jsonl\`):

\`\`\`sh
gh attestation verify $ARCHIVE --repo $REPO --signer-repo bazel-contrib/.github
\`\`\`
EOF
