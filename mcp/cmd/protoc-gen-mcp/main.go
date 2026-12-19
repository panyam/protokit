// protoc-gen-mcp is a protoc plugin that generates MCP server bindings from
// annotated proto service definitions.
//
// It reads mcp_tool, mcp_resource, and mcp_prompt annotations from proto
// methods and generates typed registration functions: in-process always, and
// gRPC or ConnectRPC forwarding on request. The generated code registers through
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
//	      - variants=inprocess       # no forwarders, so no grpc/connect deps
//
// Options:
//   - package_suffix: Go package name suffix (default empty). Generates
//     into the same package as protoc-gen-go output. Set to "mcp" for a
//     separate sub-package.
//   - variants: a forwarder to emit: grpc or connect. Repeat the option for
//     both (variants=grpc,variants=connect). protoc splits plugin options on
//     commas, so one option can't hold a list. In-process registration always
//     comes out. variants=inprocess names no forwarder, so on its own it turns
//     off the default. Default: grpc.
//   - snake_word: a word to keep whole when a tool or prompt name comes from
//     its method name. snake_word=OAuth2 turns OAuth2Token into oauth2_token
//     rather than o_auth2_token. Repeat the option for more words. Default:
//     none.
//   - service: a service to generate, by short name. Repeat for more.
//     Default: every service.
//   - include_method, exclude_method: globs over method short names, such as
//     Get* or *Internal. With any include_method, only matching methods
//     generate. exclude_method wins. Repeat either for more. A server can
//     also filter at registration with runtime.IncludeMethods and
//     runtime.ExcludeMethods.
package main

import (
	"flag"
	"fmt"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/panyam/protokit/filter"
	"github.com/panyam/protokit/golang/connectgo"
	"github.com/panyam/protokit/mcp/generator"
	"github.com/panyam/protokit/names"
)

// options holds the plugin's flags. protogen calls flags.Set once per option.
type options struct {
	flags         flag.FlagSet
	packageSuffix *string
	variants      variantSet
	snakeWords    names.Words
	services      stringList
	includes      stringList
	excludes      stringList
}

func newOptions() *options {
	o := &options{}
	o.packageSuffix = o.flags.String("package_suffix", "",
		"Suffix for the generated Go package name. Default empty generates into the same package as pb.go.")
	o.flags.Var(&o.variants, "variants",
		"A forwarder to generate: grpc or connect. Repeat for both. inprocess alone turns forwarders off. In-process registration always comes out. Default: grpc.")
	o.flags.Var(&o.snakeWords, "snake_word",
		"A word to keep whole in tool and prompt names, such as OAuth2. Repeat for more.")
	o.flags.Var(&o.services, "service",
		"A service to generate, by short name. Repeat for more. Default: every service.")
	o.flags.Var(&o.includes, "include_method",
		"A glob over method short names, such as Get*. With any, only matching methods generate. Repeat for more.")
	o.flags.Var(&o.excludes, "exclude_method",
		"A glob over method short names to skip, such as *Internal. Wins over include_method. Repeat for more.")
	return o
}

func (o *options) config() generator.Config {
	cfg := generator.Config{PackageSuffix: *o.packageSuffix, SnakeWords: o.snakeWords}
	if len(o.services)+len(o.includes)+len(o.excludes) > 0 {
		c := filter.NewCriteria()
		for _, s := range o.services {
			c.ServicesSet[s] = true
		}
		c.MethodIncludes = o.includes
		c.MethodExcludes = o.excludes
		cfg.Filter = c
	}
	if len(o.variants) > 0 {
		cfg.Variants = map[string]bool(o.variants)
	}
	return cfg
}

// stringList is a flag.Value that adds one string per Set. protoc splits plugin options on
// commas, so a list is a repeated option.
type stringList []string

func (l *stringList) String() string { return fmt.Sprint([]string(*l)) }

func (l *stringList) Set(v string) error {
	*l = append(*l, v)
	return nil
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
		ParamFunc:         opts.flags.Set,
		ImportRewriteFunc: connectgo.RewriteImport,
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
