"""Rules for the tests of protoc-gen-transcode only.

kiln_tool puts kiln where the tests' KILN names it: _tools/kiln, below the
package of the target, in the runfiles.
"""

def _kiln_tool_impl(ctx):
    exe = ctx.file.kiln
    links = {"{}/_tools/kiln".format(ctx.label.package): exe}
    return [DefaultInfo(runfiles = ctx.runfiles(symlinks = links))]

kiln_tool = rule(
    implementation = _kiln_tool_impl,
    doc = "Runfiles: kiln at PACKAGE/_tools/kiln.",
    attrs = {
        "kiln": attr.label(mandatory = True, allow_single_file = True, cfg = "target"),
    },
)
