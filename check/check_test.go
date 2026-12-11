package check

import (
	"reflect"
	"testing"

	"github.com/panyam/protokit/core"
	corev1 "github.com/panyam/protokit/protos/gen/protokit/core/v1"
	"github.com/panyam/protokit/testutil"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func value() *descriptorpb.MessageOptions {
	o := &descriptorpb.MessageOptions{}
	proto.SetExtension(o, corev1.E_Message, &corev1.MessageOptions{Value: proto.Bool(true)})
	return o
}

func nullable() *descriptorpb.FieldOptions {
	o := &descriptorpb.FieldOptions{}
	proto.SetExtension(o, corev1.E_Field, &corev1.FieldOptions{Nullable: true})
	return o
}

func field(name string, num int32, typ string) testutil.TestField {
	return testutil.TestField{Name: name, Number: num, TypeName: typ}
}

func cycles(t *testing.T, msgs ...testutil.TestMessage) []string {
	t.Helper()
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{
		{Name: "a.proto", Pkg: "a", Messages: msgs},
	}})
	var out []string
	for _, c := range ValueCycles(plugin.Files, core.EmbedsValue) {
		out = append(out, c.String())
	}
	return out
}

func TestValueCycles(t *testing.T) {
	tests := []struct {
		name string
		msgs []testutil.TestMessage
		want []string
	}{
		{
			name: "a value message holding itself",
			msgs: []testutil.TestMessage{{Name: "Node", Options: value(), Fields: []testutil.TestField{field("left", 1, "a.Node")}}},
			want: []string{"a.Node.left -> a.Node"},
		},
		{
			name: "a repeated field breaks the loop",
			msgs: []testutil.TestMessage{{Name: "Node", Options: value(), Fields: []testutil.TestField{
				{Name: "kids", Number: 1, TypeName: "a.Node", Repeated: true},
			}}},
		},
		{
			name: "a map field breaks the loop",
			msgs: []testutil.TestMessage{{Name: "Node", Options: value(), Fields: []testutil.TestField{
				{Name: "named", Number: 1, TypeName: "a.Node", IsMap: true, MapKeyType: "string"},
			}}},
		},
		{
			name: "a nullable field breaks the loop",
			msgs: []testutil.TestMessage{{Name: "Node", Options: value(), Fields: []testutil.TestField{
				{Name: "parent", Number: 1, TypeName: "a.Node", Options: nullable()},
			}}},
		},
		{
			name: "two value messages holding each other",
			msgs: []testutil.TestMessage{
				{Name: "B", Options: value(), Fields: []testutil.TestField{field("a", 1, "a.A")}},
				{Name: "A", Options: value(), Fields: []testutil.TestField{field("b", 1, "a.B")}},
			},
			want: []string{"a.A.b -> a.B.a -> a.A"},
		},
		{
			name: "a pointer message in the loop breaks it",
			msgs: []testutil.TestMessage{
				{Name: "A", Options: value(), Fields: []testutil.TestField{field("b", 1, "a.B")}},
				{Name: "B", Fields: []testutil.TestField{field("a", 1, "a.A")}},
			},
		},
		{
			name: "three hops, entered from the middle",
			msgs: []testutil.TestMessage{
				{Name: "Mid", Options: value(), Fields: []testutil.TestField{field("last", 1, "a.Last")}},
				{Name: "Last", Options: value(), Fields: []testutil.TestField{field("first", 1, "a.First")}},
				{Name: "First", Options: value(), Fields: []testutil.TestField{field("mid", 1, "a.Mid")}},
			},
			want: []string{"a.First.mid -> a.Mid.last -> a.Last.first -> a.First"},
		},
		{
			name: "a value message reached from a loop it isn't part of",
			msgs: []testutil.TestMessage{
				{Name: "Outer", Options: value(), Fields: []testutil.TestField{field("node", 1, "a.Node")}},
				{Name: "Node", Options: value(), Fields: []testutil.TestField{field("self", 1, "a.Node")}},
			},
			want: []string{"a.Node.self -> a.Node"},
		},
		{
			name: "values without a loop",
			msgs: []testutil.TestMessage{
				{Name: "Point", Options: value(), Fields: []testutil.TestField{field("x", 1, "int64")}},
				{Name: "Box", Options: value(), Fields: []testutil.TestField{field("min", 1, "a.Point"), field("max", 2, "a.Point")}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cycles(t, tt.msgs...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ValueCycles = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValueCyclesUsesEmbeds(t *testing.T) {
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "a.proto", Pkg: "a",
		Messages: []testutil.TestMessage{{Name: "Node", Fields: []testutil.TestField{field("left", 1, "a.Node")}}},
	}}})
	all := func(*protogen.Field) bool { return true }
	if got := ValueCycles(plugin.Files, all); len(got) != 1 || got[0].String() != "a.Node.left -> a.Node" {
		t.Errorf("ValueCycles with an embeds that accepts every field = %v", got)
	}
	if got := ValueCycles(plugin.Files, core.EmbedsValue); got != nil {
		t.Errorf("ValueCycles on a pointer message = %v, want nil", got)
	}
}
