// protoc-gen-transcode: the HTTP/JSON gateway generator, a kiln plugin.
//
// The dependency set is a statement of what this plugin is allowed to know:
//
//	kiln/abi/go  the ABI of a kiln plugin: the entry point, kiln's graph and
//	             facts, and the header of generated files.
//
// The runtimes (runtime-go/transcode, runtime-rs/transcode) are elsewhere: this plugin
// emits code that imports them and does not link against them.
module github.com/the-protobuf-project/transcode

go 1.27.0

require (
	github.com/the-protobuf-project/kiln/abi/go v0.4.2
	go.yaml.in/yaml/v3 v3.0.4
	google.golang.org/protobuf v1.36.12
)
