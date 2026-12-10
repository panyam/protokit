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

package common

import (
	"github.com/panyam/protokit/golang/gotypes"
	"github.com/panyam/protokit/graph"
	"github.com/panyam/protokit/wellknown"
	"google.golang.org/protobuf/compiler/protogen"
)

// WellKnownTypes maps well-known proto messages to the Go types the generators emit for them.
// It starts with google.protobuf.Timestamp as time.Time and google.protobuf.Any as []byte.
// Register more mappings before generating. A field whose message is registered gets
// TargetType as its Go type. The generators don't read ImportPath yet. They add the time
// import themselves, so a mapping to a type from another package needs its import added too.
var WellKnownTypes = newWellKnownTypes()

func newWellKnownTypes() *wellknown.Registry {
	r := wellknown.NewRegistry()
	r.Register("google.protobuf.Timestamp", "time.Time", "time", false)
	r.Register("google.protobuf.Any", "[]byte", "", true)
	return r
}

// GetWellKnownTypeMapping returns msg's mapping in WellKnownTypes. A nil msg has no mapping.
func GetWellKnownTypeMapping(msg *protogen.Message) (wellknown.TypeMapping, bool) {
	if msg == nil {
		return wellknown.TypeMapping{}, false
	}
	return WellKnownTypes.GetByMessage(msg)
}

// StructNameFunc names the Go struct generated for a target message.
type StructNameFunc = graph.StructNameFunc

// ProtoFieldToGoType returns the Go type dal writes for field. A message-typed field names the
// struct generated for its target when index pairs it with one, and structNameFunc's name
// otherwise. Enums are qualified with sourcePkgName. WellKnownTypes maps the well-known types.
func ProtoFieldToGoType(field *protogen.Field, structNameFunc StructNameFunc, sourcePkgName string, index *graph.Index) string {
	return gotypes.FieldType(field, gotypes.Options{
		EnumPackage: sourcePkgName,
		WellKnown:   WellKnownTypes,
		MessageType: func(msg *protogen.Message) string {
			if index != nil {
				if target := index.LookupTarget(msg); target != nil {
					return index.StructName(target)
				}
			}
			return structNameFunc(msg)
		},
	})
}
