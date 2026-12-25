"""Bazel rules for protoc-gen-transcode.

http_compile runs protoc-gen-transcode under protoc on a proto_library, as a build
action, and declares the files it writes. Load it with:

    load("@tpp_transcode//protoc-gen-transcode/bazel:defs.bzl", "http_compile")
"""

load("@protobuf//bazel/common:proto_info.bzl", "ProtoInfo")

def _http_compile_impl(ctx):
    info = ctx.attr.proto[ProtoInfo]

    # protoc writes the files at the paths the plugin names, under this
    # directory: the package of this target in the output tree, where the
    # declared outs live.
    out_dir = ctx.bin_dir.path
    if ctx.label.package:
        out_dir += "/" + ctx.label.package
    args = ctx.actions.args()
    args.add("--plugin=protoc-gen-transcode=" + ctx.executable.plugin.path)
    args.add("--transcode_out=" + ctx.attr.params + ":" + out_dir)
    args.add_all(info.transitive_proto_path, format_each = "-I%s")
    root = info.proto_source_root
    for f in info.direct_sources:
        path = f.path
        if root and root != "." and path.startswith(root + "/"):
            path = path[len(root) + 1:]
        args.add(path)
    ctx.actions.run(
        executable = ctx.executable.protoc,
        arguments = [args],
        inputs = info.transitive_sources,
        tools = [ctx.executable.plugin, ctx.file.kiln],
        outputs = ctx.outputs.outs,
        # Under protoc the plugin runs kiln for the API graph and the facts.
        # The cache is off: an action may not write outside its outputs.
        env = {
            "KILN": ctx.file.kiln.path,
            "KILN_PLUGIN_CACHE": "off",
        },
        mnemonic = "HttpCompile",
        progress_message = "Running protoc-gen-transcode on %{label}",
    )
    return [DefaultInfo(files = depset(ctx.outputs.outs))]

http_compile = rule(
    implementation = _http_compile_impl,
    doc = """Runs protoc-gen-transcode under protoc on the direct sources of a proto_library.

outs names every file the plugin writes, relative to the package of this
target, as the plugin names them; the action fails when one is missing.""",
    attrs = {
        "proto": attr.label(mandatory = True, providers = [ProtoInfo]),
        "params": attr.string(
            doc = "The plugin's parameter string, as protoc takes it before the output directory (for example \"lang=go,domain=shop.example.com,package=routes\"). domain is required.",
        ),
        "outs": attr.output_list(mandatory = True, doc = "The files the plugin writes."),
        "plugin": attr.label(default = "//protoc-gen-transcode", executable = True, cfg = "exec"),
        "protoc": attr.label(default = "@protobuf//:protoc", executable = True, cfg = "exec"),
        "kiln": attr.label(default = "//protoc-gen-transcode/bazel:kiln", allow_single_file = True, cfg = "exec"),
    },
)
