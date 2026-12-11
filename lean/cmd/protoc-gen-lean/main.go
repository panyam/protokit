// Copyright 2025 Sri Panyam
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Command protoc-gen-lean writes plain Go structs for proto messages, with encode and decode
// methods on the protobuf wire format that import only github.com/panyam/protokit/rt. Code
// that uses them links no google.golang.org/protobuf.
//
// Output for a file whose go_package is P goes to the Go package P/lean, under the same package
// name and the same type names protoc-gen-go uses, so moving code from the protobuf types to the
// lean ones mostly changes import paths. Messages marked (protokit.core.v1.message).value embed
// by value. See github.com/panyam/protokit/lean/gen.
//
// Options:
//
//	suffix=lean   path element added to each go_package for the lean package
//	leanpb=true   also write P/leanpb, converting between protoc-gen-go's types and lean's
package main

import (
	"flag"

	"github.com/panyam/protokit/lean/gen"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"
)

func main() {
	var flags flag.FlagSet
	suffix := flags.String("suffix", "lean", "path element added to each go_package for the lean package")
	leanpb := flags.Bool("leanpb", false, "also write P/leanpb, converting between protoc-gen-go's types and lean's")
	protogen.Options{ParamFunc: flags.Set}.Run(func(plugin *protogen.Plugin) error {
		plugin.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
		return gen.Generate(plugin, gen.Options{Suffix: *suffix, Converters: *leanpb})
	})
}
