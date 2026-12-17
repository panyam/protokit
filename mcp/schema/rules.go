package schema

import (
	"math"

	"github.com/panyam/protokit/wire"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Extension and field numbers this file reads. It decodes the option bytes itself, so the
// package needs neither protovalidate's Go types nor googleapis'.
const (
	extValidate      protowire.Number = 1159 // buf.validate.field, .oneof and .message
	extFieldBehavior protowire.Number = 1052 // google.api.field_behavior
	fieldBehaviorReq                  = 2    // google.api.FieldBehavior.REQUIRED

	ruleRequired protowire.Number = 25 // FieldRules.required, OneofRules.required is 1
	ruleFloat    protowire.Number = 1
	ruleDouble   protowire.Number = 2
	ruleInt32    protowire.Number = 3
	ruleUint32   protowire.Number = 5
	ruleSint32   protowire.Number = 7
	ruleFixed32  protowire.Number = 9
	ruleSfixed32 protowire.Number = 11
	ruleString   protowire.Number = 14
	ruleEnum     protowire.Number = 16
	ruleRepeated protowire.Number = 18
	ruleMap      protowire.Number = 19
)

// wireValue is one field of a decoded message.
type wireValue struct {
	typ   protowire.Type
	num   uint64 // varint, fixed32 or fixed64 payload
	bytes []byte // bytes payload
}

// decode splits a message into its fields, in order. It stops at the first malformed field.
func decode(raw []byte) map[protowire.Number][]wireValue {
	out := map[protowire.Number][]wireValue{}
	for len(raw) > 0 {
		num, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return out
		}
		raw = raw[n:]
		v := wireValue{typ: typ}
		switch typ {
		case protowire.VarintType:
			v.num, n = protowire.ConsumeVarint(raw)
		case protowire.Fixed32Type:
			var x uint32
			x, n = protowire.ConsumeFixed32(raw)
			v.num = uint64(x)
		case protowire.Fixed64Type:
			v.num, n = protowire.ConsumeFixed64(raw)
		case protowire.BytesType:
			v.bytes, n = protowire.ConsumeBytes(raw)
		default:
			n = protowire.ConsumeFieldValue(num, typ, raw)
		}
		if n < 0 {
			return out
		}
		raw = raw[n:]
		out[num] = append(out[num], v)
	}
	return out
}

// fieldRules returns fd's buf.validate.field rules, decoded, or nil.
func fieldRules(fd protoreflect.FieldDescriptor) map[protowire.Number][]wireValue {
	raw := wire.ExtractExtension(fd.Options(), extValidate)
	if raw == nil {
		return nil
	}
	return decode(raw)
}

func lastBool(f map[protowire.Number][]wireValue, n protowire.Number) bool {
	vs := f[n]
	return len(vs) > 0 && vs[len(vs)-1].num != 0
}

func validateRequired(fd protoreflect.FieldDescriptor) bool {
	return lastBool(fieldRules(fd), ruleRequired)
}

func oneofRequired(od protoreflect.OneofDescriptor) bool {
	raw := wire.ExtractExtension(od.Options(), extValidate)
	return raw != nil && lastBool(decode(raw), 1)
}

// fieldBehaviorRequired reads google.api.field_behavior. It is a repeated enum in a proto3
// file, so protoc packs it, but an unpacked form decodes too.
func fieldBehaviorRequired(fd protoreflect.FieldDescriptor) bool {
	opts := fd.Options()
	if opts == nil {
		return false
	}
	raw, err := proto.Marshal(opts)
	if err != nil {
		return false
	}
	for _, v := range decode(raw)[extFieldBehavior] {
		switch v.typ {
		case protowire.VarintType:
			if v.num == fieldBehaviorReq {
				return true
			}
		case protowire.BytesType:
			for b := v.bytes; len(b) > 0; {
				x, n := protowire.ConsumeVarint(b)
				if n < 0 {
					break
				}
				if x == fieldBehaviorReq {
					return true
				}
				b = b[n:]
			}
		}
	}
	return false
}

// applyRules adds the JSON Schema keywords for fd's buf.validate rules to schema. Rules with
// no JSON Schema form, such as CEL expressions or prefix, add nothing.
func applyRules(schema map[string]any, fd protoreflect.FieldDescriptor) {
	rules := fieldRules(fd)
	if rules == nil {
		return
	}
	switch {
	case fd.IsMap():
		if m := sub(rules, ruleMap); m != nil {
			setUint(schema, "minProperties", m, 1)
			setUint(schema, "maxProperties", m, 2)
		}
	case fd.IsList():
		if r := sub(rules, ruleRepeated); r != nil {
			setUint(schema, "minItems", r, 1)
			setUint(schema, "maxItems", r, 2)
			if lastBool(r, 3) {
				schema["uniqueItems"] = true
			}
			if items := sub(r, 4); items != nil {
				if is, ok := schema["items"].(map[string]any); ok {
					applyValueRules(is, fd, items)
				}
			}
		}
	default:
		applyValueRules(schema, fd, rules)
	}
}

// sub decodes the last occurrence of a nested rules message.
func sub(f map[protowire.Number][]wireValue, n protowire.Number) map[protowire.Number][]wireValue {
	vs := f[n]
	if len(vs) == 0 || vs[len(vs)-1].typ != protowire.BytesType {
		return nil
	}
	return decode(vs[len(vs)-1].bytes)
}

func setUint(schema map[string]any, key string, f map[protowire.Number][]wireValue, n protowire.Number) {
	if vs := f[n]; len(vs) > 0 {
		schema[key] = vs[len(vs)-1].num
	}
}

// applyValueRules applies the rules for fd's value kind to schema, one value's schema.
func applyValueRules(schema map[string]any, fd protoreflect.FieldDescriptor, rules map[protowire.Number][]wireValue) {
	switch fd.Kind() {
	case protoreflect.StringKind:
		if r := sub(rules, ruleString); r != nil {
			stringRules(schema, r)
		}
	case protoreflect.EnumKind:
		if r := sub(rules, ruleEnum); r != nil {
			enumRules(schema, fd.Enum(), r)
		}
	case protoreflect.Int32Kind:
		numberRules(schema, sub(rules, ruleInt32), func(v wireValue) any { return int64(int32(v.num)) })
	case protoreflect.Sint32Kind:
		numberRules(schema, sub(rules, ruleSint32), func(v wireValue) any { return int64(int32(protowire.DecodeZigZag(v.num & math.MaxUint32))) })
	case protoreflect.Sfixed32Kind:
		numberRules(schema, sub(rules, ruleSfixed32), func(v wireValue) any { return int64(int32(uint32(v.num))) })
	case protoreflect.Uint32Kind:
		numberRules(schema, sub(rules, ruleUint32), func(v wireValue) any { return v.num })
	case protoreflect.Fixed32Kind:
		numberRules(schema, sub(rules, ruleFixed32), func(v wireValue) any { return v.num })
	case protoreflect.FloatKind:
		numberRules(schema, sub(rules, ruleFloat), func(v wireValue) any { return float64(math.Float32frombits(uint32(v.num))) })
	case protoreflect.DoubleKind:
		numberRules(schema, sub(rules, ruleDouble), func(v wireValue) any { return math.Float64frombits(v.num) })
	}
	// 64-bit integers are JSON strings in protojson, so numeric keywords don't apply to them.
}

// numberRules maps const, lt, lte, gt, gte and in. Every numeric rules message numbers them
// 1 to 6.
func numberRules(schema map[string]any, r map[protowire.Number][]wireValue, val func(wireValue) any) {
	if r == nil {
		return
	}
	for n, key := range map[protowire.Number]string{1: "const", 2: "exclusiveMaximum", 3: "maximum", 4: "exclusiveMinimum", 5: "minimum"} {
		if vs := r[n]; len(vs) > 0 {
			schema[key] = val(vs[len(vs)-1])
		}
	}
	if vs := r[6]; len(vs) > 0 {
		var in []any
		for _, v := range vs {
			if v.typ == protowire.BytesType {
				in = append(in, unpack(v.bytes, val)...)
				continue
			}
			in = append(in, val(v))
		}
		schema["enum"] = in
	}
}

// unpack reads a packed list of varints. validate.proto is proto2, so protoc writes "in"
// unpacked, but a packed integer list decodes too.
func unpack(b []byte, val func(wireValue) any) []any {
	var out []any
	for len(b) > 0 {
		x, n := protowire.ConsumeVarint(b)
		if n < 0 {
			break
		}
		out = append(out, val(wireValue{typ: protowire.VarintType, num: x}))
		b = b[n:]
	}
	return out
}

func stringRules(schema map[string]any, r map[protowire.Number][]wireValue) {
	str := func(n protowire.Number) (string, bool) {
		vs := r[n]
		if len(vs) == 0 {
			return "", false
		}
		return string(vs[len(vs)-1].bytes), true
	}
	if v, ok := str(1); ok {
		schema["const"] = v
	}
	if vs := r[19]; len(vs) > 0 {
		schema["minLength"] = vs[len(vs)-1].num
		schema["maxLength"] = vs[len(vs)-1].num
	}
	setUint(schema, "minLength", r, 2)
	setUint(schema, "maxLength", r, 3)
	if v, ok := str(6); ok {
		schema["pattern"] = v
	}
	if vs := r[10]; len(vs) > 0 {
		in := make([]string, 0, len(vs))
		for _, v := range vs {
			in = append(in, string(v.bytes))
		}
		schema["enum"] = in
	}
	for n, format := range map[protowire.Number]string{12: "email", 13: "hostname", 15: "ipv4", 16: "ipv6", 17: "uri", 18: "uri-reference", 22: "uuid"} {
		if lastBool(r, n) {
			schema["format"] = format
		}
	}
}

// enumRules narrows an enum schema to the names buf.validate allows (in, const).
func enumRules(schema map[string]any, ed protoreflect.EnumDescriptor, r map[protowire.Number][]wireValue) {
	name := func(num uint64) string {
		if v := ed.Values().ByNumber(protoreflect.EnumNumber(int32(num))); v != nil {
			return string(v.Name())
		}
		return ""
	}
	if vs := r[1]; len(vs) > 0 {
		schema["const"] = name(vs[len(vs)-1].num)
	}
	if vs := r[3]; len(vs) > 0 {
		var in []string
		for _, v := range vs {
			if n := name(v.num); n != "" {
				in = append(in, n)
			}
		}
		schema["enum"] = in
	}
}
