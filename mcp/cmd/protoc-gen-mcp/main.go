// protoc-gen-mcp is a protoc plugin that generates MCP server bindings from
// annotated proto service definitions.
//
// It reads mcp_tool, mcp_resource, and mcp_prompt annotations from proto
// methods and generates typed registration functions (in-process, gRPC
// forwarding, ConnectRPC forwarding). The generated code registers through
// github.com/panyam/protokit/mcp/runtime, so it works with any MCP library
// that has a runtime adapter.
//
// Usage with protoc:
//
//	protoc --mcp_out=. --mcp_opt=package_suffix=mcp myservice.proto
//
// Usage with buf (recommended):
//
//	# buf.gen.yaml
//	plugins:
//	  - local: protoc-gen-mcp
//	    out: gen
//	    opt:
//	      - paths=source_relative
//	      - variants=inprocess       # omit grpc/connect deps
//
// Options:
//   - package_suffix: Go package name suffix (default empty). Generates
//     into the same package as protoc-gen-go output. Set to "mcp" for a
//     separate sub-package.
//   - variants: a registration variant to emit: inprocess, grpc or connect.
//     Repeat the option for more than one (variants=inprocess,variants=grpc).
//     protoc splits plugin options on commas, so one option can't hold a
//     list. Default: inprocess and grpc.
//   - snake_word: a word to keep whole when a tool or prompt name comes from
//     its method name. snake_word=OAuth2 turns OAuth2Token into oauth2_token
//     rather than o_auth2_token. Repeat the option for more words. Default:
//     none.
package main

import (
	"flag"
	"fmt"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/panyam/protokit/mcp/generator"
	"github.com/panyam/protokit/names"
)

// options holds the plugin's flags. protogen calls flags.Set once per option.
type options struct {
	flags         flag.FlagSet
	packageSuffix *string
	variants      variantSet
	snakeWords    names.Words
}

func newOptions() *options {
	o := &options{}
	o.packageSuffix = o.flags.String("package_suffix", "",
		"Suffix for the generated Go package name. Default empty generates into the same package as pb.go.")
	o.flags.Var(&o.variants, "variants",
		"A registration variant to generate: inprocess, grpc or connect. Repeat for more. Default: inprocess and grpc.")
	o.flags.Var(&o.snakeWords, "snake_word",
		"A word to keep whole in tool and prompt names, such as OAuth2. Repeat for more.")
	return o
}

func (o *options) config() generator.Config {
	cfg := generator.Config{PackageSuffix: *o.packageSuffix, SnakeWords: o.snakeWords}
	if len(o.variants) > 0 {
		cfg.Variants = map[string]bool(o.variants)
	}
	return cfg
}

// variantSet is a flag.Value that adds one variant per Set.
type variantSet map[string]bool

func (v *variantSet) String() string { return fmt.Sprint(map[string]bool(*v)) }

func (v *variantSet) Set(name string) error {
	switch name {
	case "inprocess", "grpc", "connect":
	default:
		return fmt.Errorf("unknown variant %q: want inprocess, grpc or connect", name)
	}
	if *v == nil {
		*v = variantSet{}
	}
	(*v)[name] = true
	return nil
}

func main() {
	opts := newOptions()
	protogen.Options{
		ParamFunc: opts.flags.Set,
	}.Run(func(gen *protogen.Plugin) error {
		// The generator reads HasOptionalKeyword and skips synthetic oneofs.
		gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
		cfg := opts.config()
		for _, file := range gen.Files {
			if !file.Generate {
				continue
			}
			generator.Generate(gen, file, cfg)
		}
		return nil
	})
}
