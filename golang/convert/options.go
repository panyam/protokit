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

// Package convert builds the Go code that converts a field of one message into a field of
// another, such as an API message into the struct a generator writes for its storage shape.
//
// BuildFieldMapping looks at a source field and a target field and returns a FieldMapping: the
// conversion code each way, and how a template should render it (inline, a setter, a loop). The
// generator supplies its message index, well-known types and custom converters through Options.
//
// The code it emits calls helper functions in a package the generated file imports as
// "converters": TimestampToTime, TimeToTimestamp, TimestampToInt64, Int64ToTimestamp,
// MessageToAnyBytes, AnyBytesToMessage, MessageToAnyBytesConverter,
// AnyBytesToMessageConverter, AnyToBytes, BytesToAny and MustParseUint. The generator adds
// that import. dal uses github.com/panyam/protokit/dal/pkg/converters.
package convert

import (
	"github.com/panyam/protokit/graph"
	"github.com/panyam/protokit/wellknown"
	"google.golang.org/protobuf/compiler/protogen"
)

// Options carries what BuildFieldMapping needs from the generator.
type Options struct {
	// Index pairs source messages with their targets. A message field of the source converts
	// through the target its message pairs with, named by Index.StructName. Required.
	Index *graph.Index

	// HasConverter reports whether the generated code has a converter from the source message
	// with this short name to the target struct with this name. A nested message field without
	// one is skipped with a warning. Required.
	HasConverter func(sourceName, targetStruct string) bool

	// WellKnown maps messages such as google.protobuf.Timestamp to Go types. A target field of
	// a mapped type converts through a known conversion in place of a nested converter. Nil maps
	// none.
	WellKnown *wellknown.Registry

	// Custom returns conversion code a user configured for a target field, one expression each
	// way. Empty strings mean none, and so does a nil Custom.
	Custom func(target *protogen.Field, fieldName string) (toCode, fromCode string)
}

func lookupWellKnown(wk *wellknown.Registry, msg *protogen.Message) (wellknown.TypeMapping, bool) {
	if wk == nil || msg == nil {
		return wellknown.TypeMapping{}, false
	}
	return wk.GetByMessage(msg)
}
