package graph

import (
	"errors"
	"reflect"
	"testing"

	"github.com/panyam/protokit/testutil"
	"google.golang.org/protobuf/compiler/protogen"
)

// library builds lib.Author, lib.Book, lib.Publisher, lib.Tag and lib.Known, and the targets
// lib.AuthorGorm and lib.BookGorm. BookGorm references Author (paired), Publisher (unpaired),
// a map of Tag (unpaired) and Known.
func library(t *testing.T) map[string]*protogen.Message {
	t.Helper()
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "lib.proto",
		Pkg:  "lib",
		Messages: []testutil.TestMessage{
			{Name: "Author", Fields: []testutil.TestField{{Name: "name", Number: 1, TypeName: "string"}}},
			{Name: "Book", Fields: []testutil.TestField{{Name: "title", Number: 1, TypeName: "string"}}},
			{Name: "Publisher", Fields: []testutil.TestField{{Name: "name", Number: 1, TypeName: "string"}}},
			{Name: "Tag", Fields: []testutil.TestField{{Name: "name", Number: 1, TypeName: "string"}}},
			{Name: "Known", Fields: []testutil.TestField{{Name: "name", Number: 1, TypeName: "string"}}},
			{Name: "AuthorGorm", Fields: []testutil.TestField{{Name: "name", Number: 1, TypeName: "string"}}},
			{Name: "BookGorm", Fields: []testutil.TestField{
				{Name: "author", Number: 1, TypeName: "lib.Author"},
				{Name: "publisher", Number: 2, TypeName: "lib.Publisher"},
				{Name: "tags", Number: 3, TypeName: "lib.Tag", IsMap: true, MapKeyType: "string"},
				{Name: "known", Number: 4, TypeName: "lib.Known"},
				{Name: "count", Number: 5, TypeName: "int32"},
			}},
		},
	}}})
	msgs := map[string]*protogen.Message{}
	for _, f := range plugin.Files {
		for _, m := range f.Messages {
			msgs[string(m.Desc.Name())] = m
		}
	}
	return msgs
}

func upper(m *protogen.Message) string { return string(m.Desc.Name()) + "X" }

func TestIndexLookups(t *testing.T) {
	m := library(t)
	x := NewIndex([]Pair{
		{Source: m["Author"], Target: m["AuthorGorm"]},
		{Source: m["Book"], Target: m["BookGorm"]},
		{Target: m["Publisher"]},
	}, upper)

	if got := x.LookupTarget(m["Author"]); got != m["AuthorGorm"] {
		t.Errorf("LookupTarget(Author) = %v, want AuthorGorm", got)
	}
	if got := x.LookupTarget(m["Tag"]); got != nil {
		t.Errorf("LookupTarget(Tag) = %v, want nil", got)
	}
	if got := x.LookupTarget(nil); got != nil {
		t.Errorf("LookupTarget(nil) = %v, want nil", got)
	}
	if got := x.StructName(m["BookGorm"]); got != "BookGormX" {
		t.Errorf("StructName(BookGorm) = %q, want BookGormX", got)
	}
	if got := x.StructName(m["Publisher"]); got != "" {
		t.Errorf("StructName(Publisher) = %q, want empty: a pair without a source names nothing", got)
	}
	if !x.IsTarget(m["AuthorGorm"]) || x.IsTarget(m["Author"]) {
		t.Errorf("IsTarget: AuthorGorm should be a target and Author should not")
	}
	if !x.HasConverter("Book", "BookGormX") {
		t.Errorf("HasConverter(Book, BookGormX) = false, want true")
	}
	if x.HasConverter("lib.Book", "BookGormX") {
		t.Errorf("HasConverter takes the short source name, so lib.Book should not match")
	}
	if x.HasConverter("Book", "AuthorGormX") {
		t.Errorf("HasConverter(Book, AuthorGormX) = true, want false")
	}
	if got := x.ConverterCount(); got != 2 {
		t.Errorf("ConverterCount() = %d, want 2", got)
	}
}

func TestMissingTypes(t *testing.T) {
	m := library(t)
	x := NewIndex([]Pair{
		{Source: m["Author"], Target: m["AuthorGorm"]},
		{Source: m["Book"], Target: m["BookGorm"]},
	}, upper)
	targetFields := func(p Pair) ([]*protogen.Field, error) { return p.Target.Fields, nil }
	isKnown := func(msg *protogen.Message) bool { return msg.Desc.Name() == "Known" }

	got, err := x.MissingTypes(targetFields, isKnown)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"lib.Publisher", "lib.Tag"}; !reflect.DeepEqual(got, want) {
		t.Errorf("MissingTypes = %v, want %v", got, want)
	}

	got, _ = x.MissingTypes(targetFields, nil)
	if want := []string{"lib.Known", "lib.Publisher", "lib.Tag"}; !reflect.DeepEqual(got, want) {
		t.Errorf("MissingTypes with no isKnown = %v, want %v", got, want)
	}

	boom := errors.New("boom")
	if _, err := x.MissingTypes(func(Pair) ([]*protogen.Field, error) { return nil, boom }, nil); !errors.Is(err, boom) {
		t.Errorf("MissingTypes error = %v, want boom", err)
	}
}

func TestMissingTypesCountsTargetOnlyPairs(t *testing.T) {
	m := library(t)
	x := NewIndex([]Pair{{Target: m["BookGorm"]}}, upper)
	got, _ := x.MissingTypes(func(p Pair) ([]*protogen.Field, error) { return p.Target.Fields, nil }, nil)
	if want := []string{"lib.Author", "lib.Known", "lib.Publisher", "lib.Tag"}; !reflect.DeepEqual(got, want) {
		t.Errorf("MissingTypes = %v, want %v", got, want)
	}
}

func TestConverterCountAndAbsentConverters(t *testing.T) {
	m := library(t)
	if got := NewIndex(nil, upper).ConverterCount(); got != 0 {
		t.Errorf("empty index ConverterCount() = %d, want 0", got)
	}
	x := NewIndex([]Pair{{Source: m["Author"], Target: m["AuthorGorm"]}}, upper)
	if got := x.ConverterCount(); got != 1 {
		t.Errorf("single pair ConverterCount() = %d, want 1", got)
	}
	if x.HasConverter("Tag", "TagX") {
		t.Errorf("HasConverter(Tag, TagX) = true for a type with no pair")
	}
}
