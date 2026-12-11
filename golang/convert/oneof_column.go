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

package convert

import (
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// OneofColumn is a target field that stores a whole source oneof, such as a GORM column named
// move_type for the oneof move_type. A generator writes the set member into it and reads it
// back, so the oneof survives a round trip without a column per member.
type OneofColumn struct {
	// TargetField is the target struct's Go field, e.g. "MoveType".
	TargetField string
	// OneofField is the source message's Go field for the oneof, e.g. "MoveType".
	OneofField string
}

// MatchOneofColumn returns the source oneof that target stores, or nil. target matches when its
// proto name equals a real oneof's name in source and it is bytes or google.protobuf.Any, the
// types a generator stores as a byte slice. A synthetic oneof from proto3 optional never
// matches.
func MatchOneofColumn(source *protogen.Message, target *protogen.Field) *protogen.Oneof {
	if source == nil || target == nil || target.Desc.IsList() || target.Desc.IsMap() {
		return nil
	}
	isBytes := target.Desc.Kind() == protoreflect.BytesKind
	isAny := target.Message != nil && target.Message.Desc.FullName() == "google.protobuf.Any"
	if !isBytes && !isAny {
		return nil
	}
	for _, o := range source.Oneofs {
		if !o.Desc.IsSynthetic() && o.Desc.Name() == target.Desc.Name() {
			return o
		}
	}
	return nil
}
