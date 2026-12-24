# protoc-gen-http

The generator. It reads `google.api.http` and the AIP vocabulary once, in Go,
and emits a route table each runtime executes.

Nothing downstream parses a path template or reads a descriptor. That is what
keeps the Rust and Go gateways from disagreeing about what a request means:
neither interprets a template, both execute the same compiled table.

This directory holds only the old install path (see below). The generator
itself is [`protoc-gen-http/`](../protoc-gen-http), a package of the root Go
module `github.com/the-protobuf-project/http`.

## It is a kiln plugin

protoc-gen-http is built on
[`github.com/the-protobuf-project/kiln/abi/go`](https://github.com/the-protobuf-project/kiln)
and needs **kiln 0.4.2 or newer installed when it runs**, under kiln, under
protoc and under buf alike: it asks kiln for the API graph and the facts of the
files it generates. It finds kiln through the `KILN` environment variable, then
`PATH`.

```sh
brew install --cask the-protobuf-project/tap/kiln
```

Without kiln, protoc reports (quoted from a run with an empty `PATH` and no
`KILN`):

```text
--http_out: this plugin reads the API graph and facts from kiln, which is not installed: install it ("brew install --cask the-protobuf-project/tap/kiln", or see https://github.com/the-protobuf-project/kiln), or set KILN to its path
```

## Install

Both paths build the same plugin:

```sh
go install github.com/the-protobuf-project/http/protoc-gen-http@latest
go install github.com/the-protobuf-project/http/plugin/cmd/protoc-gen-http@latest   # the old path
```

A release also carries prebuilt binaries and a Homebrew cask
(`brew install --cask the-protobuf-project/tap/protoc-gen-http`).

## Use

Under kiln:

```sh
kiln -I proto --emit=http=src/generated -C http.domain=music.example.com -C http.lang=rust proto
```

Under buf:

```yaml
# buf.gen.yaml
version: v2
plugins:
  - local: protoc-gen-http
    out: src/generated
    opt:
      - domain=music.example.com   # required: the AIP-193 error domain
      - lang=rust
```

## Parameters

| Parameter | |
| --- | --- |
| `domain` | Required, no default. The AIP-193 error domain stamped into every error response; the protos declare no such thing, so it cannot be derived. |
| `lang` | `rust` (default) or `go`. Anything else is an error. |
| `dir` | A subdirectory of the output for the generated files. |
| `package` | The Go package name of `lang=go`; empty means `routes`. |
| `strict` | Accepted and without effect, as before. |

`paths`, `module`, `annotate_code` and `M<file>=<package>` are protoc-gen-go's
parameters: they are accepted and ignored. Any other parameter is refused
(`no such flag -NAME`). The source is
[`protoc-gen-http/httpcmd/params.go`](../protoc-gen-http/httpcmd/params.go).

## What it guarantees

**An ambiguous route table fails the build.** Two bindings that overlap without
one dominating are a generation error naming both and an example path that
matches each. grpc-gateway resolves such a pair by registration order, at
request time, with no report either way.

**The emitted table is sorted most-specific-first**, so a runtime scans linearly
and takes the first match.

**Output is deterministic.** Generated code is committed, so a build that
reordered it would produce a diff on every run and make a real change impossible
to spot.

## Targets

| Language | Status |
| --- | --- |
| `rust` | built: emits the `transcode` route table |
| `go` | built: emits the route table of `transcode-go` |
| `python`, `openapi` | not built |

Editions 2023 and 2024, proto2 and proto3 (with `optional`) are supported.

## Layout

| Path | What |
| --- | --- |
| [`protoc-gen-http/`](../protoc-gen-http) | The plugin: `main.go`, and `httpcmd/` (parameters, the request, the version) |
| [`protoc-gen-http/internal/`](../protoc-gen-http/internal) | `graph` reads kiln's graph and facts, `build` and `model` make the one model both renderers read, `bind` and `httprule` check the rules, `table` holds what is the same in every language, `golang` and `rust` render |
| [`protoc-gen-http/testdata/`](../protoc-gen-http/testdata) | The golden cases and the recorded baseline |
| [`plugin/cmd/protoc-gen-http/`](cmd/protoc-gen-http) | A `main` that calls the same code, so the old `go install` path keeps working |

See [docs/developing.md](../docs/developing.md) to build, test and release it.
