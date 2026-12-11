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

// A flat oneof (core.IsFlat) is a tagged union: the struct holds a kind field named after the
// oneof, and one field per member. Encoding, Clone and Equal read only the member the kind
// names. The decoder zeroes every member when the kind changes, so a member set earlier doesn't
// keep its memory alive. Names follow protoc-gen-go's opaque API: the kind type is
// Msg_Oneof_case, and each member's constant is Msg_Member_case, equal to its field number.

func isFlatMember(f *protogen.Field) bool { return isMember(f) && core.IsFlat(f.Oneof) }

func caseType(o *protogen.Oneof) string { return o.GoIdent.GoName + "_case" }
func notSet(o *protogen.Oneof) string   { return o.GoIdent.GoName + "_not_set_case" }
func caseConst(f *protogen.Field) string {
	return f.GoIdent.GoName + "_case"
}
func clearName(o *protogen.Oneof) string { return "clear" + o.GoName }

// flatFields writes the struct fields of flat oneof o: the kind, then every member.
func (g *fileGen) flatFields(o *protogen.Oneof) {
	g.out.P("// ", o.GoName, " names the member of ", o.Desc.Name(), " that is set. Only that member's field")
	g.out.P("// counts: the others may hold values left from an earlier member.")
	g.out.P(o.GoName, " ", caseType(o))
	for _, f := range o.Fields {
		if c := comment(f.Comments.Leading); c != "" {
			g.out.P(c)
		}
		g.out.P(f.GoName, " ", g.fieldType(f))
	}
}

// flatTypes writes a flat oneof's kind type, its constants and the method that zeroes its
// members.
func (g *fileGen) flatTypes(m *protogen.Message, o *protogen.Oneof) {
	t := caseType(o)
	g.out.P("// ", t, " names the member set in ", m.GoIdent.GoName, ".", o.GoName, ". Each constant is the")
	g.out.P("// member's field number.")
	g.out.P("type ", t, " int32")
	g.out.P()
	g.out.P("const (")
	g.out.P(notSet(o), " ", t, " = 0")
	for _, f := range o.Fields {
		g.out.P(caseConst(f), " ", t, " = ", f.Desc.Number())
	}
	g.out.P(")")
	g.out.P()
	g.out.P("// ", clearName(o), " zeroes every member of ", o.GoName, ", so none holds on to memory.")
	g.out.P("func (m *", m.GoIdent.GoName, ") ", clearName(o), "() {")
	for _, f := range o.Fields {
		g.out.P("m.", f.GoName, " = ", g.zero(f))
	}
	g.out.P("}")
	g.out.P()
}

// zero is the zero value of member f's field.
func (g *fileGen) zero(f *protogen.Field) string {
	switch {
	case f.Message != nil && core.EmbedsValue(f):
		return g.ident(f.Message.GoIdent) + "{}"
	case f.Message != nil, f.Desc.Kind() == protoreflect.BytesKind:
		return "nil"
	case f.Desc.Kind() == protoreflect.StringKind:
		return `""`
	case f.Desc.Kind() == protoreflect.BoolKind:
		return "false"
	default:
		return "0"
	}
}

// flatSize and flatAppend write a member when the kind names it, even at its zero value:
// protobuf counts a set oneof member as present.
func (g *fileGen) flatSize(f *protogen.Field) {
	g.out.P("if m.", f.Oneof.GoName, " == ", caseConst(f), " {")
	g.memberSize(f, "m")
	g.out.P("}")
}

func (g *fileGen) flatAppend(f *protogen.Field) {
	g.out.P("if m.", f.Oneof.GoName, " == ", caseConst(f), " {")
	g.memberAppend(f, "m")
	g.out.P("}")
}

// flatSwitchTo makes f the set member. Moving from another member zeroes them all first, so a
// message member decoded after a different one starts empty, as protobuf replaces the old
// member, rather than merging into a value left from before.
func (g *fileGen) flatSwitchTo(f *protogen.Field) {
	k := "m." + f.Oneof.GoName
	g.out.P("if ", k, " != ", caseConst(f), " {")
	g.out.P("m.", clearName(f.Oneof), "()")
	g.out.P(k, " = ", caseConst(f))
	g.out.P("}")
}

// flatDecode reads a member into its field. A message member that is already set merges.
func (g *fileGen) flatDecode(f *protogen.Field) {
	v := "m." + f.GoName
	if f.Message != nil {
		g.out.P("if typ == ", g.rt("BytesType"), " {")
		g.flatSwitchTo(f)
		if core.EmbedsValue(f) {
			g.readMessage("(&" + v + ")")
		} else {
			g.out.P("if ", v, " == nil {")
			g.out.P(v, " = &", g.ident(f.Message.GoIdent), "{}")
			g.out.P("}")
			g.readMessage(v)
		}
		g.out.P("continue")
		g.out.P("}")
		return
	}
	stmts, wt := g.readExpr(f.Desc.Kind(), "e", g.elemType(f))
	g.out.P("if typ == ", g.rt(wt), " {")
	g.out.P("var e ", g.elemType(f))
	g.p(stmts)
	g.flatSwitchTo(f)
	g.out.P(v, " = e")
	g.out.P("continue")
	g.out.P("}")
}

// flatClone gives the clone only the set member, copied deep. c starts as a shallow copy of m,
// so the members are zeroed first and nothing stale is shared.
func (g *fileGen) flatClone(o *protogen.Oneof) {
	g.out.P("c.", clearName(o), "()")
	g.out.P("switch m.", o.GoName, " {")
	for _, f := range o.Fields {
		g.out.P("case ", caseConst(f), ":")
		g.out.P("c.", f.GoName, " = ", memberClone(f, "m."+f.GoName))
	}
	g.out.P("}")
}

// flatEqual compares the kinds, then the set member.
func (g *fileGen) flatEqual(o *protogen.Oneof) {
	g.out.P("if m.", o.GoName, " != o.", o.GoName, " {")
	g.out.P("return false")
	g.out.P("}")
	g.out.P("switch m.", o.GoName, " {")
	for _, f := range o.Fields {
		g.out.P("case ", caseConst(f), ":")
		g.out.P("if !(", g.memberEqual(f, "m."+f.GoName, "o."+f.GoName), ") {")
		g.out.P("return false")
		g.out.P("}")
	}
	g.out.P("}")
}

// flatConv converts between protoc-gen-go's wrapper and lean's kind and member field.
func (c convGen) flatConv(o *protogen.Oneof, dir string) {
	g := c.out
	kind := func(f *protogen.Field) string {
		return c.leanType(protogen.GoIdent{GoName: caseConst(f), GoImportPath: f.GoIdent.GoImportPath})
	}
	if dir == "ToLean" {
		g.P("switch x := src.", o.GoName, ".(type) {")
		for _, f := range o.Fields {
			g.P("case *", c.pbType(f.GoIdent), ":")
			g.P("dst.", o.GoName, " = ", kind(f))
			g.P("dst.", f.GoName, " = ", c.member(f, "x."+f.GoName, dir))
		}
		g.P("}")
		return
	}
	g.P("switch src.", o.GoName, " {")
	for _, f := range o.Fields {
		g.P("case ", kind(f), ":")
		g.P("dst.", o.GoName, " = &", c.pbType(f.GoIdent), "{", f.GoName, ": ", c.member(f, "src."+f.GoName, dir), "}")
	}
	g.P("}")
}
