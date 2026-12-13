package gen

import (
	"strings"
	"testing"

	corev1 "github.com/panyam/protokit/protos/gen/protokit/core/v1"
	"github.com/panyam/protokit/testutil"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func flat(names ...string) map[string]*descriptorpb.OneofOptions {
	o := &descriptorpb.OneofOptions{}
	proto.SetExtension(o, corev1.E_Oneof, &corev1.OneofOptions{Flat: true})
	out := map[string]*descriptorpb.OneofOptions{}
	for _, n := range names {
		out[n] = o
	}
	return out
}

func value() *descriptorpb.MessageOptions {
	o := &descriptorpb.MessageOptions{}
	proto.SetExtension(o, corev1.E_Message, &corev1.MessageOptions{Value: proto.Bool(true)})
	return o
}

func keepUnknown() *descriptorpb.MessageOptions {
	o := &descriptorpb.MessageOptions{}
	proto.SetExtension(o, corev1.E_Message, &corev1.MessageOptions{KeepUnknown: true})
	return o
}

func nullable() *descriptorpb.FieldOptions {
	o := &descriptorpb.FieldOptions{}
	proto.SetExtension(o, corev1.E_Field, &corev1.FieldOptions{Nullable: true})
	return o
}

// geomSet is shaped like agni's geom: a value Point, a pointer Provenance, and a Pin and Shape
// that use them every way a field can.
func geomSet() *testutil.TestProtoSet {
	return &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name:  "geom/geom.proto",
		Pkg:   "geom",
		Enums: []testutil.TestEnum{{Name: "Fill", Values: []testutil.TestEnumValue{{Name: "FILL_NONE", Number: 0}, {Name: "FILL_SOLID", Number: 1}}}},
		Messages: []testutil.TestMessage{
			{Name: "Point", Options: value(), Fields: []testutil.TestField{
				{Name: "x", Number: 1, TypeName: "int64"},
				{Name: "y", Number: 2, TypeName: "int64"},
			}},
			{Name: "Provenance", Options: keepUnknown(), Fields: []testutil.TestField{{Name: "source_file", Number: 1, TypeName: "string"}}},
			{Name: "Pin", Fields: []testutil.TestField{
				{Name: "loc", Number: 1, TypeName: "geom.Point"},
				{Name: "label_origin", Number: 2, TypeName: "geom.Point", Options: nullable()},
				{Name: "path", Number: 3, TypeName: "geom.Point", Repeated: true},
				{Name: "named", Number: 4, TypeName: "geom.Point", IsMap: true, MapKeyType: "string"},
				{Name: "prov", Number: 5, TypeName: "geom.Provenance"},
				{Name: "provs", Number: 6, TypeName: "geom.Provenance", Repeated: true},
				{Name: "height_mm", Number: 7, TypeName: "double", Optional: true},
				{Name: "fill", Number: 8, EnumType: "geom.Fill"},
				{Name: "fills", Number: 9, EnumType: "geom.Fill", Repeated: true},
				{Name: "data", Number: 10, TypeName: "bytes"},
				{Name: "pin_names", Number: 11, TypeName: "string", IsMap: true, MapKeyType: "string"},
				{Name: "seq", Number: 12, TypeName: "sint32"},
			}},
		},
	}}}
}

func generate(t *testing.T, set *testutil.TestProtoSet) map[string]string {
	t.Helper()
	plugin := testutil.CreateTestPlugin(t, set)
	if err := Generate(plugin, Options{}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	resp := plugin.Response()
	if resp.Error != nil {
		t.Fatalf("response error: %s", resp.GetError())
	}
	out := map[string]string{}
	for _, f := range resp.File {
		out[f.GetName()] = f.GetContent()
	}
	return out
}

// normalize collapses runs of spaces, so a check doesn't depend on gofmt's column alignment.
func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func TestGenerateStructsAndEnums(t *testing.T) {
	out := generate(t, geomSet())
	src, ok := out["github.com/test/gen/go/geom/lean/geom.lean.go"]
	if !ok {
		t.Fatalf("no lean file, got %v", keys(out))
	}
	code := normalize(src)
	for _, want := range []string{
		"package geom",
		"type Point struct { X int64 Y int64 }",
		"Loc Point",                  // value message, singular
		"LabelOrigin *Point",         // nullable keeps the pointer
		"Path []Point",               // repeated value message
		"Named map[string]Point",     // map of a value message
		"Prov *Provenance",           // pointer message
		"Provs []*Provenance",        // repeated pointer message
		"HeightMm *float64",          // proto3 optional scalar
		"Fill Fill",                  // enum in the same package
		"Fills []Fill",               // repeated enum
		"Data []byte",                // bytes
		"PinNames map[string]string", // map of scalars
		"Seq int32",                  // sint32
		"type Fill int32",            // enum type
		"Fill_FILL_SOLID Fill = 1",   // protoc-gen-go's constant name
		"var Fill_name = map[int32]string{ 0: \"FILL_NONE\", 1: \"FILL_SOLID\", }",
		"func (x Fill) String() string",
		"type Provenance struct { SourceFile string // unknownFields holds fields this build doesn't know, written back on encode. unknownFields []byte }",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	if strings.Contains(src, "google.golang.org/protobuf") {
		t.Error("generated code imports google.golang.org/protobuf")
	}
	if strings.Contains(code, "type Point struct { X int64 Y int64 // unknownFields") {
		t.Error("Point doesn't set keep_unknown, so it shouldn't have unknownFields")
	}
}

func TestTheSizeMethodIsProtoSize(t *testing.T) {
	code := generate(t, geomSet())["github.com/test/gen/go/geom/lean/geom.lean.go"]
	if !strings.Contains(code, "func (m *Point) ProtoSize() (n int)") {
		t.Error("Point has no ProtoSize method")
	}
	if strings.Contains(code, ") Size() (n int)") {
		t.Error("lean still writes a Size method, which a field named size would collide with")
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func generateErr(t *testing.T, set *testutil.TestProtoSet) error {
	t.Helper()
	return Generate(testutil.CreateTestPlugin(t, set), Options{})
}

func TestValidateRejects(t *testing.T) {
	tests := []struct {
		name string
		file testutil.TestFile
		want string
	}{
		{
			name: "a value loop",
			file: testutil.TestFile{Name: "a.proto", Pkg: "a", Messages: []testutil.TestMessage{
				{Name: "Node", Options: value(), Fields: []testutil.TestField{{Name: "left", Number: 1, TypeName: "a.Node"}}},
			}},
			want: "value fields loop, so the struct would hold itself: a.Node.left -> a.Node",
		},
		{
			name: "a value loop through a flat oneof",
			file: testutil.TestFile{Name: "a.proto", Pkg: "a", Messages: []testutil.TestMessage{
				{Name: "Node", Options: value(), Oneofs: []string{"kind"}, OneofOptions: flat("kind"), Fields: []testutil.TestField{
					{Name: "leaf", Number: 1, TypeName: "int64", OneofIndex: 0},
					{Name: "child", Number: 2, TypeName: "a.Node", OneofIndex: 0},
				}},
			}},
			want: "value fields loop, so the struct would hold itself: a.Node.child -> a.Node",
		},
		{
			name: "a well-known type",
			file: testutil.TestFile{Name: "google/protobuf/x.proto", Pkg: "google.protobuf", Messages: []testutil.TestMessage{
				{Name: "Timestamp", Fields: []testutil.TestField{{Name: "seconds", Number: 1, TypeName: "int64"}}},
				{Name: "Event", Fields: []testutil.TestField{{Name: "at", Number: 1, TypeName: "google.protobuf.Timestamp"}}},
			}},
			want: "google.protobuf.Event.at: lean doesn't map well-known type google.protobuf.Timestamp yet",
		},
		{
			name: "a field that takes a lean method's name",
			file: testutil.TestFile{Name: "a.proto", Pkg: "a", Messages: []testutil.TestMessage{
				{Name: "Diff", Fields: []testutil.TestField{{Name: "equal", Number: 1, TypeName: "bool"}}},
			}},
			want: "a.Diff.equal: its Go name Equal is also a lean method (rename the field)",
		},
		{
			name: "a oneof that takes a lean method's name",
			file: testutil.TestFile{Name: "a.proto", Pkg: "a", Messages: []testutil.TestMessage{
				{Name: "Copy", Oneofs: []string{"clone"}, Fields: []testutil.TestField{
					{Name: "deep", Number: 1, TypeName: "bool", OneofIndex: 0},
				}},
			}},
			want: "a.Copy.clone: its Go name Clone is also a lean method (rename the field)",
		},
		{
			name: "a flat oneof member that takes a lean method's name",
			file: testutil.TestFile{Name: "a.proto", Pkg: "a", Messages: []testutil.TestMessage{
				{Name: "Buf", Oneofs: []string{"kind"}, OneofOptions: flat("kind"), Fields: []testutil.TestField{
					{Name: "proto_size", Number: 1, TypeName: "int64", OneofIndex: 0},
				}},
			}},
			want: "a.Buf.proto_size: its Go name ProtoSize is also a lean method (rename the field)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := generateErr(t, &testutil.TestProtoSet{Files: []testutil.TestFile{tt.file}})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Generate error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// A member of an ordinary oneof lives in its wrapper type, which has no lean methods, and protoc-gen-go
// already renames a field called marshal.
func TestValidateAllowsNamesOffTheStruct(t *testing.T) {
	err := generateErr(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "a.proto", Pkg: "a",
		Messages: []testutil.TestMessage{{Name: "Op", Oneofs: []string{"kind"}, Fields: []testutil.TestField{
			{Name: "clone", Number: 1, TypeName: "bool", OneofIndex: 0},
			{Name: "marshal", Number: 2, TypeName: "bool"},
			{Name: "size", Number: 3, TypeName: "int64"},
		}}},
	}}})
	if err != nil {
		t.Errorf("Generate = %v, want no error", err)
	}
}

func TestValidateAllowsOptionalScalarsAndNullableLoops(t *testing.T) {
	err := generateErr(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "a.proto", Pkg: "a",
		Messages: []testutil.TestMessage{{Name: "Node", Options: value(), Fields: []testutil.TestField{
			{Name: "parent", Number: 1, TypeName: "a.Node", Options: nullable()},
			{Name: "weight", Number: 2, TypeName: "double", Optional: true},
		}}},
	}}})
	if err != nil {
		t.Errorf("Generate = %v, want no error", err)
	}
}

func TestGenerateOneof(t *testing.T) {
	out := generate(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "a.proto", Pkg: "a",
		Messages: []testutil.TestMessage{
			{Name: "Node", Options: value(), Oneofs: []string{"kind"}, Fields: []testutil.TestField{
				{Name: "leaf", Number: 1, TypeName: "int64", OneofIndex: 0},
				{Name: "child", Number: 2, TypeName: "a.Node", OneofIndex: 0},
			}},
		},
	}}})
	code := normalize(out["github.com/test/gen/go/a/lean/a.lean.go"])
	for _, want := range []string{
		"type Node struct { Kind isNode_Kind }",
		"type isNode_Kind interface { isNode_Kind() }",
		"type Node_Leaf struct { Leaf int64 }",
		"type Node_Child struct { Child Node }", // a value message holding itself through a oneof is fine
		"func (*Node_Child) isNode_Kind() {}",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
}

func TestGenerateFlatOneof(t *testing.T) {
	out := generate(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "a.proto", Pkg: "a",
		Messages: []testutil.TestMessage{
			{Name: "Point", Options: value(), Fields: []testutil.TestField{{Name: "x", Number: 1, TypeName: "int64"}}},
			{Name: "Lit", Oneofs: []string{"value"}, OneofOptions: flat("value"), Fields: []testutil.TestField{
				{Name: "s", Number: 1, TypeName: "string", OneofIndex: 0},
				{Name: "i", Number: 7, TypeName: "int64", OneofIndex: 0},
				{Name: "at", Number: 3, TypeName: "a.Point", OneofIndex: 0},
				{Name: "next", Number: 4, TypeName: "a.Lit", OneofIndex: 0},
			}},
		},
	}}})
	code := normalize(out["github.com/test/gen/go/a/lean/a.lean.go"])
	for _, want := range []string{
		"S string I int64 At Point Next *Lit }", // every member is a field, value messages by value
		"Value Lit_Value_case",
		"type Lit_Value_case int32",
		"Lit_Value_not_set_case Lit_Value_case = 0",
		"Lit_I_case Lit_Value_case = 7", // the constant is the field number
		"func (m *Lit) clearValue() { m.S = \"\" m.I = 0 m.At = Point{} m.Next = nil }",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	for _, unwanted := range []string{"isLit_Value", "type Lit_S struct"} {
		if strings.Contains(code, unwanted) {
			t.Errorf("a flat oneof shouldn't generate %q", unwanted)
		}
	}
}
