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

// readExpr returns the Go statements that consume one value of kind k from b into a variable
// named dst of Go type goType, plus the rt wire type that carries it. The statements return
// rt.ParseError on malformed input and leave b just past the value.
func (g *fileGen) readExpr(k protoreflect.Kind, dst, goType string) (stmts []string, wireType string) {
	perr := "return " + g.rt("ParseError") + "(l)"
	varint := func(conv string) ([]string, string) {
		return []string{
			"x, l := " + g.rt("ConsumeVarint") + "(b)",
			"if l < 0 {", perr, "}",
			dst + " = " + conv,
			"b = b[l:]",
		}, "VarintType"
	}
	fixed32 := func(conv string) ([]string, string) {
		return []string{
			"x, l := " + g.rt("ConsumeFixed32") + "(b)",
			"if l < 0 {", perr, "}",
			dst + " = " + conv,
			"b = b[l:]",
		}, "Fixed32Type"
	}
	fixed64 := func(conv string) ([]string, string) {
		return []string{
			"x, l := " + g.rt("ConsumeFixed64") + "(b)",
			"if l < 0 {", perr, "}",
			dst + " = " + conv,
			"b = b[l:]",
		}, "Fixed64Type"
	}
	switch k {
	case protoreflect.BoolKind:
		return varint(g.rt("DecodeBool") + "(x)")
	case protoreflect.EnumKind:
		return varint(goType + "(" + g.rt("DecodeInt32") + "(x))")
	case protoreflect.Int32Kind:
		return varint(g.rt("DecodeInt32") + "(x)")
	case protoreflect.Int64Kind:
		return varint(g.rt("DecodeInt64") + "(x)")
	case protoreflect.Uint32Kind:
		return varint(g.rt("DecodeUint32") + "(x)")
	case protoreflect.Uint64Kind:
		return varint("x")
	case protoreflect.Sint32Kind:
		return varint(g.rt("DecodeZigZag32") + "(x)")
	case protoreflect.Sint64Kind:
		return varint(g.rt("DecodeZigZag") + "(x)")
	case protoreflect.Fixed32Kind:
		return fixed32("x")
	case protoreflect.Sfixed32Kind:
		return fixed32(g.rt("DecodeSfixed32") + "(x)")
	case protoreflect.FloatKind:
		return fixed32(g.math("Float32frombits") + "(x)")
	case protoreflect.Fixed64Kind:
		return fixed64("x")
	case protoreflect.Sfixed64Kind:
		return fixed64(g.rt("DecodeInt64") + "(x)")
	case protoreflect.DoubleKind:
		return fixed64(g.math("Float64frombits") + "(x)")
	case protoreflect.StringKind:
		return []string{
			"x, l := " + g.rt("ConsumeString") + "(b)",
			"if l < 0 {", perr, "}",
			dst + " = x",
			"b = b[l:]",
		}, "BytesType"
	case protoreflect.BytesKind:
		return []string{
			"x, l := " + g.rt("ConsumeBytes") + "(b)",
			"if l < 0 {", perr, "}",
			dst + " = append([]byte(nil), x...)",
			"b = b[l:]",
		}, "BytesType"
	}
	panic("lean: no decoder for kind " + k.String())
}

func (g *fileGen) p(lines []string) {
	for _, l := range lines {
		g.out.P(l)
	}
}

// elemType is the Go type of one element of a repeated scalar or enum field.
func (g *fileGen) elemType(f *protogen.Field) string {
	if f.Enum != nil {
		return g.ident(f.Enum.GoIdent)
	}
	return goScalar(f.Desc.Kind())
}

func goScalar(k protoreflect.Kind) string {
	switch k {
	case protoreflect.BoolKind:
		return "bool"
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return "int32"
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return "int64"
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "uint32"
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "uint64"
	case protoreflect.FloatKind:
		return "float32"
	case protoreflect.DoubleKind:
		return "float64"
	case protoreflect.StringKind:
		return "string"
	case protoreflect.BytesKind:
		return "[]byte"
	}
	panic("lean: no Go type for kind " + k.String())
}

func (g *fileGen) unmarshal(m *protogen.Message) {
	name := m.GoIdent.GoName
	keep := core.KeepsUnknown(m)
	g.out.P("// Unmarshal replaces m with the message encoded in b. Fields this build doesn't know are")
	if keep {
		g.out.P("// kept and written back by MarshalAppend.")
	} else {
		g.out.P("// dropped. Strings and bytes are copied, so m doesn't hold on to b.")
	}
	g.out.P("func (m *", name, ") Unmarshal(b []byte) error {")
	g.out.P("*m = ", name, "{}")
	g.out.P("return m.UnmarshalMerge(b)")
	g.out.P("}")
	g.out.P()
	g.out.P("// UnmarshalMerge decodes b into m on top of what m holds: scalars are replaced, repeated")
	g.out.P("// fields appended, and message fields merged, as protobuf merges.")
	g.out.P("func (m *", name, ") UnmarshalMerge(b []byte) error {")
	g.out.P("for len(b) > 0 {")
	g.out.P("num, typ, l := ", g.rt("ConsumeTag"), "(b)")
	g.out.P("if l < 0 {")
	g.out.P("return ", g.rt("ParseError"), "(l)")
	g.out.P("}")
	if keep {
		g.out.P("start := b")
	}
	g.out.P("b = b[l:]")
	if len(m.Fields) > 0 {
		g.out.P("switch num {")
		for _, f := range byNumber(m) {
			g.out.P("case ", f.Desc.Number(), ":")
			g.decodeField(f)
		}
		g.out.P("}")
	}
	g.out.P("l = ", g.rt("ConsumeFieldValue"), "(num, typ, b)")
	g.out.P("if l < 0 {")
	g.out.P("return ", g.rt("ParseError"), "(l)")
	g.out.P("}")
	if keep {
		g.out.P("m.unknownFields = append(m.unknownFields, start[:len(start)-len(b)+l]...)")
	} else {
		g.out.P("_ = typ")
	}
	g.out.P("b = b[l:]")
	g.out.P("}")
	g.out.P("return nil")
	g.out.P("}")
	g.out.P()
}

// readMessage consumes a length-prefixed message from b and merges it into dst, an expression
// for a pointer to the message.
func (g *fileGen) readMessage(dst string) {
	g.out.P("x, l := ", g.rt("ConsumeBytes"), "(b)")
	g.out.P("if l < 0 {")
	g.out.P("return ", g.rt("ParseError"), "(l)")
	g.out.P("}")
	g.out.P("if err := ", dst, ".UnmarshalMerge(x); err != nil {")
	g.out.P("return err")
	g.out.P("}")
	g.out.P("b = b[l:]")
}

// decodeField writes one case body. A matching wire type ends with continue. Anything else
// falls through to the unknown-field skip after the switch.
func (g *fileGen) decodeField(f *protogen.Field) {
	if isMember(f) {
		g.decodeMember(f)
		return
	}
	fv := "m." + f.GoName
	bt := g.rt("BytesType")
	switch {
	case f.Desc.IsMap():
		g.decodeMapEntry(f)
	case f.Message != nil && f.Desc.IsList():
		t := g.ident(f.Message.GoIdent)
		g.out.P("if typ == ", bt, " {")
		if core.IsValue(f.Message) {
			g.out.P("var e ", t)
			g.readMessage("(&e)")
		} else {
			g.out.P("e := &", t, "{}")
			g.readMessage("e")
		}
		g.out.P(fv, " = append(", fv, ", e)")
		g.out.P("continue")
		g.out.P("}")
	case f.Message != nil:
		g.out.P("if typ == ", bt, " {")
		if core.EmbedsValue(f) {
			g.readMessage("(&" + fv + ")")
		} else {
			g.out.P("if ", fv, " == nil {")
			g.out.P(fv, " = &", g.ident(f.Message.GoIdent), "{}")
			g.out.P("}")
			g.readMessage(fv)
		}
		g.out.P("continue")
		g.out.P("}")
	case f.Desc.IsList():
		et := g.elemType(f)
		stmts, wt := g.readExpr(f.Desc.Kind(), "e", et)
		if wt != "BytesType" {
			g.out.P("if typ == ", bt, " {")
			g.out.P("x, l := ", g.rt("ConsumeBytes"), "(b)")
			g.out.P("if l < 0 {")
			g.out.P("return ", g.rt("ParseError"), "(l)")
			g.out.P("}")
			g.out.P("b = b[l:]")
			g.out.P("if err := func(b []byte) error {")
			g.out.P("for len(b) > 0 {")
			g.out.P("var e ", et)
			g.p(stmts)
			g.out.P(fv, " = append(", fv, ", e)")
			g.out.P("}")
			g.out.P("return nil")
			g.out.P("}(x); err != nil {")
			g.out.P("return err")
			g.out.P("}")
			g.out.P("continue")
			g.out.P("}")
		}
		g.out.P("if typ == ", g.rt(wt), " {")
		g.out.P("var e ", et)
		g.p(stmts)
		g.out.P(fv, " = append(", fv, ", e)")
		g.out.P("continue")
		g.out.P("}")
	case f.Desc.HasOptionalKeyword():
		et := g.elemType(f)
		stmts, wt := g.readExpr(f.Desc.Kind(), "e", et)
		g.out.P("if typ == ", g.rt(wt), " {")
		g.out.P("var e ", et)
		g.p(stmts)
		g.out.P(fv, " = &e")
		g.out.P("continue")
		g.out.P("}")
	default:
		stmts, wt := g.readExpr(f.Desc.Kind(), fv, g.elemType(f))
		g.out.P("if typ == ", g.rt(wt), " {")
		g.p(stmts)
		g.out.P("continue")
		g.out.P("}")
	}
}

func (g *fileGen) decodeMapEntry(f *protogen.Field) {
	fv := "m." + f.GoName
	key, val := f.Message.Fields[0], f.Message.Fields[1]
	g.out.P("if typ == ", g.rt("BytesType"), " {")
	g.out.P("x, l := ", g.rt("ConsumeBytes"), "(b)")
	g.out.P("if l < 0 {")
	g.out.P("return ", g.rt("ParseError"), "(l)")
	g.out.P("}")
	g.out.P("b = b[l:]")
	kt := g.elemType(key)
	g.out.P("var k ", kt)
	var vt string
	switch {
	case val.Message != nil && core.IsValue(val.Message):
		vt = g.ident(val.Message.GoIdent)
		g.out.P("var v ", vt)
	case val.Message != nil:
		vt = "*" + g.ident(val.Message.GoIdent)
		g.out.P("v := &", g.ident(val.Message.GoIdent), "{}")
	default:
		vt = g.elemType(val)
		g.out.P("var v ", vt)
	}
	g.out.P("if err := func(b []byte) error {")
	g.out.P("for len(b) > 0 {")
	g.out.P("num, typ, l := ", g.rt("ConsumeTag"), "(b)")
	g.out.P("if l < 0 {")
	g.out.P("return ", g.rt("ParseError"), "(l)")
	g.out.P("}")
	g.out.P("b = b[l:]")
	kstmts, kwt := g.readExpr(key.Desc.Kind(), "k", kt)
	g.out.P("if num == 1 && typ == ", g.rt(kwt), " {")
	g.p(kstmts)
	g.out.P("continue")
	g.out.P("}")
	if val.Message != nil {
		g.out.P("if num == 2 && typ == ", g.rt("BytesType"), " {")
		if core.IsValue(val.Message) {
			g.readMessage("(&v)")
		} else {
			g.readMessage("v")
		}
		g.out.P("continue")
		g.out.P("}")
	} else {
		vstmts, vwt := g.readExpr(val.Desc.Kind(), "v", vt)
		g.out.P("if num == 2 && typ == ", g.rt(vwt), " {")
		g.p(vstmts)
		g.out.P("continue")
		g.out.P("}")
	}
	g.out.P("l = ", g.rt("ConsumeFieldValue"), "(num, typ, b)")
	g.out.P("if l < 0 {")
	g.out.P("return ", g.rt("ParseError"), "(l)")
	g.out.P("}")
	g.out.P("b = b[l:]")
	g.out.P("}")
	g.out.P("return nil")
	g.out.P("}(x); err != nil {")
	g.out.P("return err")
	g.out.P("}")
	g.out.P("if ", fv, " == nil {")
	g.out.P(fv, " = map[", kt, "]", vt, "{}")
	g.out.P("}")
	g.out.P(fv, "[k] = v")
	g.out.P("continue")
	g.out.P("}")
}
