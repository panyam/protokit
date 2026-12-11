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

package gen

import (
	"github.com/panyam/protokit/core"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var bytesPkg = protogen.GoImportPath("bytes")

// deep reports whether copying a value of message m with = would share memory with the
// original: m holds a slice, map, pointer, bytes or kept unknown fields, directly or through a
// value field. Value fields can't loop, since Validate rejects that, so the walk ends.
func deep(m *protogen.Message) bool {
	if core.KeepsUnknown(m) || len(realOneofs(m)) > 0 {
		return true
	}
	for _, f := range m.Fields {
		switch {
		case f.Desc.IsList(), f.Desc.IsMap(), f.Desc.HasOptionalKeyword(), f.Desc.Kind() == protoreflect.BytesKind:
			return true
		case f.Message != nil && !core.EmbedsValue(f):
			return true
		case f.Message != nil && deep(f.Message):
			return true
		}
	}
	return false
}

func (g *fileGen) cloneEqual(m *protogen.Message) {
	name := m.GoIdent.GoName
	g.out.P("// Clone returns a deep copy of m, sharing no memory with it. A nil m gives nil.")
	g.out.P("func (m *", name, ") Clone() *", name, " {")
	g.out.P("if m == nil {")
	g.out.P("return nil")
	g.out.P("}")
	g.out.P("c := *m")
	for _, f := range m.Fields {
		if !isMember(f) {
			g.cloneField(f)
		}
	}
	for _, o := range realOneofs(m) {
		g.cloneOneof(o)
	}
	if core.KeepsUnknown(m) {
		g.out.P("c.unknownFields = append([]byte(nil), m.unknownFields...)")
	}
	g.out.P("return &c")
	g.out.P("}")
	g.out.P()

	g.out.P("// Equal reports whether m and o hold the same values, kept unknown fields included. Two")
	g.out.P("// nils are equal, and nil differs from an empty message, as unset differs from set. As in")
	g.out.P("// proto.Equal, a NaN equals another NaN.")
	g.out.P("func (m *", name, ") Equal(o *", name, ") bool {")
	g.out.P("if m == nil || o == nil {")
	g.out.P("return m == o")
	g.out.P("}")
	for _, f := range m.Fields {
		if !isMember(f) {
			g.equalField(f)
		}
	}
	for _, o := range realOneofs(m) {
		g.equalOneof(o)
	}
	if core.KeepsUnknown(m) {
		g.out.P("if !", g.out.QualifiedGoIdent(bytesPkg.Ident("Equal")), "(m.unknownFields, o.unknownFields) {")
		g.out.P("return false")
		g.out.P("}")
	}
	g.out.P("return true")
	g.out.P("}")
	g.out.P()
}

func (g *fileGen) cloneField(f *protogen.Field) {
	fv, cv := "m."+f.GoName, "c."+f.GoName
	switch {
	case f.Desc.IsMap():
		val := f.Message.Fields[1]
		g.out.P("if ", fv, " != nil {")
		g.out.P(cv, " = make(", g.fieldType(f), ", len(", fv, "))")
		g.out.P("for k, v := range ", fv, " {")
		switch {
		case val.Message != nil && core.IsValue(val.Message) && deep(val.Message):
			g.out.P(cv, "[k] = *v.Clone()")
		case val.Message != nil && !core.IsValue(val.Message):
			g.out.P(cv, "[k] = v.Clone()")
		case val.Desc.Kind() == protoreflect.BytesKind:
			g.out.P(cv, "[k] = append([]byte(nil), v...)")
		default:
			g.out.P(cv, "[k] = v")
		}
		g.out.P("}")
		g.out.P("}")
	case f.Desc.IsList():
		g.out.P("if ", fv, " != nil {")
		g.out.P(cv, " = make(", g.fieldType(f), ", len(", fv, "))")
		switch {
		case f.Message != nil && core.IsValue(f.Message) && deep(f.Message):
			g.out.P("for i := range ", fv, " {")
			g.out.P(cv, "[i] = *", fv, "[i].Clone()")
			g.out.P("}")
		case f.Message != nil && !core.IsValue(f.Message):
			g.out.P("for i, v := range ", fv, " {")
			g.out.P(cv, "[i] = v.Clone()")
			g.out.P("}")
		case f.Desc.Kind() == protoreflect.BytesKind:
			g.out.P("for i, v := range ", fv, " {")
			g.out.P(cv, "[i] = append([]byte(nil), v...)")
			g.out.P("}")
		default:
			g.out.P("copy(", cv, ", ", fv, ")")
		}
		g.out.P("}")
	case f.Message != nil && core.EmbedsValue(f):
		if deep(f.Message) {
			g.out.P(cv, " = *", fv, ".Clone()")
		}
	case f.Message != nil:
		g.out.P(cv, " = ", fv, ".Clone()")
	case f.Desc.HasOptionalKeyword():
		g.out.P("if ", fv, " != nil {")
		g.out.P("v := *", fv)
		g.out.P(cv, " = &v")
		g.out.P("}")
	case f.Desc.Kind() == protoreflect.BytesKind:
		g.out.P("if ", fv, " != nil {")
		g.out.P(cv, " = append([]byte{}, ", fv, "...)")
		g.out.P("}")
	}
}

func (g *fileGen) equalField(f *protogen.Field) {
	fv, ov := "m."+f.GoName, "o."+f.GoName
	beq := func() string { return g.out.QualifiedGoIdent(bytesPkg.Ident("Equal")) }
	elemEq := func(a, b string, kind protoreflect.Kind, msg *protogen.Message) string {
		switch {
		case msg != nil:
			return a + ".Equal(" + b + ")"
		case kind == protoreflect.BytesKind:
			return beq() + "(" + a + ", " + b + ")"
		case kind == protoreflect.FloatKind || kind == protoreflect.DoubleKind:
			return "(" + a + " == " + b + " || (" + a + " != " + a + " && " + b + " != " + b + "))"
		default:
			return a + " == " + b
		}
	}
	fail := func(cond string) {
		g.out.P("if ", cond, " {")
		g.out.P("return false")
		g.out.P("}")
	}
	switch {
	case f.Desc.IsMap():
		val := f.Message.Fields[1]
		fail("len(" + fv + ") != len(" + ov + ")")
		g.out.P("for k, v := range ", fv, " {")
		g.out.P("w, ok := ", ov, "[k]")
		if val.Message != nil && core.IsValue(val.Message) {
			fail("!ok || !(&v).Equal(&w)")
		} else {
			fail("!ok || !(" + elemEq("v", "w", val.Desc.Kind(), val.Message) + ")")
		}
		g.out.P("}")
	case f.Desc.IsList():
		fail("len(" + fv + ") != len(" + ov + ")")
		g.out.P("for i := range ", fv, " {")
		if f.Message != nil && core.IsValue(f.Message) {
			fail("!(&" + fv + "[i]).Equal(&" + ov + "[i])")
		} else {
			fail("!(" + elemEq(fv+"[i]", ov+"[i]", f.Desc.Kind(), f.Message) + ")")
		}
		g.out.P("}")
	case f.Message != nil && core.EmbedsValue(f):
		fail("!(&" + fv + ").Equal(&" + ov + ")")
	case f.Message != nil:
		fail("!" + fv + ".Equal(" + ov + ")")
	case f.Desc.HasOptionalKeyword():
		fail("(" + fv + " == nil) != (" + ov + " == nil) || (" + fv + " != nil && !(" + elemEq("*"+fv, "*"+ov, f.Desc.Kind(), nil) + "))")
	default:
		fail("!(" + elemEq(fv, ov, f.Desc.Kind(), nil) + ")")
	}
}
