package core

import (
	"testing"

	corev1 "github.com/panyam/protokit/protos/gen/protokit/core/v1"
	"github.com/panyam/protokit/testutil"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func msgOpts(value bool) *descriptorpb.MessageOptions {
	o := &descriptorpb.MessageOptions{}
	proto.SetExtension(o, corev1.E_Message, &corev1.MessageOptions{Value: proto.Bool(value)})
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

func valueDefault() *descriptorpb.FileOptions {
	o := &descriptorpb.FileOptions{}
	proto.SetExtension(o, corev1.E_File, &corev1.FileOptions{ValueDefault: true})
	return o
}

// build makes geom.proto, whose Point is a value, and dflt.proto, whose file default makes its
// messages values unless one opts out.
func build(t *testing.T) map[string]*protogen.Message {
	t.Helper()
	pt := []testutil.TestField{{Name: "x", Number: 1, TypeName: "int64"}}
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{
		{
			Name: "geom.proto",
			Pkg:  "geom",
			Messages: []testutil.TestMessage{
				{Name: "Point", Fields: pt, Options: msgOpts(true)},
				{Name: "Plain", Fields: pt},
				{Name: "Kept", Fields: pt, Options: keepUnknown()},
				{Name: "Pin", Fields: []testutil.TestField{
					{Name: "loc", Number: 1, TypeName: "geom.Point"},
					{Name: "label", Number: 2, TypeName: "geom.Point", Options: nullable()},
					{Name: "path", Number: 3, TypeName: "geom.Point", Repeated: true},
					{Name: "named", Number: 4, TypeName: "geom.Point", IsMap: true, MapKeyType: "string"},
					{Name: "other", Number: 5, TypeName: "geom.Plain"},
					{Name: "n", Number: 6, TypeName: "int32"},
				}},
			},
		},
		{
			Name:    "dflt.proto",
			Pkg:     "dflt",
			Options: valueDefault(),
			Messages: []testutil.TestMessage{
				{Name: "Box", Fields: pt},
				{Name: "Node", Fields: pt, Options: msgOpts(false)},
			},
		},
	}})
	msgs := map[string]*protogen.Message{}
	for _, f := range plugin.Files {
		for _, m := range f.Messages {
			msgs[string(m.Desc.Name())] = m
			for _, n := range m.Messages {
				msgs[string(n.Desc.Name())] = n
			}
		}
	}
	return msgs
}

func TestIsValue(t *testing.T) {
	m := build(t)
	if m["NamedEntry"] == nil {
		t.Fatal("fixture has no NamedEntry map entry message")
	}
	for name, want := range map[string]bool{
		"Point":      true,  // message option
		"Plain":      false, // no option, no file default
		"Box":        true,  // file default
		"Node":       false, // message option false beats the file default
		"NamedEntry": false, // map entries are never values
	} {
		if got := IsValue(m[name]); got != want {
			t.Errorf("IsValue(%s) = %v, want %v", name, got, want)
		}
	}
	if IsValue(nil) {
		t.Error("IsValue(nil) = true")
	}
}

func TestEmbedsValue(t *testing.T) {
	pin := build(t)["Pin"]
	want := map[string]struct{ nullable, embeds bool }{
		"loc":   {false, true},  // singular value field
		"label": {true, false},  // nullable keeps the pointer
		"path":  {false, false}, // repeated: []Point, behind a slice
		"named": {false, false}, // map: behind a map
		"other": {false, false}, // Plain isn't a value
		"n":     {false, false}, // not a message
	}
	for _, f := range pin.Fields {
		name := string(f.Desc.Name())
		if got := IsNullable(f); got != want[name].nullable {
			t.Errorf("IsNullable(%s) = %v, want %v", name, got, want[name].nullable)
		}
		if got := EmbedsValue(f); got != want[name].embeds {
			t.Errorf("EmbedsValue(%s) = %v, want %v", name, got, want[name].embeds)
		}
	}
}

func TestKeepsUnknown(t *testing.T) {
	m := build(t)
	for name, want := range map[string]bool{"Kept": true, "Plain": false, "Point": false} {
		if got := KeepsUnknown(m[name]); got != want {
			t.Errorf("KeepsUnknown(%s) = %v, want %v", name, got, want)
		}
	}
	if IsValue(m["Kept"]) {
		t.Error("keep_unknown alone shouldn't make a message a value")
	}
}

func flat() map[string]*descriptorpb.OneofOptions {
	o := &descriptorpb.OneofOptions{}
	proto.SetExtension(o, corev1.E_Oneof, &corev1.OneofOptions{Flat: true})
	return map[string]*descriptorpb.OneofOptions{"flat": o}
}

func TestIsFlat(t *testing.T) {
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "u.proto",
		Pkg:  "u",
		Messages: []testutil.TestMessage{{
			Name:         "U",
			Oneofs:       []string{"flat", "boxed"},
			OneofOptions: flat(),
			Fields: []testutil.TestField{
				{Name: "a", Number: 1, TypeName: "string", OneofIndex: 0},
				{Name: "b", Number: 2, TypeName: "string", OneofIndex: 1},
				{Name: "c", Number: 3, TypeName: "string", Optional: true},
			},
		}},
	}}})
	m := plugin.Files[0].Messages[0]
	got := map[string]bool{}
	for _, o := range m.Oneofs {
		got[string(o.Desc.Name())] = IsFlat(o)
	}
	want := map[string]bool{"flat": true, "boxed": false, "_c": false}
	for name, w := range want {
		if g, ok := got[name]; !ok || g != w {
			t.Errorf("IsFlat(%s) = %v (found %v), want %v", name, g, ok, w)
		}
	}
	if IsFlat(nil) {
		t.Error("IsFlat(nil) = true")
	}
}

func snakeWords(words ...string) *descriptorpb.FileOptions {
	o := &descriptorpb.FileOptions{}
	proto.SetExtension(o, corev1.E_File, &corev1.FileOptions{SnakeWords: words})
	return o
}

// TestSnakeWords checks that a package's words come from every file in it, once each, and that
// another package's words stay out.
func TestSnakeWords(t *testing.T) {
	pt := []testutil.TestField{{Name: "x", Number: 1, TypeName: "int64"}}
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{
		{Name: "auth/a.proto", Pkg: "auth", Options: snakeWords("OAuth2", "gRPC"), Messages: []testutil.TestMessage{{Name: "A", Fields: pt}}},
		{Name: "auth/b.proto", Pkg: "auth", Messages: []testutil.TestMessage{{Name: "B", Fields: pt}}},
		{Name: "auth/c.proto", Pkg: "auth", Options: snakeWords("IPv6", "OAuth2"), Messages: []testutil.TestMessage{{Name: "C", Fields: pt}}},
		{Name: "geo/d.proto", Pkg: "geo", Options: snakeWords("S2"), Messages: []testutil.TestMessage{{Name: "D", Fields: pt}}},
		{Name: "plain/e.proto", Pkg: "plain", Messages: []testutil.TestMessage{{Name: "E", Fields: pt}}},
	}})
	files := map[string]*protogen.File{}
	for _, f := range plugin.Files {
		files[f.Desc.Path()] = f
	}

	for _, name := range []string{"auth/a.proto", "auth/b.proto", "auth/c.proto"} {
		got := SnakeWords(plugin, files[name])
		want := []string{"OAuth2", "gRPC", "IPv6"}
		if len(got) != len(want) {
			t.Fatalf("SnakeWords(%s) = %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("SnakeWords(%s) = %v, want %v", name, got, want)
				break
			}
		}
	}
	if got := SnakeWords(plugin, files["geo/d.proto"]); len(got) != 1 || got[0] != "S2" {
		t.Errorf("SnakeWords(geo/d.proto) = %v, want [S2]", got)
	}
	if got := SnakeWords(plugin, files["plain/e.proto"]); len(got) != 0 {
		t.Errorf("SnakeWords(plain/e.proto) = %v, want none", got)
	}
	if got := SnakeWords(nil, nil); got != nil {
		t.Errorf("SnakeWords(nil, nil) = %v, want nil", got)
	}
}
