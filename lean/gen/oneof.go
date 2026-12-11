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

// Oneofs follow protoc-gen-go: the struct holds one interface field per oneof, and each member
// is a wrapper type holding that member's value. Only one member exists at a time, so setting a
// member allocates its wrapper. A flat oneof (flat.go) doesn't.

// isMember reports whether f belongs to a real oneof. proto3 optional fields sit in synthetic
// oneofs and stay plain pointer fields.
func isMember(f *protogen.Field) bool {
	return f.Oneof != nil && !f.Oneof.Desc.IsSynthetic()
}

func ifaceName(o *protogen.Oneof) string { return "is" + o.GoIdent.GoName }

// realOneofs lists m's oneofs that aren't synthetic.
func realOneofs(m *protogen.Message) []*protogen.Oneof {
	var out []*protogen.Oneof
	for _, o := range m.Oneofs {
		if !o.Desc.IsSynthetic() {
			out = append(out, o)
		}
	}
	return out
}

// oneofTypes writes each oneof's interface and its member wrapper types.
func (g *fileGen) oneofTypes(m *protogen.Message) {
	for _, o := range realOneofs(m) {
		if core.IsFlat(o) {
			g.flatTypes(m, o)
			continue
		}
		iface := ifaceName(o)
		g.out.P("// ", iface, " is any one member of ", m.GoIdent.GoName, ".", o.GoName, ".")
		g.out.P("type ", iface, " interface {")
		g.out.P(iface, "()")
		g.out.P("}")
		g.out.P()
		for _, f := range o.Fields {
			w := f.GoIdent.GoName
			g.out.P("// ", w, " sets ", m.GoIdent.GoName, ".", o.GoName, " to its ", f.Desc.Name(), " member.")
			g.out.P("type ", w, " struct {")
			g.out.P(f.GoName, " ", g.fieldType(f))
			g.out.P("}")
			g.out.P()
			g.out.P("func (*", w, ") ", iface, "() {}")
			g.out.P()
		}
	}
}

// memberWire describes how one member's value is held: x is the wrapper variable.
func (g *fileGen) memberSize(f *protogen.Field, x string) {
	ts := tagSize(f.Desc.Number())
	v := x + "." + f.GoName
	if f.Message != nil {
		g.out.P("n += ", ts, " + ", g.rt("SizeBytes"), "(", msgSizeExpr(v, core.EmbedsValue(f)), ")")
		return
	}
	g.out.P("n += ", ts, " + ", g.wireFor(f.Desc.Kind()).size(v))
}

func (g *fileGen) memberAppend(f *protogen.Field, x string) {
	num := f.Desc.Number()
	v := x + "." + f.GoName
	if f.Message != nil {
		isValue := core.EmbedsValue(f)
		g.out.P("b = append(b, ", tagBytes(num, "BytesType"), ")")
		g.out.P("b = ", g.rt("AppendVarint"), "(b, uint64(", msgSizeExpr(v, isValue), "))")
		g.out.P("b = ", msgAppendExpr(v, isValue))
		return
	}
	w := g.wireFor(f.Desc.Kind())
	g.out.P("b = append(b, ", tagBytes(num, w.typ), ")")
	g.out.P("b = ", w.app(v))
}

// sizeMember and appendMember write a set member, even at its zero value: protobuf counts a set
// oneof member as present.
func (g *fileGen) sizeMember(f *protogen.Field) {
	if isFlatMember(f) {
		g.flatSize(f)
		return
	}
	x := "x"
	if f.Message == nil && g.wireFor(f.Desc.Kind()).fixed > 0 {
		x = "_" // a fixed-width size doesn't read the value
	}
	g.out.P("if ", x, ", ok := m.", f.Oneof.GoName, ".(*", f.GoIdent.GoName, "); ok {")
	g.memberSize(f, "x")
	g.out.P("}")
}

func (g *fileGen) appendMember(f *protogen.Field) {
	if isFlatMember(f) {
		g.flatAppend(f)
		return
	}
	g.out.P("if x, ok := m.", f.Oneof.GoName, ".(*", f.GoIdent.GoName, "); ok {")
	g.memberAppend(f, "x")
	g.out.P("}")
}

// decodeMember sets the member, replacing any other. A message member that is already set
// merges, as protobuf merges a message field that appears twice.
func (g *fileGen) decodeMember(f *protogen.Field) {
	if isFlatMember(f) {
		g.flatDecode(f)
		return
	}
	field := "m." + f.Oneof.GoName
	w := f.GoIdent.GoName
	if f.Message != nil {
		isValue := core.EmbedsValue(f)
		g.out.P("if typ == ", g.rt("BytesType"), " {")
		g.out.P("w, ok := ", field, ".(*", w, ")")
		g.out.P("if !ok {")
		g.out.P("w = &", w, "{}")
		g.out.P(field, " = w")
		g.out.P("}")
		if isValue {
			g.readMessage("(&w." + f.GoName + ")")
		} else {
			g.out.P("if w.", f.GoName, " == nil {")
			g.out.P("w.", f.GoName, " = &", g.ident(f.Message.GoIdent), "{}")
			g.out.P("}")
			g.readMessage("w." + f.GoName)
		}
		g.out.P("continue")
		g.out.P("}")
		return
	}
	stmts, wt := g.readExpr(f.Desc.Kind(), "e", g.elemType(f))
	g.out.P("if typ == ", g.rt(wt), " {")
	g.out.P("var e ", g.elemType(f))
	g.p(stmts)
	g.out.P(field, " = &", w, "{", f.GoName, ": e}")
	g.out.P("continue")
	g.out.P("}")
}

// cloneOneof copies the set member into a new wrapper.
func (g *fileGen) cloneOneof(o *protogen.Oneof) {
	if core.IsFlat(o) {
		g.flatClone(o)
		return
	}
	g.out.P("switch x := m.", o.GoName, ".(type) {")
	for _, f := range o.Fields {
		g.out.P("case *", f.GoIdent.GoName, ":")
		g.out.P("c.", o.GoName, " = &", f.GoIdent.GoName, "{", f.GoName, ": ", memberClone(f, "x."+f.GoName), "}")
	}
	g.out.P("}")
}

// memberClone is a copy of member f's value v that shares no memory with it.
func memberClone(f *protogen.Field, v string) string {
	switch {
	case f.Message != nil && core.EmbedsValue(f) && deep(f.Message):
		return "*" + v + ".Clone()"
	case f.Message != nil && core.EmbedsValue(f):
		return v
	case f.Message != nil:
		return v + ".Clone()"
	case f.Desc.Kind() == protoreflect.BytesKind:
		return "append([]byte(nil), " + v + "...)"
	default:
		return v
	}
}

// equalOneof compares the set members: the same member, holding equal values.
func (g *fileGen) equalOneof(o *protogen.Oneof) {
	if core.IsFlat(o) {
		g.flatEqual(o)
		return
	}
	g.out.P("switch x := m.", o.GoName, ".(type) {")
	g.out.P("case nil:")
	g.out.P("if o.", o.GoName, " != nil {")
	g.out.P("return false")
	g.out.P("}")
	for _, f := range o.Fields {
		g.out.P("case *", f.GoIdent.GoName, ":")
		g.out.P("y, ok := o.", o.GoName, ".(*", f.GoIdent.GoName, ")")
		g.out.P("if !ok || !(", g.memberEqual(f, "x."+f.GoName, "y."+f.GoName), ") {")
		g.out.P("return false")
		g.out.P("}")
	}
	g.out.P("}")
}

// memberEqual reports in Go whether member f's values a and b are equal. a and b must be
// addressable, since a value message compares through its pointer method.
func (g *fileGen) memberEqual(f *protogen.Field, a, b string) string {
	switch {
	case f.Message != nil && core.EmbedsValue(f):
		return "(&" + a + ").Equal(&" + b + ")"
	case f.Message != nil:
		return a + ".Equal(" + b + ")"
	case f.Desc.Kind() == protoreflect.BytesKind:
		return g.out.QualifiedGoIdent(bytesPkg.Ident("Equal")) + "(" + a + ", " + b + ")"
	case f.Desc.Kind() == protoreflect.FloatKind || f.Desc.Kind() == protoreflect.DoubleKind:
		return "(" + a + " == " + b + " || (" + a + " != " + a + " && " + b + " != " + b + "))"
	default:
		return a + " == " + b
	}
}

// convOneof converts the set member to the other side's wrapper.
func (c convGen) convOneof(o *protogen.Oneof, dir string) {
	if core.IsFlat(o) {
		c.flatConv(o, dir)
		return
	}
	g := c.out
	src, dst := c.pbType, c.leanType
	if dir == "FromLean" {
		src, dst = c.leanType, c.pbType
	}
	g.P("switch x := src.", o.GoName, ".(type) {")
	for _, f := range o.Fields {
		g.P("case *", src(f.GoIdent), ":")
		g.P("dst.", o.GoName, " = &", dst(f.GoIdent), "{", f.GoName, ": ", c.member(f, "x."+f.GoName, dir), "}")
	}
	g.P("}")
}

// member converts member f's value v to the other side's type. It may write statements first,
// and returns the expression that holds the result.
func (c convGen) member(f *protogen.Field, v, dir string) string {
	if f.Message == nil {
		return c.scalar(f, v, dir)
	}
	isValue := core.EmbedsValue(f)
	switch {
	case dir == "ToLean" && isValue:
		c.out.P("var v ", c.leanType(f.Message.GoIdent))
		c.out.P("if ", v, " != nil {")
		c.out.P("v = *", c.conv(f.Message, dir), "(", v, ")")
		c.out.P("}")
		return "v"
	case dir == "FromLean" && isValue:
		return c.conv(f.Message, dir) + "(&" + v + ")"
	default:
		return c.conv(f.Message, dir) + "(" + v + ")"
	}
}
