package gotypes

import (
	"testing"

	"github.com/panyam/protokit/testutil"
	"github.com/panyam/protokit/wellknown"
	"google.golang.org/protobuf/compiler/protogen"
)

func TestScalarType(t *testing.T) {
	tests := []struct {
		name      string
		protoType string
		expected  string
	}{
		{"string", "string", "string"},
		{"int32", "int32", "int32"},
		{"int64", "int64", "int64"},
		{"uint32", "uint32", "uint32"},
		{"uint64", "uint64", "uint64"},
		{"bool", "bool", "bool"},
		{"float", "float", "float32"},
		{"double", "double", "float64"},
		{"bytes", "bytes", "[]byte"},
		{"sint32", "sint32", "int32"},
		{"sfixed32", "sfixed32", "int32"},
		{"sint64", "sint64", "int64"},
		{"sfixed64", "sfixed64", "int64"},
		{"fixed32", "fixed32", "uint32"},
		{"fixed64", "fixed64", "uint64"},
		{"unknown", "unknown_type", "interface{}"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ScalarType(tt.protoType)
			if result != tt.expected {
				t.Errorf("ScalarType(%q) = %q; want %q",
					tt.protoType, result, tt.expected)
			}
		})
	}
}

func TestFieldType(t *testing.T) {
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{
		{
			Name:  "lib.proto",
			Pkg:   "lib",
			Enums: []testutil.TestEnum{{Name: "Status", Values: []testutil.TestEnumValue{{Name: "UNKNOWN", Number: 0}}}},
			Messages: []testutil.TestMessage{
				{Name: "Author", Fields: []testutil.TestField{{Name: "name", Number: 1, TypeName: "string"}}},
				{Name: "Stamp", Fields: []testutil.TestField{{Name: "seconds", Number: 1, TypeName: "int64"}}},
				{Name: "Book", Fields: []testutil.TestField{
					{Name: "title", Number: 1, TypeName: "string"},
					{Name: "tags", Number: 2, TypeName: "string", Repeated: true},
					{Name: "author", Number: 3, TypeName: "lib.Author"},
					{Name: "authors", Number: 4, TypeName: "lib.Author", Repeated: true},
					{Name: "status", Number: 5, EnumType: "lib.Status"},
					{Name: "statuses", Number: 6, EnumType: "lib.Status", Repeated: true},
					{Name: "created", Number: 7, TypeName: "lib.Stamp"},
					{Name: "edits", Number: 8, TypeName: "lib.Stamp", Repeated: true},
					{Name: "named", Number: 9, TypeName: "lib.Author", IsMap: true, MapKeyType: "string"},
					{Name: "counts", Number: 10, TypeName: "int64", IsMap: true, MapKeyType: "int32"},
					{Name: "stamps", Number: 11, TypeName: "lib.Stamp", IsMap: true, MapKeyType: "string"},
					{Name: "data", Number: 12, TypeName: "bytes"},
				}},
			},
		},
	}})
	var book *protogen.Message
	for _, f := range plugin.Files {
		for _, m := range f.Messages {
			if m.Desc.Name() == "Book" {
				book = m
			}
		}
	}
	wk := wellknown.NewRegistry()
	wk.Register("lib.Stamp", "time.Time", "time", false)
	opts := Options{
		EnumPackage: "api",
		WellKnown:   wk,
		MessageType: func(m *protogen.Message) string { return string(m.Desc.Name()) + "GORM" },
	}

	want := map[string]string{
		"title":    "string",
		"tags":     "[]string",
		"author":   "AuthorGORM",
		"authors":  "[]AuthorGORM",
		"status":   "api.Status",
		"statuses": "[]api.Status",
		"created":  "time.Time",
		"edits":    "[]time.Time",
		"named":    "map[string]AuthorGORM",
		"counts":   "map[int32]int64",
		"stamps":   "map[string]StampGORM",
		"data":     "[]byte",
	}
	for _, f := range book.Fields {
		name := string(f.Desc.Name())
		if got := FieldType(f, opts); got != want[name] {
			t.Errorf("FieldType(%s) = %q, want %q", name, got, want[name])
		}
	}

	bare := Options{MessageType: opts.MessageType}
	for _, f := range book.Fields {
		switch f.Desc.Name() {
		case "status":
			if got := FieldType(f, bare); got != "Status" {
				t.Errorf("FieldType(status) with no EnumPackage = %q, want Status", got)
			}
		case "created":
			if got := FieldType(f, bare); got != "StampGORM" {
				t.Errorf("FieldType(created) with no WellKnown = %q, want StampGORM", got)
			}
		}
	}
}

func TestFieldTypeEnumHook(t *testing.T) {
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name:  "lib.proto",
		Pkg:   "lib",
		Enums: []testutil.TestEnum{{Name: "Status", Values: []testutil.TestEnumValue{{Name: "UNKNOWN", Number: 0}}}},
		Messages: []testutil.TestMessage{{Name: "Book", Fields: []testutil.TestField{
			{Name: "status", Number: 1, EnumType: "lib.Status"},
			{Name: "history", Number: 2, EnumType: "lib.Status", Repeated: true},
		}}},
	}}})
	book := plugin.Files[0].Messages[0]
	opts := Options{
		EnumPackage: "ignored",
		EnumType:    func(e *protogen.Enum) string { return "other." + string(e.GoIdent.GoName) },
		MessageType: func(m *protogen.Message) string { return string(m.Desc.Name()) },
	}
	if got := FieldType(book.Fields[0], opts); got != "other.Status" {
		t.Errorf("FieldType(status) with EnumType = %q, want other.Status", got)
	}
	if got := FieldType(book.Fields[1], opts); got != "[]other.Status" {
		t.Errorf("FieldType(history) with EnumType = %q, want []other.Status", got)
	}
}
