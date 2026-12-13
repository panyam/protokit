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
	"fmt"
	"sort"
	"strings"

	"github.com/panyam/protokit/core"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var (
	rtPkg    = protogen.GoImportPath("github.com/panyam/protokit/rt")
	mathPkg  = protogen.GoImportPath("math")
	slicePkg = protogen.GoImportPath("slices")
	mapsPkg  = protogen.GoImportPath("maps")
)

func (g *fileGen) rt(name string) string   { return g.out.QualifiedGoIdent(rtPkg.Ident(name)) }
func (g *fileGen) math(name string) string { return g.out.QualifiedGoIdent(mathPkg.Ident(name)) }

// wire describes how one scalar kind travels: its wire type, how to turn a Go value into the
// integer the wire carries, and its encoded size.
type wire struct {
	typ   string                // rt wire type constant
	toInt func(v string) string // Go expression for the integer written, uint64 or uint32
	size  func(v string) string // Go expression for the encoded size of the value alone
	app   func(v string) string // Go expression appending the value alone to b
	set   func(v string) string // Go expression that is true when an implicit field is set
	fixed int                   // 4 or 8 for fixed-width kinds, 0 otherwise
}

func (g *fileGen) wireFor(k protoreflect.Kind) wire {
	varint := func(conv func(string) string, set func(string) string) wire {
		return wire{
			typ:   "VarintType",
			toInt: conv,
			size:  func(v string) string { return g.rt("SizeVarint") + "(" + conv(v) + ")" },
			app:   func(v string) string { return g.rt("AppendVarint") + "(b, " + conv(v) + ")" },
			set:   set,
		}
	}
	numSet := func(v string) string { return v + " != 0" }
	switch k {
	case protoreflect.BoolKind:
		return varint(func(v string) string { return g.rt("EncodeBool") + "(" + v + ")" }, func(v string) string { return v })
	case protoreflect.EnumKind, protoreflect.Int32Kind:
		return varint(func(v string) string { return g.rt("EncodeInt32") + "(int32(" + v + "))" }, numSet)
	case protoreflect.Int64Kind:
		return varint(func(v string) string { return g.rt("EncodeInt64") + "(" + v + ")" }, numSet)
	case protoreflect.Uint32Kind, protoreflect.Uint64Kind:
		return varint(func(v string) string { return "uint64(" + v + ")" }, numSet)
	case protoreflect.Sint32Kind:
		return varint(func(v string) string { return g.rt("EncodeZigZag") + "(int64(" + v + "))" }, numSet)
	case protoreflect.Sint64Kind:
		return varint(func(v string) string { return g.rt("EncodeZigZag") + "(" + v + ")" }, numSet)
	case protoreflect.Fixed32Kind, protoreflect.Sfixed32Kind, protoreflect.FloatKind:
		conv := func(v string) string { return v }
		set := numSet
		switch k {
		case protoreflect.Sfixed32Kind:
			conv = func(v string) string { return g.rt("EncodeSfixed32") + "(" + v + ")" }
		case protoreflect.FloatKind:
			conv = func(v string) string { return g.math("Float32bits") + "(" + v + ")" }
			set = func(v string) string { return conv(v) + " != 0" }
		}
		return wire{typ: "Fixed32Type", toInt: conv, fixed: 4,
			size: func(string) string { return "4" },
			app:  func(v string) string { return g.rt("AppendFixed32") + "(b, " + conv(v) + ")" },
			set:  set}
	case protoreflect.Fixed64Kind, protoreflect.Sfixed64Kind, protoreflect.DoubleKind:
		conv := func(v string) string { return v }
		set := numSet
		switch k {
		case protoreflect.Sfixed64Kind:
			conv = func(v string) string { return g.rt("EncodeInt64") + "(" + v + ")" }
		case protoreflect.DoubleKind:
			conv = func(v string) string { return g.math("Float64bits") + "(" + v + ")" }
			set = func(v string) string { return conv(v) + " != 0" }
		}
		return wire{typ: "Fixed64Type", toInt: conv, fixed: 8,
			size: func(string) string { return "8" },
			app:  func(v string) string { return g.rt("AppendFixed64") + "(b, " + conv(v) + ")" },
			set:  set}
	case protoreflect.StringKind:
		return wire{typ: "BytesType",
			size: func(v string) string { return g.rt("SizeBytes") + "(len(" + v + "))" },
			app:  func(v string) string { return g.rt("AppendString") + "(b, " + v + ")" },
			set:  func(v string) string { return "len(" + v + ") > 0" }}
	case protoreflect.BytesKind:
		return wire{typ: "BytesType",
			size: func(v string) string { return g.rt("SizeBytes") + "(len(" + v + "))" },
			app:  func(v string) string { return g.rt("AppendBytes") + "(b, " + v + ")" },
			set:  func(v string) string { return "len(" + v + ") > 0" }}
	}
	panic(fmt.Sprintf("lean: no wire encoding for kind %v", k))
}

// tagBytes is the encoded tag as a Go byte list, such as "0x0a" or "0x82, 0x01".
func tagBytes(num protoreflect.FieldNumber, typ string) string {
	wt := map[string]uint64{"VarintType": 0, "Fixed64Type": 1, "BytesType": 2, "Fixed32Type": 5}[typ]
	v := uint64(num)<<3 | wt
	var parts []string
	for v >= 0x80 {
		parts = append(parts, fmt.Sprintf("0x%02x", byte(v)|0x80))
		v >>= 7
	}
	parts = append(parts, fmt.Sprintf("0x%02x", byte(v)))
	return strings.Join(parts, ", ")
}

func tagSize(num protoreflect.FieldNumber) int {
	return len(strings.Split(tagBytes(num, "VarintType"), ","))
}

// byNumber returns m's fields in the order protobuf-go writes them: fields outside a oneof by
// number, then oneof members, grouped by oneof in declaration order and by number within each.
// protobuf-go keeps that "oneofs last" order for compatibility with older output, and lean's
// bytes match it. proto3 optional fields sit in synthetic oneofs and count as plain fields.
func byNumber(m *protogen.Message) []*protogen.Field {
	fs := append([]*protogen.Field(nil), m.Fields...)
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if isMember(a) != isMember(b) {
			return !isMember(a)
		}
		if isMember(a) && a.Oneof != b.Oneof {
			return a.Oneof.Desc.Index() < b.Oneof.Desc.Index()
		}
		return a.Desc.Number() < b.Desc.Number()
	})
	return fs
}

func (g *fileGen) codec(m *protogen.Message) {
	name := m.GoIdent.GoName
	g.out.P("// ProtoSize returns the length of m's protobuf encoding. A nil m has size 0.")
	g.out.P("func (m *", name, ") ProtoSize() (n int) {")
	g.out.P("if m == nil {")
	g.out.P("return 0")
	g.out.P("}")
	for _, f := range byNumber(m) {
		g.sizeField(f)
	}
	if core.KeepsUnknown(m) {
		g.out.P("n += len(m.unknownFields)")
	}
	g.out.P("return n")
	g.out.P("}")
	g.out.P()
	g.out.P("// MarshalAppend appends m's protobuf encoding to b, fields in number order and map")
	g.out.P("// entries sorted by key, so equal messages encode to equal bytes. A nil m appends nothing.")
	g.out.P("func (m *", name, ") MarshalAppend(b []byte) []byte {")
	g.out.P("if m == nil {")
	g.out.P("return b")
	g.out.P("}")
	for _, f := range byNumber(m) {
		g.appendField(f)
	}
	if core.KeepsUnknown(m) {
		g.out.P("b = append(b, m.unknownFields...)")
	}
	g.out.P("return b")
	g.out.P("}")
	g.out.P()
	g.out.P("// Marshal returns m's protobuf encoding. The error is always nil. It is there so Marshal")
	g.out.P("// matches the usual Marshaler shape.")
	g.out.P("func (m *", name, ") Marshal() ([]byte, error) {")
	g.out.P("return m.MarshalAppend(make([]byte, 0, m.ProtoSize())), nil")
	g.out.P("}")
	g.out.P()
}

// mapKeys is a Go expression for the sorted keys of the map v. Bool keys can't use
// slices.Sorted, so they get a fixed false-then-true list.
func (g *fileGen) mapKeys(f *protogen.Field, v string) string {
	if f.Message.Fields[0].Desc.Kind() == protoreflect.BoolKind {
		return "[]bool{false, true}"
	}
	return g.out.QualifiedGoIdent(slicePkg.Ident("Sorted")) + "(" + g.out.QualifiedGoIdent(mapsPkg.Ident("Keys")) + "(" + v + "))"
}

func isBoolKeyed(f *protogen.Field) bool {
	return f.Message.Fields[0].Desc.Kind() == protoreflect.BoolKind
}

// msgSizeExpr is the size of a message value held in v, where v is a pointer or, for a value
// message, an addressable value.
func msgSizeExpr(v string, isValue bool) string {
	if isValue {
		return "(&" + v + ").ProtoSize()"
	}
	return v + ".ProtoSize()"
}

func msgAppendExpr(v string, isValue bool) string {
	if isValue {
		return "(&" + v + ").MarshalAppend(b)"
	}
	return v + ".MarshalAppend(b)"
}

func (g *fileGen) sizeField(f *protogen.Field) {
	if isMember(f) {
		g.sizeMember(f)
		return
	}
	num := f.Desc.Number()
	ts := tagSize(num)
	fv := "m." + f.GoName
	switch {
	case f.Desc.IsMap():
		g.out.P("for k, v := range ", fv, " {")
		g.out.P("_, _ = k, v // a fixed-width key or value doesn't read them")
		g.out.P("e := ", g.entrySize(f, "k", "v"))
		g.out.P("n += ", ts, " + ", g.rt("SizeBytes"), "(e)")
		g.out.P("}")
	case f.Message != nil && f.Desc.IsList():
		isValue := core.IsValue(f.Message)
		g.out.P("for i := range ", fv, " {")
		g.out.P("n += ", ts, " + ", g.rt("SizeBytes"), "(", msgSizeExpr(fv+"[i]", isValue), ")")
		g.out.P("}")
	case f.Message != nil:
		if core.EmbedsValue(f) {
			g.out.P("if s := ", msgSizeExpr(fv, true), "; s > 0 {")
		} else {
			g.out.P("if ", fv, " != nil {")
			g.out.P("s := ", fv, ".ProtoSize()")
		}
		g.out.P("n += ", ts, " + ", g.rt("SizeBytes"), "(s)")
		g.out.P("}")
	case f.Desc.IsList():
		w := g.wireFor(f.Desc.Kind())
		if f.Desc.IsPacked() {
			g.out.P("if len(", fv, ") > 0 {")
			if w.fixed > 0 {
				g.out.P("l := len(", fv, ") * ", w.fixed)
			} else {
				g.out.P("l := 0")
				g.out.P("for _, v := range ", fv, " {")
				g.out.P("l += ", w.size("v"))
				g.out.P("}")
			}
			g.out.P("n += ", ts, " + ", g.rt("SizeBytes"), "(l)")
			g.out.P("}")
		} else {
			g.out.P("for _, v := range ", fv, " {")
			g.out.P("n += ", ts, " + ", w.size("v"))
			g.out.P("}")
		}
	case f.Desc.HasOptionalKeyword():
		w := g.wireFor(f.Desc.Kind())
		g.out.P("if ", fv, " != nil {")
		g.out.P("n += ", ts, " + ", w.size("*"+fv))
		g.out.P("}")
	default:
		w := g.wireFor(f.Desc.Kind())
		g.out.P("if ", w.set(fv), " {")
		g.out.P("n += ", ts, " + ", w.size(fv))
		g.out.P("}")
	}
}

// entrySize is the size of a map entry's body: key and value, both always written.
func (g *fileGen) entrySize(f *protogen.Field, k, v string) string {
	key, val := f.Message.Fields[0], f.Message.Fields[1]
	s := fmt.Sprintf("%d + %s", tagSize(1), g.wireFor(key.Desc.Kind()).size(k))
	if val.Message != nil {
		return s + fmt.Sprintf(" + %d + %s(%s)", tagSize(2), g.rt("SizeBytes"), msgSizeExpr(v, core.IsValue(val.Message)))
	}
	return s + fmt.Sprintf(" + %d + %s", tagSize(2), g.wireFor(val.Desc.Kind()).size(v))
}

func (g *fileGen) appendField(f *protogen.Field) {
	if isMember(f) {
		g.appendMember(f)
		return
	}
	num := f.Desc.Number()
	fv := "m." + f.GoName
	switch {
	case f.Desc.IsMap():
		key, val := f.Message.Fields[0], f.Message.Fields[1]
		kw := g.wireFor(key.Desc.Kind())
		g.out.P("if len(", fv, ") > 0 {")
		g.out.P("for _, k := range ", g.mapKeys(f, fv), " {")
		if isBoolKeyed(f) {
			g.out.P("v, ok := ", fv, "[k]")
			g.out.P("if !ok {")
			g.out.P("continue")
			g.out.P("}")
		} else {
			g.out.P("v := ", fv, "[k]")
		}
		g.out.P("b = append(b, ", tagBytes(num, "BytesType"), ")")
		g.out.P("b = ", g.rt("AppendLength"), "(b, ", g.entrySize(f, "k", "v"), ")")
		g.out.P("b = append(b, ", tagBytes(1, kw.typ), ")")
		g.out.P("b = ", kw.app("k"))
		if val.Message != nil {
			isValue := core.IsValue(val.Message)
			g.out.P("b = append(b, ", tagBytes(2, "BytesType"), ")")
			g.out.P("b = ", g.rt("AppendLength"), "(b, ", msgSizeExpr("v", isValue), ")")
			g.out.P("b = ", msgAppendExpr("v", isValue))
		} else {
			vw := g.wireFor(val.Desc.Kind())
			g.out.P("b = append(b, ", tagBytes(2, vw.typ), ")")
			g.out.P("b = ", vw.app("v"))
		}
		g.out.P("}")
		g.out.P("}")
	case f.Message != nil && f.Desc.IsList():
		isValue := core.IsValue(f.Message)
		g.out.P("for i := range ", fv, " {")
		g.out.P("b = append(b, ", tagBytes(num, "BytesType"), ")")
		g.out.P("b = ", g.rt("AppendLength"), "(b, ", msgSizeExpr(fv+"[i]", isValue), ")")
		g.out.P("b = ", msgAppendExpr(fv+"[i]", isValue))
		g.out.P("}")
	case f.Message != nil:
		if core.EmbedsValue(f) {
			g.out.P("if s := ", msgSizeExpr(fv, true), "; s > 0 {")
			g.out.P("b = append(b, ", tagBytes(num, "BytesType"), ")")
			g.out.P("b = ", g.rt("AppendLength"), "(b, s)")
			g.out.P("b = ", msgAppendExpr(fv, true))
		} else {
			g.out.P("if ", fv, " != nil {")
			g.out.P("b = append(b, ", tagBytes(num, "BytesType"), ")")
			g.out.P("b = ", g.rt("AppendLength"), "(b, ", fv, ".ProtoSize())")
			g.out.P("b = ", fv, ".MarshalAppend(b)")
		}
		g.out.P("}")
	case f.Desc.IsList():
		w := g.wireFor(f.Desc.Kind())
		if f.Desc.IsPacked() {
			g.out.P("if len(", fv, ") > 0 {")
			if w.fixed > 0 {
				g.out.P("l := len(", fv, ") * ", w.fixed)
			} else {
				g.out.P("l := 0")
				g.out.P("for _, v := range ", fv, " {")
				g.out.P("l += ", w.size("v"))
				g.out.P("}")
			}
			g.out.P("b = append(b, ", tagBytes(num, "BytesType"), ")")
			g.out.P("b = ", g.rt("AppendLength"), "(b, l)")
			g.out.P("for _, v := range ", fv, " {")
			g.out.P("b = ", w.app("v"))
			g.out.P("}")
			g.out.P("}")
		} else {
			g.out.P("for _, v := range ", fv, " {")
			g.out.P("b = append(b, ", tagBytes(num, w.typ), ")")
			g.out.P("b = ", w.app("v"))
			g.out.P("}")
		}
	case f.Desc.HasOptionalKeyword():
		w := g.wireFor(f.Desc.Kind())
		g.out.P("if ", fv, " != nil {")
		g.out.P("b = append(b, ", tagBytes(num, w.typ), ")")
		g.out.P("b = ", w.app("*"+fv))
		g.out.P("}")
	default:
		w := g.wireFor(f.Desc.Kind())
		g.out.P("if ", w.set(fv), " {")
		g.out.P("b = append(b, ", tagBytes(num, w.typ), ")")
		g.out.P("b = ", w.app(fv))
		g.out.P("}")
	}
}
