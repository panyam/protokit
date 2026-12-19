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
// Options:
//   - variants: a forwarder to generate, grpc or connect. Repeat it for both, since protoc splits
//     plugin options on commas. grpc adds Forward<Svc>TRPCToGRPC, which needs
//     google.golang.org/grpc. connect adds Forward<Svc>TRPCToConnect, which needs
//     connect-go v2, connectrpc.com/connect/v2. Register<Svc>TRPC always comes out. Default: none.
package main

import (
	"flag"
	"fmt"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/panyam/protokit/golang/connectgo"
	"github.com/panyam/protokit/trpc/generator"
)

func main() {
	var cfg generator.Config
	var flags flag.FlagSet
	flags.Func("variants", "A forwarder to generate: grpc or connect. Repeat for both.", func(v string) error {
		switch v {
		case "grpc":
			cfg.GRPC = true
		case "connect":
			cfg.Connect = true
		default:
			return fmt.Errorf("unknown variant %q: want grpc or connect", v)
		}
		return nil
	})
	protogen.Options{ParamFunc: flags.Set, ImportRewriteFunc: connectgo.RewriteImport}.Run(func(gen *protogen.Plugin) error {
		gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
		for _, f := range gen.Files {
			if f.Generate {
				generator.Generate(gen, f, cfg)
			}
		}
		return nil
	})
}
