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

// Package gen writes lean Go code for proto files: plain structs and enums named as
// protoc-gen-go names them, in a sibling Go package, with wire encoding that imports only
// github.com/panyam/protokit/rt.
//
// A message marked (protokit.core.v1.message).value embeds by value: a field of its type is T
// and a repeated one is []T. Other messages stay pointers, and so does a field marked
// (protokit.core.v1.field).nullable. A proto3 optional scalar is a pointer, as in
// protoc-gen-go. Unknown fields are dropped on decode, unless the message sets keep_unknown.
package gen

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/panyam/protokit/check"
	"github.com/panyam/protokit/core"
	"github.com/panyam/protokit/golang/gotypes"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Options configures Generate.
type Options struct {
	// Suffix is the path element added to a file's go_package to get its lean package: lean
	// turns github.com/x/geom into github.com/x/geom/lean. Empty means "lean".
	Suffix string

	// Converters also writes P/leanpb, with XToLean and XFromLean for each message X, converting
	// between protoc-gen-go's types and lean's. It imports protobuf, so only code at the edges
	// should use it.
	Converters bool
}

// Generate writes one .lean.go file for each file the request asks to generate. It writes
// nothing and returns an error when Validate finds a problem.
func Generate(plugin *protogen.Plugin, opts Options) error {
	if opts.Suffix == "" {
		opts.Suffix = "lean"
	}
	var files []*protogen.File
	for _, f := range plugin.Files {
		if f.Generate {
			files = append(files, f)
		}
	}
	if err := Validate(files); err != nil {
		return err
	}
	for _, f := range files {
		g := &fileGen{opts: opts, file: f}
		g.out = plugin.NewGeneratedFile(g.filename(), g.importPath(f.GoImportPath))
		g.generate()
		if opts.Converters {
			c := convGen{&fileGen{opts: opts, file: f}}
			c.out = plugin.NewGeneratedFile(c.convFilename(), c.convImportPath(f.GoImportPath))
			c.generate()
		}
	}
	return nil
}

// Validate reports what lean can't generate for files yet, all at once:
//   - value fields that loop back to their own message, which would give a struct of infinite
//     size (see check.ValueCycles)
//   - fields of a google.protobuf type such as Timestamp, which lean doesn't map yet
//   - fields or oneofs whose Go name is one of lean's methods (see methodNames)
func Validate(files []*protogen.File) error {
	var errs []error
	// A oneof member sits behind the oneof's interface, a pointer, so it can't make a struct
	// hold itself. A flat oneof's members sit in the struct, so they can.
	embeds := func(f *protogen.Field) bool {
		return core.EmbedsValue(f) && (!isMember(f) || core.IsFlat(f.Oneof))
	}
	for _, c := range check.ValueCycles(files, embeds) {
		errs = append(errs, fmt.Errorf("value fields loop, so the struct would hold itself: %s (mark a field nullable to break it)", c))
	}
	for _, f := range files {
		for _, m := range allMessages(f.Messages) {
			for _, name := range structFields(m) {
				if methodNames[name.goName] {
					errs = append(errs, fmt.Errorf("%s: its Go name %s is also a lean method (rename the field)", name.full, name.goName))
				}
			}
			for _, fd := range m.Fields {
				msg := fd.Message
				if fd.Desc.IsMap() {
					msg = fd.Message.Fields[1].Message
				}
				if msg != nil && msg.Desc.ParentFile().Package() == "google.protobuf" {
					errs = append(errs, fmt.Errorf("%s: lean doesn't map well-known type %s yet", fd.Desc.FullName(), msg.Desc.FullName()))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// methodNames are the methods lean writes on every message struct. protoc-gen-go already keeps
// a field from being named Marshal or Unmarshal, and lean checks the rest.
var methodNames = map[string]bool{
	"ProtoSize": true, "Marshal": true, "MarshalAppend": true, "Unmarshal": true,
	"UnmarshalMerge": true, "Clone": true, "Equal": true,
}

type structField struct {
	full   protoreflect.FullName
	goName string
}

// structFields lists the exported fields of m's lean struct: each field outside a oneof, each
// oneof's own field, and the members of a flat oneof, which sit in the struct.
func structFields(m *protogen.Message) []structField {
	var out []structField
	for _, o := range m.Oneofs {
		if !o.Desc.IsSynthetic() {
			out = append(out, structField{o.Desc.FullName(), o.GoName})
		}
	}
	for _, f := range m.Fields {
		if !isMember(f) || core.IsFlat(f.Oneof) {
			out = append(out, structField{f.Desc.FullName(), f.GoName})
		}
	}
	return out
}

type fileGen struct {
	opts Options
	file *protogen.File
	out  *protogen.GeneratedFile
}

// importPath maps a protoc-gen-go import path to its lean package.
func (g *fileGen) importPath(p protogen.GoImportPath) protogen.GoImportPath {
	return protogen.GoImportPath(string(p) + "/" + g.opts.Suffix)
}

// filename puts the output in a Suffix directory beside where protoc-gen-go writes its file.
func (g *fileGen) filename() string {
	prefix := g.file.GeneratedFilenamePrefix
	return path.Join(path.Dir(prefix), g.opts.Suffix, path.Base(prefix)) + ".lean.go"
}

func (g *fileGen) ident(id protogen.GoIdent) string {
	return g.out.QualifiedGoIdent(protogen.GoIdent{GoName: id.GoName, GoImportPath: g.importPath(id.GoImportPath)})
}

func (g *fileGen) generate() {
	g.out.P("// Code generated by protoc-gen-lean. DO NOT EDIT.")
	g.out.P("// source: ", g.file.Desc.Path())
	g.out.P()
	g.out.P("package ", g.file.GoPackageName)
	g.out.P()
	for _, e := range allEnums(g.file) {
		g.enum(e)
	}
	for _, m := range allMessages(g.file.Messages) {
		g.message(m)
		g.codec(m)
		g.unmarshal(m)
		g.cloneEqual(m)
	}
}

// allMessages lists messages depth first, parents before their nested messages, without the
// entry messages protoc makes for map fields.
func allMessages(ms []*protogen.Message) []*protogen.Message {
	var out []*protogen.Message
	for _, m := range ms {
		if m.Desc.IsMapEntry() {
			continue
		}
		out = append(out, m)
		out = append(out, allMessages(m.Messages)...)
	}
	return out
}

func allEnums(f *protogen.File) []*protogen.Enum {
	out := append([]*protogen.Enum(nil), f.Enums...)
	for _, m := range allMessages(f.Messages) {
		out = append(out, m.Enums...)
	}
	return out
}

func comment(c protogen.Comments) string {
	return strings.TrimSuffix(c.String(), "\n")
}

// fieldType is a field's Go type in the struct.
func (g *fileGen) fieldType(f *protogen.Field) string {
	if f.Message != nil && !f.Desc.IsMap() {
		t := g.ident(f.Message.GoIdent)
		switch {
		case f.Desc.IsList() && core.IsValue(f.Message):
			return "[]" + t
		case f.Desc.IsList():
			return "[]*" + t
		case core.EmbedsValue(f):
			return t
		default:
			return "*" + t
		}
	}
	t := gotypes.FieldType(f, gotypes.Options{
		MessageType: func(m *protogen.Message) string {
			if core.IsValue(m) {
				return g.ident(m.GoIdent)
			}
			return "*" + g.ident(m.GoIdent)
		},
		EnumType: func(e *protogen.Enum) string { return g.ident(e.GoIdent) },
	})
	if f.Desc.HasOptionalKeyword() {
		return "*" + t
	}
	return t
}

func (g *fileGen) message(m *protogen.Message) {
	if c := comment(m.Comments.Leading); c != "" {
		g.out.P(c)
	}
	g.out.P("type ", m.GoIdent.GoName, " struct {")
	for _, f := range m.Fields {
		if isMember(f) {
			if f == f.Oneof.Fields[0] {
				if c := comment(f.Oneof.Comments.Leading); c != "" {
					g.out.P(c)
				}
				if core.IsFlat(f.Oneof) {
					g.flatFields(f.Oneof)
				} else {
					g.out.P(f.Oneof.GoName, " ", ifaceName(f.Oneof))
				}
			}
			continue
		}
		if c := comment(f.Comments.Leading); c != "" {
			g.out.P(c)
		}
		g.out.P(f.GoName, " ", g.fieldType(f))
	}
	if core.KeepsUnknown(m) {
		g.out.P()
		g.out.P("// unknownFields holds fields this build doesn't know, written back on encode.")
		g.out.P("unknownFields []byte")
	}
	g.out.P("}")
	g.out.P()
	g.oneofTypes(m)
}

func (g *fileGen) enum(e *protogen.Enum) {
	name := e.GoIdent.GoName
	if c := comment(e.Comments.Leading); c != "" {
		g.out.P(c)
	}
	g.out.P("type ", name, " int32")
	g.out.P()
	g.out.P("const (")
	for _, v := range e.Values {
		if c := comment(v.Comments.Leading); c != "" {
			g.out.P(c)
		}
		g.out.P(v.GoIdent.GoName, " ", name, " = ", v.Desc.Number())
	}
	g.out.P(")")
	g.out.P()
	g.out.P("// ", name, "_name maps each number to its first declared name.")
	g.out.P("var ", name, "_name = map[int32]string{")
	seen := map[int32]bool{}
	for _, v := range e.Values {
		n := int32(v.Desc.Number())
		if seen[n] {
			continue
		}
		seen[n] = true
		g.out.P(n, ": ", `"`, v.Desc.Name(), `",`)
	}
	g.out.P("}")
	g.out.P()
	g.out.P("// ", name, "_value maps each name to its number.")
	g.out.P("var ", name, "_value = map[string]int32{")
	for _, v := range e.Values {
		g.out.P(`"`, v.Desc.Name(), `": `, v.Desc.Number(), ",")
	}
	g.out.P("}")
	g.out.P()
	strconv := protogen.GoImportPath("strconv")
	g.out.P("// String returns the value's name, or its number for a value this build doesn't know.")
	g.out.P("func (x ", name, ") String() string {")
	g.out.P("if s, ok := ", name, "_name[int32(x)]; ok {")
	g.out.P("return s")
	g.out.P("}")
	g.out.P("return ", g.out.QualifiedGoIdent(strconv.Ident("Itoa")), "(int(x))")
	g.out.P("}")
	g.out.P()
}
