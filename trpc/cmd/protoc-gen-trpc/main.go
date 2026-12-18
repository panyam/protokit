// protoc-gen-trpc is a protoc plugin that serves proto services as tRPC v11 procedures.
//
// It reads the protokit.trpc.v1 annotations and writes <file>.pb.trpc.go next to each .pb.go,
// with a Register<Service>TRPC function per service. The generated code registers through
// github.com/panyam/protokit/trpc/runtime, so it works with any tRPC library that has a runtime
// adapter, such as github.com/panyam/protokit/trpc/servicekit.
//
// Usage with buf:
//
//	# buf.gen.yaml
//	plugins:
//	  - remote: buf.build/protocolbuffers/go
//	    out: gen
//	    opt: paths=source_relative
//	  - local: protoc-gen-trpc
//	    out: gen
//	    opt: paths=source_relative
//
// It takes no options of its own.
package main

import (
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/panyam/protokit/trpc/generator"
)

func main() {
	protogen.Options{}.Run(func(gen *protogen.Plugin) error {
		gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
		for _, f := range gen.Files {
			if f.Generate {
				generator.Generate(gen, f)
			}
		}
		return nil
	})
}
