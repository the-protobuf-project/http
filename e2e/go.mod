// e2e is a Bazel module of its own (MODULE.bazel) that depends on tpp_transcode as a
// user's module would; bazel test builds it, and reads the runtime from here. Its tests import
// example.com/shop/routes, which exists only as a go_library there, so this
// file keeps the directory out of the root Go module.
module github.com/the-protobuf-project/transcode/e2e

go 1.27.0

require github.com/the-protobuf-project/runtime-go/transcode v0.1.0
