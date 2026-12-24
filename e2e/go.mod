// e2e is a Bazel module of its own (MODULE.bazel) that depends on tpp_http as a
// user's module would; bazel test builds it. Its tests import
// example.com/shop/routes, which exists only as a go_library there, so this
// file keeps the directory out of the root Go module.
module github.com/the-protobuf-project/http/e2e

go 1.27.0
