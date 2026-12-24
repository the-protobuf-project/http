# Developing

protoc-gen-http is a kiln plugin written in Go 1.27 on
`github.com/the-protobuf-project/kiln/abi/go`. The program is
[`protoc-gen-http/httpcmd`](../protoc-gen-http/httpcmd); both
[`protoc-gen-http/`](../protoc-gen-http) and
[`plugin/cmd/protoc-gen-http/`](../plugin/cmd/protoc-gen-http) hold a small
`main` that calls it, so `go install` works at either path. The plugin needs
kiln when it runs and the tests run it, so install kiln first
(`brew install --cask the-protobuf-project/tap/kiln`) at the version below.

The runtimes [`transcode-go`](../transcode-go) and
[`transcode-rs`](../transcode-rs) are not part of the plugin and depend on
neither kiln nor the plugin; `just runtime-deps` checks that.

## Layout

| Path | What |
| --- | --- |
| `protoc-gen-http/` | The plugin (root Go module `github.com/the-protobuf-project/http`); see [plugin/README.md](../plugin/README.md) for its packages |
| `protoc-gen-http/testdata/` | The golden cases and `_baseline/` |
| `plugin/cmd/protoc-gen-http/` | The old install path |
| `transcode-go/`, `transcode-rs/` | The runtimes (Go module of their own; Cargo workspace members) |
| `examples/` | The music example in Go and Rust, with the generated code committed |
| `e2e/` | A Bazel module of its own that depends on `tpp_http` as a user would |
| `scripts/` | The checks below |
| `.github/` | Workflows and the composite action `setup-kiln` |

## The pinned kiln

One kiln version is used everywhere (0.4.2 today):

| Where | What |
| --- | --- |
| [`.github/actions/setup-kiln/action.yaml`](../.github/actions/setup-kiln/action.yaml) | `KILN_VERSION` and the sha256 of each platform's archive, from the release's `SHA256SUMS` |
| [`go.mod`](../go.mod) | `github.com/the-protobuf-project/kiln/abi/go` |
| [`MODULE.bazel`](../MODULE.bazel) | `bazel_dep(name = "tpp_kiln.abi")`, and `KILN_VERSION` with `KILN_SHA256` for the kiln binary the Bazel tests and `http_compile` run |
| [`e2e/MODULE.bazel`](../e2e/MODULE.bazel) | the same `tpp_kiln.abi` version |

To move it, change all four in one commit: `go get
github.com/the-protobuf-project/kiln/abi/go@vX.Y.Z`, then the version and the
checksums of the action and of `MODULE.bazel`, then the `tpp_kiln.abi` entries,
and run the tests below. The plugin runs the kiln it finds through `KILN`, then
`PATH`; to try another one, set `KILN`.

**Before releasing.** `MODULE.bazel` and `e2e/MODULE.bazel` each hold a
TEMPORARY `archive_override` for `tpp_kiln.abi` until
bazelbuild/bazel-central-registry#12593 merges; remove both then. Until then the
BCR presubmit ([`.bcr/presubmit.yml`](../.bcr/presubmit.yml)) cannot pass.

## Tests

Run `just` to list the recipes (see the [`Justfile`](../Justfile)). The ones for the
plugin:

| Command | What it runs |
| --- | --- |
| `go test -race ./...` (`just test-plugin`) | the plugin's tests, in the root module; they run kiln |
| `kiln plugin test protoc-gen-http` (`just plugin-test`) | the golden cases, run by kiln |
| `just lint-go` | gofmt and `go vet` of every Go module |
| `just test-go`, `just test-example-go`, `just test` | the Go runtime, the Go example, the Rust workspace |
| `just gen` and `just check-gen` | regenerate the examples; fail when the committed output is stale |
| `just conformance` | the Rust and Go runtimes answer the same questions alike |
| `just ci` | what CI runs |

`kiln plugin test DIR` builds the plugin in `DIR`, runs it through kiln on each
case of `DIR/testdata`, and fails when the output differs from `golden/`, when
two runs differ, or when the output under protoc, where the plugin runs kiln
itself, differs from the output under kiln. `kiln plugin test --update`
rewrites the goldens; do not use it to make a failing test pass (see below).

## The baseline

[`protoc-gen-http/testdata`](../protoc-gen-http/testdata) holds the cases. A
case is `NAME/proto` (every `.proto` in it is generated), `NAME/params` (one
line, the whole parameter string), `NAME/golden` (the expected tree) and
optionally `NAME/imports` (protos that can be imported but are not generated).
Each case is a `NAME_rust` and a `NAME_go`; the Go one's `proto` is a symlink to
the Rust one's. Names that start with `_` are not cases: `_baseline` records the
baseline, `_errors` holds the refusals.

The goldens are what the previous plugin (built on protokit, v0.2.2) wrote, below
the file header; the output must stay the same below the header. The files of
[`_baseline`](../protoc-gen-http/testdata/_baseline):

| File | What |
| --- | --- |
| [`PROVENANCE`](../protoc-gen-http/testdata/_baseline/PROVENANCE) | how the baseline was captured: the old binary, the tools, each case |
| [`ACCEPTED`](../protoc-gen-http/testdata/_baseline/ACCEPTED) | every difference against the old output that was looked at and accepted, with the reason |
| [`EDITIONS`](../protoc-gen-http/testdata/_baseline/EDITIONS) | the edition cases and the proto2 or proto3 case each one re-spells |
| [`PROOFS`](../protoc-gen-http/testdata/_baseline/PROOFS) | what the old plugin computed against what kiln gives (`classify.txt`, `bindings.txt`, `naming.json`) |

A golden is never edited by hand or regenerated to make a test pass. A difference
that is right goes into `ACCEPTED` first, with its reason.

## Scripts

All are in [`scripts/`](../scripts); each starts with a comment that says what it
needs.

| Script | What it does |
| --- | --- |
| [`diff-baseline.sh`](../scripts/diff-baseline.sh) `PLUGIN [CASE...]` | runs the plugin under protoc on each case and compares what it writes with `golden/`, ignoring only the header comment block (`just baseline`) |
| [`same-output.sh`](../scripts/same-output.sh) `PLUGIN [CASE...]` | runs each case under kiln, protoc and buf and compares the three trees with `diff -r`, header included (`just same-output`) |
| [`check-lines.sh`](../scripts/check-lines.sh) | fails when a hand-written Go, Starlark, shell or workflow file passes 200 lines |
| [`runtime-deps.sh`](../scripts/runtime-deps.sh) | fails when a runtime depends on the generator side (kiln or the plugin) |
| [`set-version.sh`](../scripts/set-version.sh) `X.Y.Z` | stamps the release version into `MODULE.bazel`; `--check` fails unless it is stamped |
| [`conformance.sh`](../scripts/conformance.sh) | the Rust and Go runtimes side by side |

`diff-baseline.sh` with the old binary reports DIFF for exactly the cases that have
a line in `ACCEPTED`, and nothing else. `PROTO_INCLUDE` is a directory with
`google/api` for protoc and buf; kiln has it built in.

## Adding a case

1. Make `testdata/NAME_rust/proto` with the protos, and `params` with one line
   (`domain=music.example.com` and, for Go, `lang=go,package=routes`). Make
   `NAME_go` with a relative symlink `proto -> ../NAME_rust/proto`.
2. Write `golden/` by reading what the plugin should emit, not by copying a run;
   `kiln plugin test --update` writes a first draft that you then read line by
   line.
3. Run `kiln plugin test protoc-gen-http` and `go test ./...`, then
   `just same-output NAME_rust NAME_go`.
4. A case that holds an error goes in `_errors/NAME/`: `proto`, `params` and the
   message the plugin must give, in `error`.

## The 200-line rule

No hand-written Go, Starlark, shell or workflow file passes 200 lines;
`scripts/check-lines.sh` checks it. Generated and golden files, templates, the
runtimes and the examples are exempt. Split a file by purpose and keep its doc
comments.

## Bazel and gazelle

The module is `tpp_http` ([`MODULE.bazel`](../MODULE.bazel)), for Bazel 8.x and
9.x ([`.bazelversion`](../.bazelversion) is 9.4.0; CI also runs 8.x). It offers
the plugin, `http_compile` and the Go runtime. The Rust runtime has no BUILD files yet.

```sh
bazel test //...                       # the plugin's tests, with the pinned kiln
bazel run //:gazelle                   # regenerate the BUILD files after a change of imports
cd e2e && bazel test //...             # a module that depends on tpp_http
```

Every BUILD file is gazelle's except those of `e2e/`; CI runs
`bazel run //:gazelle -- -mode=diff`. The kiln helper packages resolve to
`@tpp_kiln.abi` through the `gazelle:resolve` lines of the root
[`BUILD.bazel`](../BUILD.bazel). Bazel's symlinks (`bazel-*`) are in
`.gitignore`.

## Releasing

1. `scripts/set-version.sh X.Y.Z` stamps `MODULE.bazel`; commit it.
2. Check the list under "Before releasing" above (the `archive_override`), and
   that [the changes from v0.2.2](../README.md#changes-from-v022) are current.
3. Push the tag `vX.Y.Z`. [`release.yaml`](../.github/workflows/release.yaml)
   verifies the tag, builds the plugin for five platforms, attaches the binaries
   and the source archive of the Bazel module to a draft, sends the module to the
   Bazel Central Registry when `BCR_PUBLISH_TOKEN` is set, publishes the release,
   and writes the Homebrew cask.
