package schema

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/internal/testutil"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/types/descriptorpb"
)

// field is one encoded field of a test message: tag plus payload.
type field []byte

func varint(v uint64) func(protowire.Number) field {
	return func(n protowire.Number) field {
		b := protowire.AppendTag(nil, n, protowire.VarintType)
		return protowire.AppendVarint(b, v)
	}
}

func str(v string) func(protowire.Number) field {
	return func(n protowire.Number) field {
		b := protowire.AppendTag(nil, n, protowire.BytesType)
		return protowire.AppendString(b, v)
	}
}

func fixed32(v uint32) func(protowire.Number) field {
	return func(n protowire.Number) field {
		b := protowire.AppendTag(nil, n, protowire.Fixed32Type)
		return protowire.AppendFixed32(b, v)
	}
}

func fixed64(v uint64) func(protowire.Number) field {
	return func(n protowire.Number) field {
		b := protowire.AppendTag(nil, n, protowire.Fixed64Type)
		return protowire.AppendFixed64(b, v)
	}
}

func nested(fields ...[]byte) func(protowire.Number) field {
	return func(n protowire.Number) field {
		var inner []byte
		for _, f := range fields {
			inner = append(inner, f...)
		}
		b := protowire.AppendTag(nil, n, protowire.BytesType)
		return protowire.AppendBytes(b, inner)
	}
}

// msgBytes encodes one field n with the given encoder.
func msgBytes(n protowire.Number, enc func(protowire.Number) field) []byte { return []byte(enc(n)) }

// validateOpts returns FieldOptions carrying (buf.validate.field) = rules.
func validateOpts(rules ...[]byte) *descriptorpb.FieldOptions {
	o := &descriptorpb.FieldOptions{}
	o.ProtoReflect().SetUnknown([]byte(nested(rules...)(extValidate)))
	return o
}

// propOf builds a one-field message and returns that field's schema.
func propOf(t *testing.T, f testutil.Field, enums ...testutil.Enum) map[string]any {
	t.Helper()
	f.Name, f.Number = "f", 1
	if f.OneofIndex == 0 {
		f.OneofIndex = -1
	}
	s := msg(t, []testutil.Message{{Name: "Msg", Fields: []testutil.Field{f}}}, "Msg", enums...)
	return s["properties"].(map[string]any)["f"].(map[string]any)
}

func TestRequiredFromAnnotations(t *testing.T) {
	behavior := func(packed bool) *descriptorpb.FieldOptions {
		o := &descriptorpb.FieldOptions{}
		if packed {
			o.ProtoReflect().SetUnknown(msgBytes(extFieldBehavior, str(string([]byte{1, fieldBehaviorReq}))))
		} else {
			o.ProtoReflect().SetUnknown(msgBytes(extFieldBehavior, varint(fieldBehaviorReq)))
		}
		return o
	}
	outputOnly := &descriptorpb.FieldOptions{}
	outputOnly.ProtoReflect().SetUnknown(msgBytes(extFieldBehavior, varint(3)))

	s := msg(t, []testutil.Message{{Name: "Msg", Fields: []testutil.Field{
		{Name: "validated", Number: 1, TypeName: "string", OneofIndex: -1, Options: validateOpts(msgBytes(25, varint(1)))},
		{Name: "behavior", Number: 2, TypeName: "int32", OneofIndex: -1, Options: behavior(false)},
		{Name: "packed", Number: 3, TypeName: "string", OneofIndex: -1, Options: behavior(true)},
		{Name: "not_required", Number: 4, TypeName: "string", OneofIndex: -1, Options: validateOpts(msgBytes(25, varint(0)))},
		{Name: "output_only", Number: 5, TypeName: "string", OneofIndex: -1, Options: outputOnly},
		{Name: "plain", Number: 6, TypeName: "string", OneofIndex: -1},
	}}}, "Msg")
	assert.Equal(t, []string{"validated", "behavior", "packed"}, s["required"])
}

func TestStringRules(t *testing.T) {
	p := propOf(t, testutil.Field{TypeName: "string", Options: validateOpts(msgBytes(14, nested(
		msgBytes(2, varint(3)), msgBytes(3, varint(64)), msgBytes(6, str(`^[a-z]+$`)), msgBytes(12, varint(1)),
	)))})
	assert.Equal(t, uint64(3), p["minLength"])
	assert.Equal(t, uint64(64), p["maxLength"])
	assert.Equal(t, `^[a-z]+$`, p["pattern"])
	assert.Equal(t, "email", p["format"])

	p = propOf(t, testutil.Field{TypeName: "string", Options: validateOpts(msgBytes(14, nested(
		msgBytes(19, varint(2)), msgBytes(10, str("AU")), msgBytes(10, str("NZ")), msgBytes(22, varint(1)),
	)))})
	assert.Equal(t, uint64(2), p["minLength"])
	assert.Equal(t, uint64(2), p["maxLength"])
	assert.Equal(t, []string{"AU", "NZ"}, p["enum"])
	assert.Equal(t, "uuid", p["format"])
}

func TestNumberRules(t *testing.T) {
	neg := uint64(math.MaxUint64) // int32 -1 is a 10-byte varint
	p := propOf(t, testutil.Field{TypeName: "int32", Options: validateOpts(msgBytes(3, nested(
		msgBytes(5, varint(neg)), msgBytes(2, varint(100)),
	)))})
	assert.Equal(t, int64(-1), p["minimum"])
	assert.Equal(t, int64(100), p["exclusiveMaximum"])

	p = propOf(t, testutil.Field{TypeName: "sint32", Options: validateOpts(msgBytes(7, nested(
		msgBytes(4, varint(protowire.EncodeZigZag(-5))), msgBytes(3, varint(protowire.EncodeZigZag(5))),
	)))})
	assert.Equal(t, int64(-5), p["exclusiveMinimum"])
	assert.Equal(t, int64(5), p["maximum"])

	p = propOf(t, testutil.Field{TypeName: "double", Options: validateOpts(msgBytes(2, nested(
		msgBytes(5, fixed64(math.Float64bits(0.5))), msgBytes(3, fixed64(math.Float64bits(1))),
	)))})
	assert.Equal(t, 0.5, p["minimum"])
	assert.Equal(t, 1.0, p["maximum"])

	p = propOf(t, testutil.Field{TypeName: "float", Options: validateOpts(msgBytes(1, nested(
		msgBytes(4, fixed32(math.Float32bits(0))),
	)))})
	assert.Equal(t, 0.0, p["exclusiveMinimum"])

	p = propOf(t, testutil.Field{TypeName: "uint32", Options: validateOpts(msgBytes(5, nested(
		msgBytes(6, varint(1)), msgBytes(6, varint(2)), msgBytes(1, varint(7)),
	)))})
	assert.Equal(t, []any{uint64(1), uint64(2)}, p["enum"])
	assert.Equal(t, uint64(7), p["const"])

	// 64-bit integers are strings in protojson, so bounds don't apply.
	p = propOf(t, testutil.Field{TypeName: "int64", Options: validateOpts(msgBytes(4, nested(msgBytes(5, varint(1)))))})
	assert.NotContains(t, p, "minimum")
}

func TestRepeatedAndMapRules(t *testing.T) {
	p := propOf(t, testutil.Field{TypeName: "string", Repeated: true, Options: validateOpts(msgBytes(18, nested(
		msgBytes(1, varint(1)), msgBytes(2, varint(10)), msgBytes(3, varint(1)),
		msgBytes(4, nested(msgBytes(14, nested(msgBytes(2, varint(2)))))),
	)))})
	assert.Equal(t, uint64(1), p["minItems"])
	assert.Equal(t, uint64(10), p["maxItems"])
	assert.Equal(t, true, p["uniqueItems"])
	assert.Equal(t, uint64(2), p["items"].(map[string]any)["minLength"])

	p = propOf(t, testutil.Field{TypeName: "string", IsMap: true, MapKeyType: "string", Options: validateOpts(msgBytes(19, nested(
		msgBytes(1, varint(1)), msgBytes(2, varint(5)),
	)))})
	assert.Equal(t, uint64(1), p["minProperties"])
	assert.Equal(t, uint64(5), p["maxProperties"])
}

func TestEnumRules(t *testing.T) {
	status := testutil.Enum{Name: "Status", Values: []testutil.EnumValue{{Name: "UNKNOWN", Number: 0}, {Name: "ACTIVE", Number: 1}, {Name: "DONE", Number: 2}}}
	p := propOf(t, testutil.Field{TypeName: "enum", EnumType: "test.Status", Options: validateOpts(msgBytes(16, nested(
		msgBytes(3, varint(1)), msgBytes(3, varint(2)),
	)))}, status)
	assert.Equal(t, []string{"ACTIVE", "DONE"}, p["enum"])
}

// TestRecursionUsesDefs checks #45's recursion case: children's items describe Node's
// fields, through a reference, instead of a stub.
func TestRecursionUsesDefs(t *testing.T) {
	s := msg(t, []testutil.Message{{Name: "Node", Fields: []testutil.Field{
		{Name: "name", Number: 1, TypeName: "string", OneofIndex: -1},
		{Name: "children", Number: 2, TypeName: "test.Node", Repeated: true, OneofIndex: -1},
	}}}, "Node")
	items := s["properties"].(map[string]any)["children"].(map[string]any)["items"]
	assert.Equal(t, map[string]any{"$ref": "#"}, items)
	assert.NotContains(t, s, "$defs")
}

// TestNestedRecursionUsesDefs covers recursion below the root: Tree holds a Node, and Node
// holds Nodes. Node goes in $defs.
func TestNestedRecursionUsesDefs(t *testing.T) {
	s := msg(t, []testutil.Message{
		{Name: "Node", Fields: []testutil.Field{
			{Name: "name", Number: 1, TypeName: "string", OneofIndex: -1},
			{Name: "children", Number: 2, TypeName: "test.Node", Repeated: true, OneofIndex: -1},
			{Name: "tree", Number: 3, TypeName: "test.Tree", OneofIndex: -1},
		}},
		{Name: "Tree", Fields: []testutil.Field{{Name: "root", Number: 1, TypeName: "test.Node", OneofIndex: -1}}},
	}, "Tree")
	root := s["properties"].(map[string]any)["root"].(map[string]any)
	assert.Equal(t, map[string]any{"$ref": "#/$defs/test.Node"}, root["properties"].(map[string]any)["children"].(map[string]any)["items"])
	assert.Equal(t, map[string]any{"$ref": "#"}, root["properties"].(map[string]any)["tree"])

	defs := s["$defs"].(map[string]any)
	node := defs["test.Node"].(map[string]any)
	assert.Equal(t, map[string]any{"$ref": "#/$defs/test.Node"}, node["properties"].(map[string]any)["children"].(map[string]any)["items"])
	assert.Equal(t, map[string]any{"$ref": "#"}, node["properties"].(map[string]any)["tree"])

	_, err := json.Marshal(s)
	require.NoError(t, err)
}

// TestOneofRequired checks (buf.validate.oneof).required: the note says exactly one.
func TestOneofRequired(t *testing.T) {
	oo := &descriptorpb.OneofOptions{}
	oo.ProtoReflect().SetUnknown(msgBytes(extValidate, nested(msgBytes(1, varint(1)))))
	s := msg(t, []testutil.Message{{
		Name: "Lookup", Oneofs: []string{"key"},
		OneofOptions: map[string]*descriptorpb.OneofOptions{"key": oo},
		Fields: []testutil.Field{
			{Name: "isbn", Number: 1, TypeName: "string", OneofIndex: 0},
			{Name: "title", Number: 2, TypeName: "string", OneofIndex: 0},
		},
	}}, "Lookup")
	assert.Equal(t, "One of key: set exactly one of isbn and title.", s["properties"].(map[string]any)["isbn"].(map[string]any)["description"])
}
