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


// Package core reads the protokit.core.v1 annotations, which describe the data itself rather
// than one generator's output.
package core

import (
	corev1 "github.com/panyam/protokit/protos/gen/protokit/core/v1"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// IsValue reports whether msg embeds by value, so a field of its type is T and a repeated one
// is []T. The message's own value option decides when set. Otherwise its file's value_default
// decides, and a file without one gives false. Map entry messages are never values.
func IsValue(msg *protogen.Message) bool {
	if msg == nil || msg.Desc.IsMapEntry() {
		return false
	}
	if opts, ok := msg.Desc.Options().(*descriptorpb.MessageOptions); ok && opts != nil {
		if m, ok := proto.GetExtension(opts, corev1.E_Message).(*corev1.MessageOptions); ok && m != nil && m.Value != nil {
			return *m.Value
		}
	}
	if opts, ok := msg.Desc.ParentFile().Options().(*descriptorpb.FileOptions); ok && opts != nil {
		if f, ok := proto.GetExtension(opts, corev1.E_File).(*corev1.FileOptions); ok && f != nil {
			return f.ValueDefault
		}
	}
	return false
}

// IsNullable reports whether field keeps a pointer even when its message is a value.
func IsNullable(field *protogen.Field) bool {
	if field == nil {
		return false
	}
	if opts, ok := field.Desc.Options().(*descriptorpb.FieldOptions); ok && opts != nil {
		if f, ok := proto.GetExtension(opts, corev1.E_Field).(*corev1.FieldOptions); ok && f != nil {
			return f.Nullable
		}
	}
	return false
}

// EmbedsValue reports whether field holds its message by value in a single struct field: a
// singular message field whose message IsValue and which isn't nullable. Repeated and map
// fields don't count, since a slice or map holds its elements behind a pointer.
func EmbedsValue(field *protogen.Field) bool {
	if field == nil || field.Message == nil || field.Desc.IsList() || field.Desc.IsMap() {
		return false
	}
	return IsValue(field.Message) && !IsNullable(field)
}

// KeepsUnknown reports whether msg sets keep_unknown, so a generator that drops unknown fields
// by default keeps them for this message.
func KeepsUnknown(msg *protogen.Message) bool {
	if msg == nil {
		return false
	}
	if opts, ok := msg.Desc.Options().(*descriptorpb.MessageOptions); ok && opts != nil {
		if m, ok := proto.GetExtension(opts, corev1.E_Message).(*corev1.MessageOptions); ok && m != nil {
			return m.KeepUnknown
		}
	}
	return false
}

// IsFlat reports whether oneof sets flat, so a generator that supports it holds every member in
// its own struct field beside a kind field, instead of an interface holding one wrapper. A nil
// oneof, or a synthetic one from a proto3 optional field, gives false.
func IsFlat(oneof *protogen.Oneof) bool {
	if oneof == nil || oneof.Desc.IsSynthetic() {
		return false
	}
	if opts, ok := oneof.Desc.Options().(*descriptorpb.OneofOptions); ok && opts != nil {
		if o, ok := proto.GetExtension(opts, corev1.E_Oneof).(*corev1.OneofOptions); ok && o != nil {
			return o.Flat
		}
	}
	return false
}

// SnakeWords returns the snake_words that file's proto package declares, for a generator that
// turns proto names into snake_case with names.SnakeCaser. Any file in the package can declare
// words, and they apply to the whole package, so SnakeWords looks through every file plugin
// has. A file in the package that the request doesn't hold isn't seen. buf generate sends every
// file of a module, so this matters only for protoc runs that name a subset of the files.
//
// Words come back once each, in file order and then declaration order. SnakeWords doesn't
// validate them: a generator that takes words from users checks them the way names.Words does.
func SnakeWords(plugin *protogen.Plugin, file *protogen.File) []string {
	if plugin == nil || file == nil {
		return nil
	}
	pkg := file.Desc.Package()
	var words []string
	seen := map[string]bool{}
	for _, f := range plugin.Files {
		if f.Desc.Package() != pkg {
			continue
		}
		opts, ok := f.Desc.Options().(*descriptorpb.FileOptions)
		if !ok || opts == nil {
			continue
		}
		fo, ok := proto.GetExtension(opts, corev1.E_File).(*corev1.FileOptions)
		if !ok || fo == nil {
			continue
		}
		for _, w := range fo.SnakeWords {
			if !seen[w] {
				seen[w] = true
				words = append(words, w)
			}
		}
	}
	return words
}
