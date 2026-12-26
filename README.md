# transcode

An AIP-native HTTP/JSON surface for gRPC services, generated from
`google.api.http` annotations. One generator, several runtimes, and an OpenAPI
document that cannot drift from the routes it describes.

It is not a port of [grpc-gateway](https://github.com/grpc-ecosystem/grpc-gateway).
Where that project and the [AIP](https://google.aip.dev/) corpus disagree, this
follows AIP — most visibly in the error envelope, in payload validation, and in
never reporting a failed RPC as a `200`.

**Status: in development.** The Rust and Go runtimes and both codegen targets
work end to end, against the same route table generated from the same protos.
The OpenAPI target is not built yet, and the Python runtime is deferred.
`protoc-gen-transcode` is a [kiln](https://github.com/the-protobuf-project/kiln)
plugin and needs kiln 0.4.2 or newer installed when it runs.

<p align="center">
  <img src="docs/assets/pipeline.svg" alt="Annotated protos go through kiln into protoc-gen-transcode, and each runtime serves the routes it writes as REST and WebSocket." width="900">
</p>

## Contents

- [Why not grpc-gateway](#why-not-grpc-gateway)
- [Install](#install)
- [Quick start](#quick-start)
- [Changes from v0.2.2](#changes-from-v022)
- [Repository layout](#repository-layout)
- [Building from a clean checkout](#building-from-a-clean-checkout)
- [Architecture](#architecture)
- [The protocol](#the-protocol)
- [Divergences from grpc-gateway](#divergences-from-grpc-gateway)
- [Testing](#testing)
- [CI and releases](#ci-and-releases)
- [Non-goals](#non-goals)

## Why not grpc-gateway

grpc-gateway is the reference implementation of transcoding, and this is not a
port of it. Three defects motivated starting over, all verifiable in its own
source:

**Failed RPCs are reported as successes.** `runtime/handler.go:229`,
`handleForwardResponseStreamError`, sets a status only `if !wroteHeader`. Once
one message has been written the header is committed, so a stream that fails
midway emits `{"error":{…}}` as another chunk of a `200` and closes the body
cleanly. A client watching status codes cannot distinguish it from success.
`runtime/handler.go:86` wraps every streamed message in `{"result": …}`, so the
body shape does not change either.

**The error body is not AIP-193.** `runtime/errors.go:105`,
`DefaultHTTPErrorHandler`, marshals `s.Proto()` directly, producing
`{"code": 3, "message": "…"}`. That `code` is the gRPC code, not the HTTP
status. AIP-193 specifies `{"error": {"code": 400, "status": "INVALID_ARGUMENT",
…}}`. Even when the HTTP status is right, the body reports a number that is not
an HTTP status.

**Routing errors do not survive.** `runtime/errors.go:196` maps `405 Method Not
Allowed` through `codes.Unimplemented` and back out as `501`.

Add to that: no payload validation of any kind, unknown query parameters
silently discarded, and an OpenAPI generator that documents only `200` and a
`default`. Each is individually fixable with a hook; together they describe a
gateway built for gRPC compatibility rather than for API correctness.

What this project takes from it is real and substantial: the path-template
opcode design, the metadata-matcher model, the field-path query binding idea,
and a decade of edge cases found the hard way.

## Install

This repository is private, so every way in needs access to it on GitHub:

```sh
# A prebuilt binary (linux / darwin / windows)
gh release download -R the-protobuf-project/transcode -p '*darwin-arm64*'

# Or build it with Go
export GOPRIVATE='github.com/the-protobuf-project/*'
go install github.com/the-protobuf-project/transcode/protoc-gen-transcode@latest
```

`protoc-gen-transcode` is a kiln plugin. It reads the API graph and the facts from
kiln, so **kiln 0.4.2 or newer must be installed when it runs**, under kiln,
under protoc and under buf:

```sh
brew install --cask the-protobuf-project/tap/kiln
```

kiln is found through `KILN`, then `PATH`. Without it protoc says:

```text
--transcode_out: this plugin reads the API graph and facts from kiln, which is not installed: install it ("brew install --cask the-protobuf-project/tap/kiln", or see https://github.com/the-protobuf-project/kiln), or set KILN to its path
```

The parameters (`domain` is required; `lang` is `rust` or `go`) are in
[its README](protoc-gen-transcode/README.md). The runtimes,
[`runtime-go/transcode`](https://github.com/the-protobuf-project/runtime-go/tree/main/transcode) and
[`runtime-rs/transcode`](https://github.com/the-protobuf-project/runtime-rs/tree/main/transcode),
depend on neither kiln nor the plugin.

## Quick start

```sh
just gen              # build the plugin, generate both examples' tables (needs kiln)
just ci               # protos, Rust, Go, the generator, and a staleness check

just run-go           # the Go example on http://127.0.0.1:8080
cargo run -p music-example --features http3 --bin music-server   # the Rust one
```

Both serve the same catalog from [`examples/`](examples), over the same route
table. The Rust example adds two more transports:

| Endpoint | Protocol | TLS |
| --- | --- | --- |
| `http://127.0.0.1:8080` | HTTP/1.1 | none |
| `https://127.0.0.1:8443` | HTTP/1.1 | TLS 1.3 |
| `https://127.0.0.1:8443` | HTTP/3 over QUIC (UDP) | TLS 1.3, always |

There is no plaintext HTTP/3 row and there cannot be: QUIC embeds TLS 1.3 in its
transport handshake.

```sh
curl http://127.0.0.1:8080/v1/artists/miles/tracks/so-what      # multi-segment capture
curl -X POST -d '{}' -H 'Content-Type: application/json' \
     'http://127.0.0.1:8080/v1/artists/miles/tracks/so-what:withdraw'
curl -i  http://127.0.0.1:8080/v1/artists/nobody                # 404 with an AIP-193 body
curl -i 'http://127.0.0.1:8080/v1/artists/nobody/tracks:watch'  # 404, not a 200 with an error chunk
```

## Changes from v0.2.2

v0.3.0 renames the project and moves the generator onto kiln. What a
user sees:

- **New names.** Until v0.2.2 this repository was `the-protobuf-project/http`, its
  plugin `protoc-gen-http` and its Bazel module `tpp_http`. To move:

  | Was | Is |
  | --- | --- |
  | `protoc-gen-http`, in `buf.gen.yaml` too | `protoc-gen-transcode` |
  | `--http_out`, `--http_opt` | `--transcode_out`, `--transcode_opt` |
  | `github.com/the-protobuf-project/http/transcode-go` | `github.com/the-protobuf-project/runtime-go/transcode` |
  | the crate `transcode` of this repository | `transcode = { git = "https://github.com/the-protobuf-project/runtime-rs", tag = "transcode/v0.1.0", package = "tpp-transcode" }` |
  | `go install …/http/plugin/cmd/protoc-gen-http` | `go install github.com/the-protobuf-project/transcode/protoc-gen-transcode` |

  The runtimes moved to the repositories of the other runtimes. Rust code still
  says `transcode::`. Regenerate after moving: the generated files import the
  runtime by its new path. `http.yaml` and the generated `http` and `websocket`
  files keep their names.

- **kiln is required** where the plugin runs (0.4.2 or newer), also under protoc
  and buf; see [Install](#install). The plugin is the package
  `./protoc-gen-transcode` of the root Go module.
- **Editions 2023 and 2024 and proto3 `optional`** are supported. v0.2.2 was
  refused by protoc for them.
- **Method class and `mutating` come from kiln's facts** (`aip.method_class`,
  `aip.read_only`), not from a guess at the method name. In the baseline cases
  16 methods that the old plugin classed by their name prefix (`Get`, `List`,
  `Create`, `BatchGet` and so on) are now `Custom` where kiln's facts say so,
  and `mutating` changes for 3. The Rust and Go tables change in those lines
  and nowhere else; the list, line by line, is
  [`ACCEPTED`](protoc-gen-transcode/testdata/_baseline/ACCEPTED).
- **Parameters are the same**: `domain` (required), `lang` (default `rust`),
  `dir`, `package`; `strict` is accepted and has no effect, as before.
  `go_package` is no longer needed, and `paths`, `module`, `annotate_code`
  and `M...` are accepted and ignored.
- **Not reported any more**: the `[aip]` stderr line for a malformed resource
  pattern, and a nested `additional_bindings`, because kiln's graph does not
  carry them. `ACCEPTED` has the reasons.
- **Bazel**: the module `tpp_transcode` offers the plugin and `http_compile`, on
  Bazel 8.x and 9.x.
- **WebSocket, channels and statuses** are new: [6.4](#64-websocket),
  [6.5](#65-websocket-channels) and [5.5](#55-httpyaml).

## Repository layout

```
transcode/
  Cargo.toml            Rust workspace root
  Justfile              every task; `just` lists them
  go.work               the Go modules of the workspace, so root-level commands resolve
  go.mod                the root module: the plugin, protoc-gen-transcode/
  MODULE.bazel          the Bazel module tpp_transcode

  .github/workflows/    CI and release
  docs/developing.md    building, testing and releasing the plugin
  scripts/
    conformance.sh      asks both runtimes the same questions
    lib/compare.sh      how two answers are compared
    diff-baseline.sh, same-output.sh, check-lines.sh, runtime-deps.sh,
    set-version.sh      the checks of the plugin and the release

  protoc-gen-transcode/ the generator, a kiln plugin (package of the root module)
    httpcmd/            parameters, the request, the version
    internal/           graph, build, model, bind, httprule, table, golang, rust
    testdata/           golden cases, and _baseline/ (what the old plugin wrote)

  e2e/                  a Bazel module that uses tpp_transcode as a user would

  transcode-rs/
    transcode-build/    build.rs integration

  http-py/              deferred

  examples/
    protobuf/           the AIP-annotated music protos, and buf config
    music-rs/           the Rust proof of concept
      src/generated/    emitted by protoc-gen-transcode; do not edit
    music-go/           the Go proof of concept (its own module)
      gen/              messages, emitted by protoc-gen-go; do not edit
      routes/           the route table, emitted by protoc-gen-transcode; do not edit
```

Neither example hand-writes its message types. `protoc-gen-go` emits them and
`protojson` marshals them, so the JSON mapping in [§4.1](#41-json-mapping) comes
from the protobuf runtime rather than from struct tags that only resemble it.

The IR the generator builds is the model in `protoc-gen-transcode/internal/model`,
made from kiln's API graph and facts.

## Building from a clean checkout

Everything builds from a clean checkout. The generator depends on
`github.com/the-protobuf-project/kiln/abi/go` (the version in `go.mod`) and,
when it runs, on kiln itself; see [Install](#install). The tests need kiln
too. [docs/developing.md](docs/developing.md) has the rest.

```sh
cargo build --workspace --all-features   # the Rust example
go build ./...                           # the generator and, with ./examples/music-go/..., the Go example
```

`go.work` is committed. There are two Go modules in it — the root module (the
generator) and the Go example (`e2e/` is a module of its own,
outside it) — and the workspace is what lets a
command from the repository root resolve both, so `just run-go` and
`go test ./...` work without a per-module `cd`. Every member is inside this
repository: a workspace applies the union of its members' `replace` directives
to every module in it, and one pointing at a gitignored sibling is what used to
make a clean checkout fail.

---

# Architecture

## Shape

```mermaid
flowchart LR
  classDef source stroke:#fcc005,stroke-width:2px
  classDef messaging stroke:#4186f5,stroke-width:2px
  P[".proto, buf.yaml"]:::source --> K[kiln]
  K -- "API graph, facts" --> G[protoc-gen-transcode]:::messaging
  G --> IR[Service IR]
  IR --> R[rust target] --> RR["runtime-rs/transcode"]:::messaging
  IR --> O[go target] --> RG["runtime-go/transcode"]:::messaging
  IR -. "not built yet" .-> A[openapi target] -.-> Y[openapi.yaml]
```

One schema becomes one model, and every target renders that model.

One frontend, several targets, one IR. The frontend is a Go plugin of kiln: kiln
compiles the protos and sends the plugin the API graph and the facts, and the
plugin turns them into one model that every target renders. The runtimes serve
requests and do no schema work at all.

The dividing line: **everything that requires understanding protobuf happens at
build time; everything at runtime is table-driven.** A runtime never parses a
path template, never reads a descriptor, and never resolves a field path. It
executes a route table and calls typed setters the generator emitted. That is
what keeps several runtimes in different languages from disagreeing about what a
request means — none of them decides.

## Why a kiln plugin

kiln already compiles the protos, reports their errors and knows the AIP
vocabulary, so the plugin does not read descriptors or guess what a method is.
The class of a method (`aip.method_class`) and whether it mutates
(`aip.read_only`) are kiln's facts. The plugin keeps what is its own: checking
each `google.api.http` rule against the messages it binds, compiling the
templates, rejecting an ambiguous route table, and rendering. The cost is that
kiln must be installed where the plugin runs; see [Install](#install).

## The IR

The model in `protoc-gen-transcode/internal/model`: the services of the requested
files, their methods (class, whether they mutate, whether they stream) and each
method's bindings. It is codec-neutral, transport-neutral and language-neutral,
and the Rust and Go renderers both read the one model, so they cannot describe
different APIs.

**`Route` is compiled, not a string.** See below.

## Routing

`matchit`, axum's router, cannot express `google.api.http`:

```
/v1/{name=shelves/*/books/*}   → Err(InvalidParam)
/v1/{parent=shelves/*}/books   → Err(InvalidParam)
/v1/{name=**}                  → Err(InvalidParam)
/v1/{name}:cancel              → Ok   // accepted, but ":cancel" becomes part of `name`
```

Three are rejected. The fourth is worse than rejected: accepted as an ordinary
route, silently binding `name` to the wrong value.

So the gateway carries its own matcher — and the decision that follows is where
this design departs from the obvious one: **the template is parsed and compiled
in Go, at build time, and the runtimes ship an executor, not a parser.**

The IR carries a flattened match sequence plus capture spans. Each target emits
that as a static table; matching is a positional walk. Roughly two hundred lines
per runtime, no grammar in sight. Three things follow:

**One grammar.** `google.api.http` is parsed once, by one implementation, tested
once.

**Route conflicts become compile errors.** grpc-gateway resolves overlapping
patterns by registration order, at runtime, silently. With the whole route set
in hand at build time, the generator fails on any pair that overlaps without one
dominating, naming both and an example path that matches each.

**AIP-aware path expansion.** Because the compiler also has the
`google.api.resource` patterns, it can expand `{name=shelves/*/books/*}` into
`shelves/{shelf}/books/{book}` for OpenAPI, turning an opaque single `{name}`
parameter into named ones.

The cost, stated plainly: `transcode-build` is not a pure-cargo `build.rs`; it
wraps the plugin binary, which needs kiln installed (see
[Install](#install)). A future `prost-reflect` dynamic proxy would need a
runtime parser, and that is a separate mode.

## Codecs

Path captures and query parameters arrive as strings and are parsed by generated
typed setters, so the codec boundary is narrower than it looks: the request
body, the response body, and stream framing. Nothing else.

```rust
pub trait Codec: Send + Sync + 'static {
    fn name(&self) -> &'static str;              // the ?alt= selector
    fn media_types(&self) -> &'static [&'static str];
    fn framing(&self) -> Framing;
}
pub trait Encode<M>: Codec { fn encode(&self, m: &M, out: &mut BytesMut) -> Result<(), CodecError>; }
pub trait Decode<M>: Codec { fn decode(&self, b: &[u8]) -> Result<M, CodecError>; }
```

`Encode<M>` and `Decode<M>` are deliberately **not** object-safe. `Codec` carries
only metadata, so the registry can negotiate without knowing any message type;
the generated handler knows its concrete types and monomorphises the call, so
there is no dynamic dispatch per request. A new codec costs two generated impls
per message type and nothing at runtime.

protojson is a *mapping*, not a serializer — camelCase, enums as strings,
64-bit integers as strings — and those belong to the JSON codec, not to the
trait. A FlatBuffers codec would inherit none of them, and would be wrong if it
did.

## Middleware

Two planes, kept distinct, and the split is the same in both runtimes.

**The transport plane** is whatever the host ecosystem already has — `tower::Layer`
in Rust, a wrapped `http.Handler` in Go. Compression, TLS identity, body limits.
Nothing here duplicates it.

**The message plane** is everything needing the resolved method, the bound
message, or the typed response. A transport-plane layer cannot see any of it,
because routing has not happened when that layer runs:

```rust
pub trait Interceptor: Send + Sync + 'static {
    fn on_route(&self, cx: &mut RouteCx<'_>) -> Result<()> { Ok(()) }
    fn on_request(&self, cx: &mut CallCx<'_>) -> Result<()> { Ok(()) }
    fn on_response(&self, cx: &mut CallCx<'_>, parts: &mut ResponseParts) -> Result<()> { Ok(()) }
    fn on_complete(&self, cx: &CallCx<'_>, outcome: &Outcome<'_>) {}
}
pub trait InspectRequest<M>  { /* typed, opt-in, monomorphised by codegen */ }
pub trait InspectResponse<M> { /* … */ }
```

`Interceptor` is object-safe and covers the majority of policies, because authn,
authz, quota, audit, and tracing all key on *which* method was called rather
than on what it was sent. Payload access is the specialisation.

The Go runtime splits the same four phases into four optional interfaces —
`RouteHook`, `RequestHook`, `ResponseHook`, `CompleteHook` — because Go has no
defaulted methods, and an interceptor implementing none of them is rejected at
registration rather than silently never running.

```mermaid
flowchart LR
  classDef messaging stroke:#4186f5,stroke-width:2px
  Q[HTTP request] --> R[route and codec]
  R --> O[on_route]
  O --> B[read the body]
  B --> P[on_request]
  P --> H[gRPC handler]:::messaging
  H --> S[on_response]
  S --> W[HTTP response]
  R -. fails .-> E[ErrorRenderer]
  O -. fails .-> E
  P -. fails .-> E
  H -. fails .-> E
  S -. fails .-> E
  E --> W
```

A unary call in the Rust runtime: every failure leaves through the one
`ErrorRenderer`. Go reads the body before `OnRoute`. `on_complete` runs last, on
either path.

Every failure exits through one `ErrorRenderer`. grpc-gateway has three separate
hooks — `WithErrorHandler`, `WithStreamErrorHandler`, `WithRoutingErrorHandler` —
which is *why* its unary, stream, and routing errors disagree about status and
body shape. One funnel makes that class of divergence unrepresentable.

### Selectors

```rust
gateway
    .layer(Recovery::default())
    .layer(Deadline::new(Duration::from_secs(30)))
    .layer_on(Auth::bearer(verifier, DOMAIN), Selector::Mutating)
    .layer_on(Quota::new(limits), Selector::Pattern(MethodPattern::List));
```

```go
transcode.New(routes.NewTable(), routes.NewRegistry(), service, routes.Domain,
    transcode.Use(builtin.NewRecovery(logger)),
    transcode.Use(builtin.NewDeadline(30*time.Second, domain)),
    transcode.UseFor(builtin.Bearer(verifier, domain), middleware.Mutating()),
    transcode.UseFor(builtin.NewRateLimit(limits, domain), middleware.Pattern(route.PatternList)),
)
```

`Mutating` resolves against the AIP pattern the generator emitted, so adding a
Create later is covered automatically — a policy written against a name prefix
would silently miss it. In Go the selection is resolved once per method when the
handler is built, since a selector is a predicate over a method table that is
fixed at generation time.

### What ships in the box

Mirroring [`go-grpc-middleware`](https://github.com/grpc-ecosystem/go-grpc-middleware),
plus the two grpc-gateway offers as mux options. Both runtimes ship all of them:

| Interceptor | Behaviour |
| --- | --- |
| `Recovery` | catches unwinds, emits `500` / `GATEWAY_PANIC`, never drops the connection |
| `Deadline` | `Grpc-Timeout` → RPC deadline, capped, mandatory default, `504` on expiry |
| `Auth` | pluggable verifier, `401` with a well-formed `WWW-Authenticate` |
| `RateLimit` | `429` with `QuotaFailure` + `RetryInfo` + `Retry-After` |
| `RealIp` | resolves the client behind N trusted proxies |
| `Validate` | typed, per-message, from the four sources below |
| `Idempotency` | AIP-155 `request_id` deduplication |
| `Logging` | one structured line per call, labelled by template |
| `Metrics` | bounded-cardinality metrics through a sink interface |
| `Health` | `WithHealthzEndpoint` / `WithHealthEndpointAt`; answers before routing, so it works when nothing else does |
| `Cors` | preflight and headers, `Allow-Methods` exact from the route table |

`retry` has no counterpart, deliberately. In go-grpc-middleware it is a *client*
interceptor, and retrying at the gateway would be wrong: the gateway cannot know
whether a method is idempotent, and replaying a non-idempotent one turns a
timeout into a duplicate write.

`RateLimit` and `Idempotency` take interfaces rather than implementations,
because a per-process token bucket silently permits N times the configured rate
across replicas, and a per-process request-id set lets a retry landing on
another replica execute twice.

### Covering grpc-gateway's option surface

All seventeen `ServeMuxOption` constructors have a counterpart, enumerated in the
`middleware` module docs. Two are deliberately not reproduced as-is:
`WithUnescapingMode`'s default decodes the whole path before routing, which lets
a `%2F` invent a segment boundary; and `WithDisablePathLengthFallback` guards a
retry that makes which route a request reached unpredictable, so the fallback is
off by default rather than on.

## Validation

Four sources — AIP-203 field behaviour, AIP-122/123 resource-name patterns,
`google.api.field_info` formats, and protovalidate CEL. Three compile to direct
code: a `REQUIRED` check is an `is_none()`, a resource pattern is a generated
segment matcher, a `UUID4` format is a generated parser. They cost nothing at
runtime and appear in OpenAPI as `required`, `pattern`, and `format`.

Only CEL needs an evaluator, and the generator lowers its constant subset
(`min_len`, `max_len`, `gt`, `lt`, `pattern`, `in`, `not_in`, `required`) too. A
build using expressions that need the evaluator without the feature enabled
**fails generation** rather than silently skipping the constraint — a validation
rule that quietly does nothing is worse than no validation.

Gateway-side validation is defence in depth, not a substitute for the service's
own: a service must still assume unvalidated input, because the gateway is not
the only way in. What it buys is a good error at the edge and a truthful OpenAPI
document.

## OpenAPI

A third target off the same IR, which is the only way the document and the
routes cannot drift. Its three requirements all need IR the runtimes never
touch, which is why the IR carries more than routing needs — see
[§9 OpenAPI v3](#9-openapi-v3).

## api-linter

api-linter runs in CI over the fixture protos, and the generator treats its
findings as a build input. The dependency runs the other way too: middleware
selectors dispatch on AIP method patterns, OpenAPI path expansion needs
`google.api.resource` patterns to be correct, validation trusts
`field_behavior`. All of that is only safe because the protos are linted. An
unlinted proto set degrades gracefully — `Custom` patterns, unexpanded paths, no
validation — but the good behaviour is earned, not assumed.

Note that buf's `STANDARD` lint category contradicts AIP on response naming:
AIP-131 says `GetArtist` returns `Artist`, buf wants `GetArtistResponse`.
`examples/protobuf/buf.yaml` excepts those rules and documents why.

## Decisions

| Decision | Choice | Why |
| --- | --- | --- |
| Codegen home | Go plugin of kiln | one frontend for several targets; kiln supplies the compiled protos and the AIP facts |
| Template parsing | build time only; runtimes execute a compiled table | one grammar, and conflicts become compile errors |
| IR home | `protoc-gen-transcode/internal/model` | built once from kiln's graph and facts, read by every renderer |
| Go runtime name | `transcode`, not `gateway` | it names the job `google.api.http` and AIP-127 name, so the import path says what the code does; "gateway" names a topology, and is the project this one disagrees with |
| JSON semantics | protojson, no deviations | a generated client and the gateway must agree exactly |
| Error envelope | AIP-193 always | the convention the rest of the ecosystem reads |
| Streaming default | JSON array, SSE on `?alt=sse` / `Accept` | matches Google's own REST streaming |
| Stream header commit | deferred to the first message | a pre-output failure keeps its real status |
| Stream failure | error frame + trailers + abnormal termination | the only way a status-only client observes failure |
| Unknown query params | rejected | a typo in an update call should not be a silent no-op |
| Validation | on by default, four sources, gateway-side | no reason to forward a request known to be invalid |
| Client/bidi streaming | WebSocket only (HTTP/1.1 Upgrade); a plain HTTP request is refused at run time | HTTP has no honest mapping for a stream of requests, and a WebSocket carries both directions and ends with a status the gateway chooses |
| Status overrides | per code, global or per method, from `http.yaml`, resolved at build time into both tables | the default table is AIP-193's and a deployment's may differ; one file keeps Go and Rust equal by construction |
| gRPC status headers | `Grpc-Status` and `Grpc-Status-Name` on every unary response | once statuses are overridable, an HTTP status no longer says which code the service returned |
| WebSocket close codes | `4000` plus the gRPC number | unlike HTTP statuses, no two codes collapse |

---

# The protocol

Normative. This is what every runtime implements and what the conformance corpus
tests. The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are as in
RFC 2119 and RFC 8174.

Version `1`, advertised as `X-Gateway-Protocol: 1`. Additive changes — a new
codec, a new detail projection — do not bump it; any observable change to
routing, binding, errors, or streaming does.

## 1. Routing

### 1.1 Template grammar

```ebnf
Template  = "/" Segments [ Verb ] ;
Segments  = Segment { "/" Segment } ;
Segment   = "*" | "**" | Literal | Variable ;
Variable  = "{" FieldPath [ "=" Segments ] "}" ;
FieldPath = Ident { "." Ident } ;
Verb      = ":" Literal ;
```

A bare `{var}` is exactly `{var=*}`. Enforced at build time: `**` MUST be final;
no two captures may share a field path; a capture's leaf MUST be a scalar, enum,
or string-typed well-known type; nested captures are an error.

### 1.2 Segmentation and percent-decoding

Everything downstream depends on this, and it is where implementations most
often diverge.

1. Take the path **before any decoding**.
2. Split on `/`. A trailing `/` produces a final empty segment, which MUST NOT
   match `*`.
3. Match using the **raw** bytes for literal comparison.
4. **After** a binding is selected, decode each captured segment, then join a
   multi-segment capture with `/`.

Step 4 decodes every escape **except `%2F` and `%2f`, which are left as
written.** That exception is the whole rule: `/` separates the segments of an
AIP-122 resource name, so decoding it would make `/v1/shelves/a%2Fb` and
`/v1/shelves/a/b` both yield `name = "shelves/a/b"`, and nothing downstream
could tell a two-segment name holding a slash from a three-segment name.

A segment whose encoding is truncated (`%2`), non-hex (`%zz`), or decodes to
invalid UTF-8 is `400` with reason `MALFORMED_PATH`.

- `*` matches exactly one non-empty segment.
- `**` matches zero or more; its value is the decoded segments rejoined with `/`.
- Literals compare byte-exact and case-sensitively, on raw bytes.

### 1.3 Custom verbs (AIP-136)

A verb is a suffix on the final segment, split at that segment's last `:`.
Because `:` is legal in a resource id, the verb is only peeled when a registered
verb-bearing route claims it; otherwise the segment is retried whole. A gateway
MUST NOT strip a `:` suffix no route asked for.

### 1.4 Precedence and conflicts

Most specific first: a verb-bearing route outranks its verbless twin; then
segment by segment, `Literal` > `*` > `**`; then a longer literal prefix. If two
bindings remain indistinguishable **and** can match a common request, the
generator MUST fail the build, naming both and an example path.

### 1.5 Routing failures

| Condition | Status | Code |
| --- | --- | --- |
| No template matches | `404` | `NOT_FOUND` |
| Path matches, method does not | `405` | `UNIMPLEMENTED` |
| Path matches, verb unknown | `404` | `NOT_FOUND` |
| Body on a binding declaring none | `400` | `INVALID_ARGUMENT` |

A `405` MUST carry `Allow`. The status line MUST be `405`; it MUST NOT be
rewritten to `501` by a code round trip.

## 2. Request binding

In order; each stage MUST fail rather than overwrite an earlier one:

```
1. path captures  →  2. body  →  3. query params  →  4. validation
```

**Body.** Absent means no body is permitted. `"*"` means the whole message, and
a field already bound by the path MUST NOT appear in it. A field path targets
that field, which MUST be message-typed and non-repeated. `google.api.HttpBody`
is passed through verbatim, no codec involved.

**Query parameters.** Named by protojson path — `?book.displayName=Dune`.
Repeated fields take one parameter per element; `FieldMask` takes a comma-joined
list; enums accept the name or the number; `Timestamp` takes RFC 3339 and
`Duration` the `"1.5s"` form. Map fields are not bindable. An `OUTPUT_ONLY`
field is not bindable and supplying it is `400`.

**An unrecognised query parameter is `400`**, with a `BadRequest` detail naming
it. This is the opposite of grpc-gateway, which discards them — turning a typo
into a silent no-op on an update call.

**System parameters** are stripped before binding and never bound to fields:
`alt` (response codec), `fields` (AIP-157 partial response), `prettyPrint`, and
their `$`-prefixed aliases. Any other `$`-prefixed parameter is reserved and
MUST be rejected.

### 2.1 Validation

Four sources, all violations collected into one response:

| Source | Rejects |
| --- | --- |
| AIP-203 `field_behavior` | `REQUIRED` absent; `OUTPUT_ONLY` present; `IMMUTABLE` outside the update mask; `IDENTIFIER` in a Create body |
| AIP-122/123 resource names | a name not matching a declared `pattern` |
| `google.api.field_info` | `UUID4`, `IPV4`, `IPV6`, `IPV4_OR_IPV6` |
| protovalidate | `buf.validate` constraints |

```json
{
  "error": {
    "code": 400,
    "message": "Request contains 2 invalid fields.",
    "status": "INVALID_ARGUMENT",
    "details": [
      { "@type": "type.googleapis.com/google.rpc.BadRequest",
        "fieldViolations": [
          { "field": "book.displayName", "description": "must be between 1 and 63 characters",
            "reason": "VALUE_LENGTH" },
          { "field": "parent", "description": "must match pattern \"shelves/{shelf}\"",
            "reason": "RESOURCE_NAME_MALFORMED" } ] },
      { "@type": "type.googleapis.com/google.rpc.ErrorInfo",
        "reason": "INVALID_ARGUMENT", "domain": "library.example.com" }
    ]
  }
}
```

`field` is the protojson path, so it names what the client sent and what OpenAPI
documents.

## 3. Codec negotiation

**Request** — from `Content-Type`, parameters ignored. Unregistered is `415`. A
body-less request needs no codec.

**Response** — first match wins: `?alt=<name>`; then `Accept`, honouring quality
values, wildcards and ordering; then the request codec; then the registry
default (`json`). If `Accept` is present and nothing in it is registered, the
response is `406`. A gateway MUST NOT fall back to a codec the client excluded.

| `alt` | Media type | Framing |
| --- | --- | --- |
| `json` | `application/json` | JSON array |
| `sse` | `text/event-stream` | SSE — streaming only; unary rejects with `400` |
| `ndjson` | `application/x-ndjson` | line-delimited |
| `proto` | `application/x-protobuf` | length-prefixed |

## 4. Responses

The body is the response message, **not** wrapped in an envelope. A
`response_body:` field is emitted alone, as a standalone JSON value. `?fields=`
applies a field mask before encoding.

`200`, except: `201` for an AIP-133 Create on `POST`, with `Location` naming the
created resource; `202` for a pending `google.longrunning.Operation`; `204` when
the response is `google.protobuf.Empty` with no `response_body`.

### 4.1 JSON mapping

protojson, no deviations:

| Proto | JSON |
| --- | --- |
| `int64`, `uint64`, `fixed64`, `sfixed64`, `sint64` | **string** |
| `int32` and narrower | number |
| `float`, `double` | number; `"NaN"`, `"Infinity"` as strings |
| `bytes` | base64, standard alphabet, padded |
| `enum` | the value name; input also accepts the number |
| `Timestamp` | RFC 3339, UTC, `Z`, 0/3/6/9 fractional digits |
| `Duration` | decimal seconds with `s`, e.g. `"1.000340012s"` |
| `FieldMask` | comma-joined lowerCamelCase paths |
| `Any` | the message's fields plus `"@type"` |
| wrappers | the wrapped scalar, or `null` |

Field names are lowerCamelCase on output; input accepts both spellings. Defaults
are omitted unless `emit_defaults=true`. Unknown fields are rejected unless
`ignore_unknown_fields=true`.

The 64-bit-as-string rule is not optional. It is the most common source of
silent precision loss in JSON gateways, and the OpenAPI output declares it so
generated clients agree.

## 5. Errors

### 5.1 Envelope

Every non-2xx body is exactly this (AIP-193):

```json
{
  "error": {
    "code": 404,
    "message": "Book \"shelves/s1/books/b9\" not found.",
    "status": "NOT_FOUND",
    "details": [
      { "@type": "type.googleapis.com/google.rpc.ErrorInfo",
        "reason": "RESOURCE_MISSING", "domain": "library.example.com",
        "metadata": { "resource": "shelves/s1/books/b9" } }
    ]
  }
}
```

`code` is the **HTTP status**, not the gRPC code. `status` is the canonical
`google.rpc.Code` name. `details` MUST contain exactly one `ErrorInfo`; a
service returning none gets one synthesised.

### 5.2 Status mapping

| Code | HTTP | | Code | HTTP |
| --- | --- | --- | --- | --- |
| `OK` | 200 | | `ABORTED` | 409 |
| `CANCELLED` | 499 | | `OUT_OF_RANGE` | 400 |
| `UNKNOWN` | 500 | | `UNIMPLEMENTED` | 501 |
| `INVALID_ARGUMENT` | 400 | | `INTERNAL` | 500 |
| `DEADLINE_EXCEEDED` | 504 | | `UNAVAILABLE` | 503 |
| `NOT_FOUND` | 404 | | `DATA_LOSS` | 500 |
| `ALREADY_EXISTS` | 409 | | `PERMISSION_DENIED` | 403 |
| `FAILED_PRECONDITION` | 400 | | `UNAUTHENTICATED` | 401 |
| `RESOURCE_EXHAUSTED` | 429 | | | |

The table is the default. Everything below changes it, or adds to it.

**Overrides.** Any of the 16 error codes MAY be given another HTTP status, for
every method or for one method (5.5). The status of a failed call is the first
of:

1. a status set in code on that one error (`WithHTTP` in Go, `with_http` in
   Rust);
2. the override for the method;
3. the global override;
4. the default table.

A code with no override keeps its default, so all 17 codes are always defined
and a lookup cannot miss. The envelope's `code` (5.1) is the status actually
written. Where none is written — after a stream has committed (6.2), or in a
WebSocket status frame (6.4.5) — it is the status the call would have had.

An override applies to a failure that names no status of its own and arises
after a method is chosen: an error the service returns, and the binding and
validation failures of the gateway. It does not apply to a routing failure (1.2,
1.5), which arises before any method is chosen, nor to a gateway failure that
names its own status (`405`, `406`, `413`, `415`, and the `426` and `501` of
6.4.2). A deployment that moves `INVALID_ARGUMENT` to `422` expects validation
to move with it, and does not expect a missing route or a `415` to.

**Success status.** Each method has one: the handler's, when the handler names
one explicitly (for example `201` with a `Location`, or `202` for a pending
Operation); otherwise the method's `success` override (5.5); otherwise the
default of section 4. The handler wins because it knows what happened and a
table does not. A `204` writes no body (RFC 9110 15.3.5: it cannot contain
content).

**Guard rails.** The generator refuses each of these with a build error that
names the file, the key and the value. A setting that is silently ignored is
worse than none.

- An unknown code name. `ALREADY_EXIST` would otherwise leave the default in
  place and look as if it had worked.
- `OK` in an error map. Success is set with `success`; an error code mapped to
  `200` is a false 2xx.
- An error code mapped outside `400`-`599`. The no-false-2xx rule (6.2) leaves
  no 1xx, 2xx or 3xx for a failure.
- A success status outside `200`-`299`. A 1xx or a 3xx is not a completed call.
- `204` for a method whose response is not `google.protobuf.Empty`. A `204` has
  no body, so the response message would be dropped.
- A success status on a streaming method. Its status line is written with the
  first message, before the outcome is known (6.2).
- A method name that does not exist in the compiled protos. A renamed rpc would
  otherwise lose its overrides without notice.
- An unknown key, at any level. A misspelt key is a no-op.
- A close code outside `4000`-`4999`. RFC 6455 (7.4.2) leaves that range, and
  only that range, to private use.
- A `websocket` map on a method that is never served over WebSocket (a unary
  method). It could never take effect.

At run time, a status below `400` set in code on a failed call MUST be ignored,
and the next status in the order above used; the gateway SHOULD log it. This
closes the no-false-2xx rule against a handler that writes `WithHTTP(200)`. A
status above `599` SHOULD be ignored the same way.

**The gRPC status headers.** Every non-streaming response, success or
failure, carries `Grpc-Status: <number>` and `Grpc-Status-Name: <NAME>` — `0`
and `OK` on success. They are on by default; `status.headers: false` in
`http.yaml` (5.5) turns them off. Gateway-originated errors and a streaming
failure deferred to a real status (6.2) are non-streaming responses and carry
them; the `101` of 6.4 has no status of its own and carries none. The reason:
once overrides exist, an HTTP status no longer says which code the service
returned — `ALREADY_EXISTS` and `ABORTED` are both `409` by default and may be
one number by configuration — and a client or a person reading a trace should
not need the deployment's table to learn it. The names are the ones 6.2 already
uses for trailers, so anyone who knows gRPC reads them without a lookup, and
`Grpc-Status-Name` follows the same pattern. There is no `X-` prefix: RFC 6648
recommends against it.

A committed stream cannot know its status at the header (6.2). There the
`grpc-status` trailer carries it, and it MUST be set on success (`0`) as well as
on failure, so a client that reads trailers can tell a finished stream from a
cut one. `headers: false` does not turn it off; 6.2 requires it.

**FAILED_PRECONDITION and 412.** `FAILED_PRECONDITION` maps to `400`, not `412`,
by default, per AIP-193. The one case where the HTTP semantics genuinely
coincide is an `If-Match` mismatch on an AIP-154 etag. The code that detects it
— the service, or a gateway check of `If-Match` — MAY set `412` on that one
error (rule 1 above), so every other `FAILED_PRECONDITION` stays `400`. A
deployment MAY instead map `FAILED_PRECONDITION: 412` for every method; that
also moves failures which are not conditional-request mismatches, and `412` then
misdescribes them. Its choice.

**How each rule is checked.** **C**: the conformance script, which asks both
runtimes the same question over a socket and fails on any difference. **U**:
each runtime's unit tests. **G**: the generator's golden and failure cases.

| Rule | Checked by |
| --- | --- |
| Default table, 17 codes | C, U |
| Global and per-method override; the order of precedence between them and the default | C |
| A status set in code beats both overrides | U |
| Unlisted codes keep the default | C |
| Success status; the handler's status wins; `204` has no body | C |
| Each guard rail | G |
| A status below `400` set in code is ignored | U |
| `Grpc-Status` and `Grpc-Status-Name` on success, failure, a gateway error and a deferred stream failure; absent with `headers: false` | C |
| `grpc-status: 0` trailer on a completed stream | C |
| Both generated tables carry the same effective mapping | G (cross-target agreement) |

### 5.3 Header projection

`RetryInfo.retry_delay` → `Retry-After` (rounded up). `Help.links` →
`Link: <url>; rel="help"`. On `401`, a well-formed challenge:

```
WWW-Authenticate: Bearer realm="library.example.com", error="invalid_token",
                  error_description="The access token expired"
```

A gateway MUST NOT copy a raw status message into that header — it has a grammar
that an arbitrary message will violate. `DebugInfo` MUST be stripped unless
explicitly exposed, which SHOULD be refused on a non-loopback listener.

### 5.4 Gateway-originated errors

Routing, negotiation, binding and validation failures never reach the service.
Same envelope, with `reason` from: `ROUTE_NOT_FOUND`, `METHOD_NOT_ALLOWED`,
`UNSUPPORTED_MEDIA_TYPE`, `NOT_ACCEPTABLE`, `MALFORMED_BODY`, `MALFORMED_PATH`,
`UNKNOWN_QUERY_PARAMETER`, `INVALID_ARGUMENT`, `PAYLOAD_TOO_LARGE`,
`GATEWAY_PANIC`, and, for WebSocket (6.4): `UPGRADE_REQUIRED`,
`WEBSOCKET_NOT_SUPPORTED`, `MALFORMED_HANDSHAKE`,
`UNSUPPORTED_WEBSOCKET_VERSION`, `ORIGIN_NOT_ALLOWED`,
`SUBPROTOCOL_NOT_SUPPORTED`, `MALFORMED_BEARER`, `WEBSOCKET_UNAVAILABLE` (the
server cannot switch this connection), and, in a `status` frame:
`MALFORMED_FRAME`, `MESSAGE_AFTER_END`, `UNEXPECTED_MESSAGE`,
`MISSING_MESSAGE`, `MISSING_RESPONSE`, `UNEXPECTED_RESPONSE`, `SHUTTING_DOWN`.

A panic MUST be caught and rendered as `500` / `GATEWAY_PANIC`. It MUST NOT drop
the connection — on HTTP/2 and HTTP/3 that connection carries other requests —
and the payload MUST NOT reach the client.

### 5.5 http.yaml

The generator reads one optional file, named by the plugin parameter
`config=PATH` (a relative PATH is resolved against the working directory of the
generator). Without it every default of 5.2 and 6.4.8 applies and
`status.headers` is on. The file is a build input, like the protos. The
**effective** mapping it describes is written into both generated tables, per
method: the 17 HTTP statuses, the 17 close codes (6.4.8) and the success status.
The generated code is one file per transport: `http` holds the methods, the
routes and the statuses, `websocket` the close codes. Both are always written.
The Go and Rust runtimes read those numbers and never the file, so they agree by
construction, and the cross-target agreement check compares the tables.

```yaml
version: 1
status:
  headers: true                              # Grpc-Status and Grpc-Status-Name (5.2)
  http: { FAILED_PRECONDITION: 412 }         # every method
  websocket: { UNAVAILABLE: 4503 }           # every method
  methods:
    music.v1.ArtistService.CreateArtist:
      success: 201                           # restates the default; shown for the syntax
      http: { ALREADY_EXISTS: 422 }          # this method only; beats the global map
      websocket: { ALREADY_EXISTS: 4409 }
    music.v1.TrackService.WithdrawTrack:
      success: 202
    music.v1.TrackService.WatchTracks:       # server streaming: no success, websocket allowed
      websocket: { PERMISSION_DENIED: 4403 }
websocket:
  channels: /v1/channels                     # many calls over one socket (6.5); off when absent
```

| Key | Value | Meaning |
| --- | --- | --- |
| `version` | `1` | Required. Any other value is refused, so a newer file is not read as an older one. |
| `status.headers` | bool, default `true` | The gRPC status headers of 5.2. |
| `status.http` | code name to `400`-`599` | Override for every method (5.2). |
| `status.websocket` | code name to `4000`-`4999` | Close-code override for every method (6.4.8). |
| `status.methods.<NAME>` | `package.Service.Method` | The full name, as in the descriptors. Takes `success` (`200`-`299`), `http` and `websocket`, each optional. |
| `websocket.channels` | literal path | The endpoint of WebSocket channels (6.5.1). |

Code names are the canonical upper-case names of 5.2, so `OK` is never a key of
`http` or `websocket`. Every violation of the guard rails of 5.2 is a build
error. The precedence of the maps is the one of 5.2: the method's map beats the
global map, and either beats the default. The file never outranks a handler,
because the handler knows what happened (5.2).

## 6. Streaming

Server streaming is transcoded over HTTP (6.1 to 6.3) and, beside that, over
WebSocket (6.4). Client and bidirectional streaming are transcoded over
WebSocket only (6.4), and a plain HTTP request to such a method is refused at
run time (6.4.2). The generator accepts a `google.api.http` rule on those
methods, and refuses one only for the reasons of 6.4.2 (overlapping paths) and
6.4.6 (no body). HTTP has no honest mapping for a stream of requests; a
WebSocket has one.

### 6.1 Framings

**JSON array** (default) — one array written incrementally, `[` with the first
message, `,` before each subsequent, `]` at the end. Valid JSON at completion
and parseable by a streaming reader throughout. This is how Google's own REST
endpoints stream.

**SSE** — `event: message` and a `data:` line per message, with a `: keepalive`
comment on an idle interval so intermediaries do not reap the connection.

**Line-delimited** — one compact JSON value per line. What grpc-gateway emits.

**Length-prefixed** — a 4-byte big-endian length per message, matching gRPC's
framing minus the compression flag. The only sensible choice for a binary codec,
since line-delimiting bytes that may contain a newline does not work.

### 6.2 The no-false-2xx rule

**A gateway MUST NOT report a 2xx status for an RPC that did not succeed.**

This is the rule the rest of the protocol is arranged to make satisfiable. Three
cases, and only the third is hard.

**Unary.** The response is fully encoded before the status line is written. The
status is always known in time. No exception.

**Streaming, failure before the first message.** The gateway MUST NOT write the
status line when the stream opens. It defers until the first message or
termination, so a stream failing with `PERMISSION_DENIED` before producing
anything returns a real `403` with a normal error body and no framing at all.
This covers authorization, validation, quota and not-found — the overwhelming
majority of real failures. Deferring costs only the latency of the first
message, which the client is waiting for regardless.

**Streaming, failure after at least one message.** The status line is spent and
no protocol can unspend it. The gateway MUST then do all four:

1. Emit a terminal error frame in-band carrying the §5.1 envelope — `,{…}]` for
   the JSON array, `event: error` for SSE, a final line for line-delimited, a
   final frame for length-prefixed.
2. Set `grpc-status`, `grpc-message` and `grpc-status-details-bin` trailers,
   having advertised `Trailer: grpc-status, grpc-message` in the headers.
3. **Terminate the response body abnormally** — `RST_STREAM` with
   `INTERNAL_ERROR` on HTTP/2 and HTTP/3; on HTTP/1.1, close without the
   terminating zero-length chunk.
4. Record the failure with the full status for the operator, since the client's
   view of it is necessarily degraded.

Step 3 is the one that matters. It means a client reading only the status still
observes a failure: `curl` exits non-zero, `fetch()` rejects, a Go client
returns `io.ErrUnexpectedEOF`. Truncation is the only signal HTTP has left, and
a gateway that closes cleanly instead is lying about the outcome.

A gateway MAY offer `buffer_streams=true`, accumulating the whole stream before
writing anything. It MUST NOT be the default.

`grpc-message` MUST be percent-encoded: a status message routinely holds a
resource name or a quoted value, and a raw newline in a header value is a
request-smuggling vector rather than a formatting nit.

### 6.3 Client disconnect

The gateway MUST cancel the underlying RPC. The resulting `CANCELLED` is logged
at debug and produces no output — there is nobody left to report it to.

### 6.4 WebSocket

A client-streaming or bidirectional call needs a stream of requests, which a
browser cannot send over HTTP and most proxies do not carry. A WebSocket (RFC
6455) carries messages both ways and can end with a status the gateway chooses.
Checks are marked at the end of this section, with the letters of 5.2.

**6.4.1 Scope.** HTTP/1.1 Upgrade only (RFC 6455). Not over HTTP/2 (RFC 8441) or
HTTP/3 in this version, and the gateway MUST NOT advertise
`SETTINGS_ENABLE_CONNECT_PROTOCOL`: a client that sees it may try a handshake
this version cannot answer, instead of opening an HTTP/1.1 connection that it
can.

| Method | Plain HTTP | WebSocket |
| --- | --- | --- |
| unary | yes | never |
| server streaming | yes, the framings of 6.1 | yes |
| client streaming | refused (6.4.2) | the only way |
| bidirectional | refused (6.4.2) | the only way |

```mermaid
sequenceDiagram
  participant C as Client
  participant G as Gateway
  participant H as Handler
  C->>G: GET with Upgrade: websocket
  Note over C,G: route, origin, subprotocol, URL, middleware
  alt a check fails
    G-->>C: its HTTP status and error, no upgrade
  else every check passes
    G-->>C: 101 Switching Protocols
    G->>H: start the call
    loop either side, in any order
      C->>G: message
      G->>H: request
      H-->>G: response
      G-->>C: message
    end
    C->>G: end
    H-->>G: gRPC status
    G-->>C: status
    G-->>C: Close
  end
```

A bidirectional call: what can fail before the `101` keeps its HTTP status, and
what fails after it is a `status` frame.

**6.4.2 Routing.** An upgrade request is a `GET` with `Upgrade: websocket` (RFC
6455 4.1), but the binding of a streaming method may name another HTTP method.
An upgrade request is therefore matched by **path** against the bindings of
streaming methods only, the HTTP method ignored, and by the rules of section 1
otherwise. The generator MUST fail the build when two streaming bindings overlap
by path with the HTTP method ignored, naming both and an example path as 1.4
does: the HTTP method is the only thing that would tell them apart, and an
upgrade request cannot carry the right one. If no streaming binding matches, the
request is routed as an ordinary `GET`. A unary method matched that way answers
`400` `INVALID_ARGUMENT`, reason `WEBSOCKET_NOT_SUPPORTED` (a `404` would say
the path does not exist). Anything else is the failure of 1.5.

A request that is not an upgrade request and that matches a client-streaming or
bidirectional method is refused. On HTTP/1.1 the answer is
`426 Upgrade Required` with `Upgrade: websocket` and `Connection: Upgrade`,
status `UNIMPLEMENTED`, reason `UPGRADE_REQUIRED`; RFC 9110 (15.5.22) says a
`426` MUST carry `Upgrade`, and (7.8) that `Connection` then lists it. On
HTTP/2 and HTTP/3 a message MUST NOT carry `Upgrade` (RFC 9113 8.2.2), so a
well-formed `426` cannot be written; the answer is `501`, with the same status
and reason. A server-streaming method is served as 6.1 says.

**6.4.3 Before the 101.** Everything that can fail with a real HTTP status
happens before the gateway sends `101 Switching Protocols`, in this order. The
first failure is the one reported, so that both runtimes give one answer to a
request with two faults. Each is an ordinary HTTP error with its real status and
the envelope of 5.1, and the gateway MUST NOT send the `101`.

1. Routing (6.4.2).
2. The handshake. `Connection` lists `Upgrade`, `Sec-WebSocket-Key` is present
   and `Sec-WebSocket-Version` is `13`; otherwise `400` `INVALID_ARGUMENT`,
   reason `MALFORMED_HANDSHAKE` (RFC 6455 4.2.1). A version other than `13` is
   `426` with `Upgrade: websocket` and `Sec-WebSocket-Version: 13`, status
   `UNIMPLEMENTED`, reason `UNSUPPORTED_WEBSOCKET_VERSION` (4.2.2). RFC 6455
   gives both statuses as examples ("such as"), not as requirements.
3. The Origin check (6.4.11).
4. The subprotocol (6.4.4), including a bearer token offered with it (6.4.11).
5. URL binding: captures and query parameters as section 2, and an unrecognised
   query parameter is `400` as there. When the request is complete at this point
   (server streaming, rule without a body), validation (2.1) runs too.
6. Middleware: auth, quota and the deadline of section 7. It sees the upgrade
   request once, with its headers as in section 7.
7. The dispatcher. One that cannot stream is `UNIMPLEMENTED`, as it is for a
   server-streaming call over HTTP.

The handler starts only after the `101`. The reason is the one of 6.2: the
status line is spent by then, and a failure that can be known earlier must keep
its real `401`, `403` or `404`. No extensions are negotiated: the gateway MUST
NOT send `Sec-WebSocket-Extensions` and ignores any offered, so there is no
`permessage-deflate`. A compressed stream of secrets and chosen text is the
BREACH shape, and the limit of 6.4.10 would have to apply after inflation.

**6.4.4 Subprotocol and codec.** The subprotocol is the codec.

| Subprotocol | Messages | Codec |
| --- | --- | --- |
| `transcode.v1.json` | text | the 4.1 JSON mapping |
| `transcode.v1.proto` | binary | protobuf wire format |

`transcode.v1.proto` MAY be absent from a gateway until the proto codec is
generated; it is then simply never chosen. The gateway reads
`Sec-WebSocket-Protocol` (every header line, comma separated), compares tokens
byte for byte, and chooses the first offered token that names a codec it has. It
answers with exactly that one (RFC 6455 4.2.2: none, or one of those offered; a
client fails the connection on any other). If none is offered, the codec is JSON
and the response has no `Sec-WebSocket-Protocol`, since a client that offered
none cannot accept one. If some are offered and none names a codec, the answer
is `400` `INVALID_ARGUMENT`, reason `SUBPROTOCOL_NOT_SUPPORTED`, before the
upgrade. A browser fails the connection anyway when it offered subprotocols and
the server chose none (WHATWG WebSockets 2.2); refusing gives a client that can
read it the reason.

The subprotocol is the only codec choice of an upgrade request: `?alt=`,
`Accept` and `Content-Type` (section 3) play no part and are ignored. `?fields=`
(section 4) applies to every response message.

**6.4.5 Frames.** Every frame names its direction and kind.

| Key | Direction | Meaning |
| --- | --- | --- |
| `message` | both | one request or one response message |
| `end` | client to server | no more requests |
| `status` | server to client | the last frame |

JSON codec: every text message is a JSON object with exactly one of the keys
`message`, `end`, `status`. `{"message": M}` carries one message in the 4.1
mapping. `{"end": {}}` is sent by the client only. The server's last frame is:

```json
{
  "status": { "code": 5, "name": "NOT_FOUND" },
  "error": {
    "code": 404,
    "message": "Artist \"artists/nobody\" not found.",
    "status": "NOT_FOUND",
    "details": [
      { "@type": "type.googleapis.com/google.rpc.ErrorInfo",
        "reason": "RESOURCE_MISSING", "domain": "music.example.com" }
    ]
  },
  "trailers": { "x-request-id": "r-1" }
}
```

`status.code` is the gRPC number and `status.name` its name, so a reader needs
neither table. `error` is the 5.1 error object, with its `code` as 5.2 defines
it for a call that writes no status line; it is present only when `status.code`
is not `0`. `trailers` holds the response trailers of section 7 under their
metadata names, and is present only when there are any. Response metadata that
gRPC would send as headers has no place in a WebSocket call, since the `101` is
sent before the handler starts, and is not delivered.

Proto codec: a binary message is exactly one serialized message. Text messages
are the `end` and `status` objects above, unchanged. A message of the wrong type
for the codec (a binary message under the JSON codec, or a text message with the
key `message` under the proto codec) is a protocol error and closes the
connection with `1003` (6.4.9). A frame that is not a JSON object, has no key or
more than one, or has a key not allowed in its direction is `INVALID_ARGUMENT`
(6.4.9).

**6.4.6 Request binding.** A URL-bound field (captures and query, as in section
2) is applied to every request message, as section 2 applies it to a body, and a
message that sets one MUST be refused as section 2 refuses a body that does. A
`message` is what the HTTP body would be for the same rule: the whole request
message for `body: "*"`, the named field's message for a field path. The
generator MUST refuse a client-streaming or bidirectional rule that declares no
body, since its messages would carry nothing.

- **Server streaming.** The request is the URL plus, when the rule has a body,
  exactly one `message`. The handler starts when it arrives; a second one is
  `INVALID_ARGUMENT`. Without a body the handler starts at once and any
  `message` is `INVALID_ARGUMENT`. `end` is optional.
- **Client streaming.** Any number of `message` frames, then `end`. The server
  answers with one response `message` after `end`, then `status`.
- **Bidirectional.** Messages flow both ways; `end` closes only the client's
  side, and the server's `status` ends the call.

Each assembled request is validated as in 2.1, and a failure is
`INVALID_ARGUMENT` in a `status` frame, since there is no status line left to
carry it.

**6.4.7 Ending.** After `status` the server sends Close with code `1000` for
`OK` and otherwise the mapped code of 6.4.8, with the code name as the reason (a
Close reason is at most 123 bytes: the 2-byte code leaves that much of a
125-byte control frame, RFC 6455 5.5). Nothing is sent after `status`, and after
sending Close the server sends no data frame (RFC 6455 5.5.1). It waits no
longer than the write timeout (6.4.10) for the client's Close, discarding
anything else, then closes the TCP connection.

**Invariant:** when a `status` frame was sent, the close code is `1000` or the
mapped code. The RFC codes of 6.4.9 appear only when none was sent. A client
MUST NOT treat a call as succeeded unless it received `status` with code `0`: a
connection that ends without a `status` frame is a failure. This is 6.2 for
WebSocket; a close code alone is not enough, since a client library may hide it.

A Close from the client before `status` is a client disconnect (6.3): the
gateway cancels the call, echoes the Close and sends no `status`.

**6.4.8 Close codes.** `OK` is `1000`. The 16 error codes are `4000` plus the
gRPC number. `4000` is never sent. RFC 6455 (7.4.2) reserves `4000`-`4999` for
private use, so none of these can collide with a registered code. Unlike HTTP
statuses, where `400` and `500` each stand for several codes, no two close codes
collapse.

| Code | gRPC | Close |
| --- | --- | --- |
| `OK` | 0 | 1000 |
| `CANCELLED` | 1 | 4001 |
| `UNKNOWN` | 2 | 4002 |
| `INVALID_ARGUMENT` | 3 | 4003 |
| `DEADLINE_EXCEEDED` | 4 | 4004 |
| `NOT_FOUND` | 5 | 4005 |
| `ALREADY_EXISTS` | 6 | 4006 |
| `PERMISSION_DENIED` | 7 | 4007 |
| `RESOURCE_EXHAUSTED` | 8 | 4008 |
| `FAILED_PRECONDITION` | 9 | 4009 |
| `ABORTED` | 10 | 4010 |
| `OUT_OF_RANGE` | 11 | 4011 |
| `UNIMPLEMENTED` | 12 | 4012 |
| `INTERNAL` | 13 | 4013 |
| `UNAVAILABLE` | 14 | 4014 |
| `DATA_LOSS` | 15 | 4015 |
| `UNAUTHENTICATED` | 16 | 4016 |

Each of the 16 error codes MAY be given any value in `4000`-`4999` in
`http.yaml` (5.5), for every method or one. `OK` is not overridable: `1000` is
how every client library recognises a normal close.

**6.4.9 Protocol-level closes.** These close the connection with no `status`
frame, because the stream can no longer be trusted: `1002` a framing error,
`1003` a message of the wrong type for the codec, `1007` text that is not valid
UTF-8, `1009` a message over the limit of 6.4.10. The gateway MUST NOT send
`1005`, `1006` or `1015` (RFC 6455 7.4.1).

Transcoding-level failures DO send a `status` frame, then Close with the mapped
code:

- an undecodable message, an unknown frame key, or any frame after `end`:
  `INVALID_ARGUMENT`;
- the deadline expiring: `DEADLINE_EXCEEDED`. The deadline of section 7 covers
  the whole call, from the upgrade request to `status`;
- the server shutting down: `UNAVAILABLE`.

**6.4.10 Limits and liveness.** Gateway options, with these defaults:

| Option | Default | Rule |
| --- | --- | --- |
| max message size | 4 MiB | The request-body default. The gateway MUST stop reading a message as soon as it exceeds the limit, fragments counted together, and close with `1009`. |
| ping interval | 30 s | The server sends a Ping on this interval. |
| idle timeout | 60 s | No frame received for this long is a client disconnect (6.3); the Close is `1001`. Any received frame, a Pong included, resets it. |
| write timeout | 30 s | A write that cannot complete within it is a client disconnect (6.3). |

The gateway answers every Ping with a Pong (RFC 6455 5.5.2). **Backpressure.**
The send queue is bounded. When it is full the handler's send waits, so a slow
client slows the handler and not the gateway's memory. The receive buffer is
bounded too: when it is full the gateway stops reading, which stops the client
through TCP. The idle timer is paused while the gateway is not reading, since
silence then says nothing about the client. The sizes of the two bounds belong
to the runtime.

**6.4.11 Auth and Origin.** Middleware sees the upgrade request once, with its
headers as in section 7. `Sec-WebSocket-*` and the hop-by-hop headers of section
7 MUST NOT be forwarded as metadata.

A browser cannot set headers on a WebSocket. A client MAY offer one
more subprotocol, `transcode.v1.bearer.<token>`, where `<token>` is the
base64url of the bearer token with no padding. When the request has no
`Authorization` header the gateway treats it as `Authorization: Bearer <token>`.
It is never echoed (the gateway answers with the codec alone), so a codec
subprotocol MUST be offered with it, and the answer is `400`
`SUBPROTOCOL_NOT_SUPPORTED` otherwise. A token that is not valid base64url, or a
second bearer subprotocol, is `400` `INVALID_ARGUMENT`, reason
`MALFORMED_BEARER`. The gateway MUST NOT log the `Sec-WebSocket-Protocol`
header. The alphabet of base64url without padding — letters, digits, `-` and `_`
— is all token characters (RFC 9110 5.6.2); `=` is not, which is why there is no
padding.

**Origin.** A request with an `Origin` header is refused with `403`
`PERMISSION_DENIED`, reason `ORIGIN_NOT_ALLOWED`, unless the origin is the
request's own host and port or is in the gateway's allow-list (empty by
default). Without it, any page a user visits can open a socket to the gateway
with the user's cookies (cross-site WebSocket hijacking), because the handshake
is not subject to the same-origin policy. A request without an `Origin` header
is not from a browser and is not refused for it.

**How each rule is checked.** The letters are those of 5.2.

| Rule | Checked by |
| --- | --- |
| 6.4.1 no `SETTINGS_ENABLE_CONNECT_PROTOCOL` | U |
| 6.4.2 upgrade matched by path; non-upgrade request refused (426 and 501); unary 400; no match is 1.5 | C |
| 6.4.2 overlapping streaming bindings; 6.4.6 rule without a body | G |
| 6.4.3 each failure before the 101 has its status; no 101 is sent; the order of failures | C |
| 6.4.3 no extensions negotiated | C |
| 6.4.4 codec choice; none offered; some offered, none a codec | C |
| 6.4.5 frames, the status frame, the wrong type for the codec | C |
| 6.4.6 URL binding on every message; one message for server streaming; client streaming ends with one message | C |
| 6.4.7 Close after status; the invariant; a Close before status is a disconnect | C |
| 6.4.8 the 17 close codes and an override | C, G (the table) |
| 6.4.9 protocol closes; transcoding failures; deadline | C |
| 6.4.9 shutdown | U |
| 6.4.10 maximum message size | C |
| 6.4.10 Ping interval, idle timeout, write timeout, backpressure | U |
| 6.4.11 bearer subprotocol, Origin | C |

### 6.5 WebSocket channels

A socket of 6.4 carries one call. A page that watches ten things then needs ten
sockets, ten handshakes and ten sign-ins. A channel connection is one WebSocket
that carries many calls at once. Each call is a **channel**: it has its own
request, middleware, deadline, flow control and status, and it ends without
ending the others.

**6.5.1 Endpoint.** Off unless `http.yaml` names a path:

```yaml
websocket:
  channels: /v1/channels
```

The path is literal: `/` and segments of letters, digits, `-`, `.`, `_` and `~`,
compared exactly. The generator MUST fail the build when a binding of any HTTP
method matches it, and writes it into the generated `websocket` file as
`ChannelPath` (Go) or `CHANNEL_PATH` (Rust), so the runtimes never read the YAML
(5.5). The upgrade follows 6.4.3 steps 2 to 4 (handshake, Origin,
subprotocol). The subprotocol is `transcode.v1.channels.json`; it MUST be
offered, and the bearer subprotocol of 6.4.11 MAY be offered with it. A plain
HTTP request to the path, whatever its method, is `426` with `Upgrade: websocket`
(6.4.2). A binary message closes the connection with `1003`: a proto form is left for when that codec is generated.

**6.5.2 Frames.** Every text message is a JSON object with `channel`, an integer,
and exactly one other key.

| Key | Direction | Meaning |
| --- | --- | --- |
| `open` | client | start a call |
| `message` | both | one request or response message, as in 6.4.5 |
| `end` | client | no more requests |
| `cancel` | client | give the call up |
| `credit` | both | the other side may send this many more messages |
| `state` | server | `"open"` or `"half_closed"`: how far the call has come (6.5.5) |
| `status` | server | the last frame of the channel, with `error` and `trailers` beside it as in 6.4.5 |

```json
{"channel": 1, "open": {"path": "/v1/artists/miles/tracks:watch", "credit": 32,
                        "metadata": {"grpc-timeout": "30S"}}}
{"channel": 1, "state": "open"}
{"channel": 1, "message": {"track": {"title": "So What"}}}
{"channel": 1, "status": {"code": 0, "name": "OK"}}
```

The client chooses channel numbers from 1 to 2147483647, each larger than the
last, and never reuses one. A frame for a channel that has ended is ignored: the
client may have sent it before it saw `status`. A frame for a channel that was
never opened, or an `open` whose number is not larger, is a protocol error. A
refused `open` uses its number up. The values of `end` and `cancel` are ignored.

`open` is an object with `path`, and optionally `credit` (0 to 2147483647) and
`metadata` (an object of strings). `credit` as a key of its own is 1 to
2147483647, added to what is left and capped at 2147483647. Another key, type or
range, a `path` that does not start with `/`, or metadata that is not a valid
header is `INVALID_ARGUMENT`, reason `MALFORMED_FRAME`, on that channel.

**6.5.3 Opening.** `path` is the path and query of the URL that 6.4 would use. It
is routed by 6.4.2, bound by 6.4.6 and checked in the order of 6.4.3 from step 5,
so a method behaves the same on a channel and on a socket of its own, and a
handler cannot tell them apart. Unary methods are refused, as they are there. A
refusal is a `status` frame, with the HTTP status the call would have had as
`error.code`; it ends that channel only.

Middleware runs once per channel. It sees the headers of the upgrade request with
`metadata` laid over them. Signing in is middleware's business, as everywhere
else: the gateway gives no header of its own meaning here. `metadata` MUST NOT set
`host`, `origin`, `cookie`, a forwarding header (`forwarded`, `x-forwarded-*`,
`x-real-ip`), a `sec-*` header or a hop-by-hop header, all of which describe the
connection: that is `INVALID_ARGUMENT`, reason `METADATA_NOT_ALLOWED`. The deadline of section 7 starts at
`open`.

**6.5.4 Flow control.** The channels share one TCP connection, so the gateway
cannot stop reading for a slow one without stopping all of them. Each side
therefore sends `message` frames on a channel only while it has credit.

- The client starts with 16. The gateway grants 8 more each time the handler of a
  client-streaming or bidirectional call has taken 8. A message beyond the credit ends the channel with
  `INVALID_ARGUMENT`, reason `CREDIT_EXCEEDED`.
- The gateway starts with the `credit` of `open`, 16 by default. At zero the
  handler's send waits, as it does for a full queue in 6.4.10.
- Only `message` counts, so a state or a status is never held back.
- Messages received and not yet taken by handlers are limited to 16 MiB for the
  connection. The channel whose message would pass it ends with
  `RESOURCE_EXHAUSTED`, reason `BUFFER_FULL`.
- The gateway writes waiting channels in turn, one message each. A message is
  never interleaved with another (RFC 6455 5.4), so a large one delays the rest.

**6.5.5 State and ending.** The gateway says how far a call has come:

- `{"channel": N, "state": "open"}` once middleware has let the call through and
  before its handler starts, so it precedes every other frame of the channel but
  the `status` of a refusal. A refused `open` gets no state.
- `{"channel": N, "state": "half_closed"}` for a client-streaming or bidirectional
  call, once its handler has taken every message before the client's `end`: none
  of them was lost. A handler that returns without reading that far, or a call
  that is cancelled first, gets none.

A client can then keep these states for a channel, as a browser keeps a
`readyState` for a socket:

| State | From | Until |
| --- | --- | --- |
| connecting | `open` sent | `state: open`, or `status` |
| open | `state: open` | `end` or `cancel` sent, or `status` |
| ending | `end` sent | `state: half_closed`, or `status` |
| half closed | `state: half_closed` | `status`; messages may still arrive |
| cancelling | `cancel` sent | `status` |
| closed | `status`, or the end of the connection | |

```mermaid
stateDiagram-v2
  state "half closed" as half
  [*] --> connecting: open sent
  connecting --> open: state open
  open --> ending: end sent
  ending --> half: state half_closed
  open --> cancelling: cancel sent
  connecting --> closed: status
  open --> closed: status
  ending --> closed: status
  half --> closed: status
  cancelling --> closed: status
  closed --> [*]
```

The usual way through a channel. A `status`, or the end of the connection, closes it from any state.

A `status` ends a channel from any state, so a client MUST NOT wait for a `state`
alone. A client MUST ignore a `state` it does not know. The client need not wait
for `open` before it sends messages.

A channel gets exactly one `status`, after which the gateway
sends nothing on it. `cancel` cancels the call and is answered with `CANCELLED`,
unless another status was already decided. An undecodable `message` or a frame
after `end` ends the channel as in 6.4.9.

A channel's status never closes the connection, so the close codes of 6.4.8 are
not used here. The connection closes with:

| Close | When |
| --- | --- |
| `1000` | the client closed, or no channel was open for the idle timeout |
| `1001` | shutdown, after every channel got `UNAVAILABLE`; or a silent client (6.4.10) |
| `1002` | a framing error, or a frame that is not an object of 6.5.2 with a valid `channel` |
| `1003` | a binary message |
| `1007`, `1009` | as in 6.4.9 |

When the connection ends, every open call is cancelled. A client MUST treat a
channel that got no `status` as failed, as 6.4.7 says of a connection.

**6.5.6 Limits.** Those of 6.4.10 apply to the connection. At most 100 channels
are open at once, a gateway option; one more is refused with
`RESOURCE_EXHAUSTED`, reason `TOO_MANY_CHANNELS`. A channel counts until its handler
has returned, not until its status is sent: otherwise a client that opens and
cancels in a loop would start handlers without limit.

## 7. Metadata and deadlines

By default `Foo-Bar` becomes `grpcgateway-foo-bar`, `Grpc-Metadata-Foo` becomes
`foo`, and a `-bin` suffix means base64 binary. Hop-by-hop headers
(`Connection`, `Keep-Alive`, `Transfer-Encoding`, `Upgrade`, `TE`, `Trailer`,
`Proxy-Authenticate`, `Proxy-Authorization`) MUST NOT be forwarded. A gateway
MUST allow this policy to be replaced wholesale, because header handling is
where deployments legitimately differ.

Response metadata comes back as `Grpc-Metadata-` headers, trailers as
`Grpc-Trailer-`.

**Deadlines** come from `Grpc-Timeout`, then a per-method timeout, then the
default; the result is propagated as `grpc-timeout` and expiry is `504`. A
gateway MUST set a default — an unbounded one turns a single slow backend into
connection-pool exhaustion.

`google.api.routing` is projected to `x-goog-request-params`; without it,
AIP-4222 implicit routing sends the primary binding's captures.

## 8. The AIP surface

Recognised so the gateway can document them in OpenAPI and validate them at the
edge:

| AIP | Convention | Behaviour |
| --- | --- | --- |
| 132/158 | `page_size`, `page_token`, `next_page_token` | documented as query params and as the pagination cursor |
| 157 | `read_mask` / `?fields=` | applied to the response before encoding |
| 160 | `filter` | documented with the AIP-160 grammar |
| 161 | `update_mask` | `?updateMask=a.b,c`; drives `IMMUTABLE` validation |
| 154 | `etag` | projected to `ETag`; `If-Match` bound back to the field |
| 151 | `google.longrunning.Operation` | `202` while pending |
| 155 | `request_id` | idempotency deduplication |
| 164 | soft delete | `show_deleted` documented; `undelete` recognised |
| 135 | `force` | required to delete a parent with children |

## 9. OpenAPI v3

3.1 by default, 3.0 on request. Three requirements.

**It must describe failure.** Every operation lists the statuses it can actually
produce — `400`, `401`, `403`, `404`, `409`, `429`, `500`, `503` as applicable —
each `$ref`-ing one shared `Status` schema. A document declaring only `200` and
a `default` propagates the same bug into every generated client.

**Paths must be readable.** `{name=shelves/*/books/*}` expands against the
resource's AIP-123 pattern into `/v1/shelves/{shelf}/books/{book}`, with the
original kept in `x-aip-path-template`.

**It must carry its own navigation.** Postman builds folders from `tags` and
names each request from `summary`; Redoc nests from `x-tagGroups`. Emit neither
and an import is a flat list of raw URLs, which is what grpc-gateway's generator
produces.

| Field | Requirement |
| --- | --- |
| `summary` | MUST be present — an imperative phrase from the AIP pattern and the resource's `singular`/`plural`, e.g. "Get a book" |
| `operationId` | MUST be present and unique: `Service_Method` |
| `tags` | MUST be exactly one — the **resource's** `plural`, title-cased, not the service |
| root `tags` | MUST list every tag with a description, parent-resource-first by AIP-123 depth |
| `servers` | MUST be present, so an importer creates a base-URL variable |
| `securitySchemes` | SHOULD come from `google.api.oauth_scopes` |

The tag is the **resource**, not the service: a `LibraryService` fronting
shelves and books produces `Shelves` and `Books` folders, because the resource
is what a caller navigates. That grouping is derivable only because
`google.api.resource` declares `singular` and `plural`.

---

# Divergences from grpc-gateway

| | grpc-gateway | Here |
| --- | --- | --- |
| Error body | bare `google.rpc.Status`, `code` is the gRPC code | AIP-193 envelope, `code` is the HTTP status |
| Mid-stream failure | error chunk, status stays `200`, clean close | error frame **plus** trailers **plus** abnormal termination |
| Stream header | written on the first message | deferred until the first message or termination |
| Stream envelope | every message wrapped in `{"result": …}` | unwrapped; framing carries the structure |
| `405` | mapped through `UNIMPLEMENTED` to `501` | stays `405`, with `Allow` |
| Unknown query params | silently discarded | `400` naming the field |
| Percent-decoding | mode-dependent, reserved chars kept escaped | segment first, then decode all but `%2F` |
| Validation | none | four sources, before the RPC |
| Codec selection | `Content-Type` only | `?alt=` and `Accept` |
| Template parsing | in the runtime | at build time, compiled |
| Route conflicts | resolved by registration order, silently | a build error naming both and an example |
| Error handling hooks | three, which disagree | one `ErrorRenderer` |

Wire compatibility with grpc-gateway is not a goal. A service can be fronted by
both, but clients will observe these differences.

# Testing

| Layer | Method |
| --- | --- |
| Plugin | the golden cases of `protoc-gen-transcode/testdata`, run by `kiln plugin test`; the same files under kiln, protoc and buf; the old plugin's output as the baseline ([docs/developing.md](docs/developing.md)) |
| Route compilation | the four template shapes, matched and captured |
| Conflict detection | ambiguous route sets asserted to fail the build |
| Determinism | every target generated twice and byte-compared |
| Cross-target agreement | the Rust and Go tables compared to *each other* — same routes, same scan order, same handler indices, same AIP mutability |
| Protocol | the no-false-2xx rule from both ends, all four framings |
| Runtimes | their own tests are in runtime-go and runtime-rs; here `just conformance` compares the two |
| Transport | a real `h3` client over QUIC, asserted byte-identical to HTTP/1.1 |

The agreement check is the one a per-target golden file cannot make: two golden
files can each be internally consistent while describing different route tables,
and the drift only shows up as two runtimes answering one request differently.

Above all of them sits the conformance run, which starts both runtimes and puts
the same questions to each over a real socket:

```sh
just conformance   # rust vs go, 16 cases plus the transport matrix
just ci            # everything, including the above
```

Neither runtime's own suite can catch a disagreement between them — each is
written against its own behaviour — so this is the only check that the claim on
the first line of this README is true. It found four real defects the first time
it ran; see [Divergences](#divergences-from-grpc-gateway) for what the protocol
requires and `scripts/conformance.sh` for what is asserted.

## CI and releases

| Workflow | Runs on | What it does |
| --- | --- | --- |
| `ci.yaml` | push, pull request | protos (buf + api-linter), Rust (fmt/clippy/test), Go (2 modules), generated-code staleness, and the conformance run |
| `plugin.yaml` | push, pull request | the golden cases under `kiln plugin test`, the same output under kiln, protoc and buf, the baseline, and the repository checks |
| `bazel.yaml` | push, pull request | `bazel test //...` and the `e2e` module on Bazel 8.x and 9.x, and that the BUILD files are gazelle's |
| `release.yaml` | a `v*` tag | re-verifies against the tag, cross-compiles `protoc-gen-transcode` for five platforms, publishes a release with checksums and generated notes, and, only if the repository is public, sends the Bazel module to the Bazel Central Registry and writes the Homebrew cask |

CI installs one pinned kiln with `.github/actions/setup-kiln`; it is the same
version as `go.mod` and `MODULE.bazel` ([docs/developing.md](docs/developing.md)).

The Bazel module is `tpp_transcode` (`MODULE.bazel`, `e2e/`, `.bcr/`). The Go
runtime a generated table calls comes from the consumer's `go.mod`.

Releasing is: stamp the version with `scripts/set-version.sh X.Y.Z`, then push
the tag:

```sh
scripts/set-version.sh X.Y.Z    # then commit MODULE.bazel
git tag vX.Y.Z && git push origin vX.Y.Z
```

That fires `release.yaml`, which re-runs the tests and the conformance check
*against the tag* before publishing — CI having been green on the commit is not
the same claim, and a release should not assume nothing moved in between.

One caveat worth knowing: a tag pushed by a workflow using `GITHUB_TOKEN` does
not trigger other workflows, by design, so GitHub cannot loop. Tags pushed by a
person do. If tagging is ever automated, it will need a PAT or a GitHub App
token for the release to fire.

The release workflow pins every action by commit SHA, because a tag is mutable
and that job signs and publishes. CI pins by tag, where a compromised action
costs a red build rather than a release.

**Dependabot pull requests are not auto-merged.** walle (the tpp-walle GitHub
App) routes them to Infra & Devops, and a person merges once CI is green.

# Non-goals

- **gRPC-Web.** `tonic-web` does it, and it is a different protocol.
- **Wire compatibility with grpc-gateway.** Explicitly abandoned; see above.
- **A general reverse proxy.** Routing is driven by `google.api.http` and
  nothing else.
- **Runtime reflection as a routing source.** Descriptors are read at build
  time. A `prost-reflect` dynamic mode may exist later; it is a separate mode.

# License

Apache-2.0 — see [LICENSE](LICENSE).
