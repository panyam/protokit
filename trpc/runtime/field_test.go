package runtime

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// The tests use ListValue's repeated values and Struct's map of fields, since the runtime
// module has no fixture messages of its own. trpc/tests covers messages with json_name.

func TestMarshalField(t *testing.T) {
	list, _ := structpb.NewList([]any{"a", 1.0, map[string]any{"k": true}})
	st, _ := structpb.NewStruct(map[string]any{"b": "x", "a": 2.0})
	for _, c := range []struct {
		m     proto.Message
		field string
		want  string
	}{
		{list, "values", `["a",1,{"k":true}]`},
		{&structpb.ListValue{}, "values", `[]`},
		{st, "fields", `{"a":2,"b":"x"}`},
		{&structpb.Struct{}, "fields", `{}`},
	} {
		got, err := MarshalField(c.m, c.field)
		if err != nil || string(got) != c.want {
			t.Errorf("MarshalField(%v) = %s, %v; want %s", c.m, got, err, c.want)
		}
	}
}

func TestUnmarshalField(t *testing.T) {
	var list structpb.ListValue
	if err := UnmarshalField([]byte(` ["a", 1] `), &list, "values"); err != nil {
		t.Fatal(err)
	}
	if got := list.AsSlice(); len(got) != 2 || got[0] != "a" || got[1] != 1.0 {
		t.Errorf("list = %v", got)
	}

	var st structpb.Struct
	if err := UnmarshalField([]byte(`{"a":2}`), &st, "fields"); err != nil {
		t.Fatal(err)
	}
	if got := st.AsMap(); len(got) != 1 || got["a"] != 2.0 {
		t.Errorf("struct = %v", got)
	}

	for _, empty := range []string{"", "null", "  "} {
		list = structpb.ListValue{Values: []*structpb.Value{structpb.NewNullValue()}}
		if err := UnmarshalField([]byte(empty), &list, "values"); err != nil || len(list.Values) != 0 {
			t.Errorf("UnmarshalField(%q) = %v, left %v", empty, err, list.Values)
		}
	}
}

func TestFieldErrors(t *testing.T) {
	var e *Error
	err := UnmarshalField([]byte(`{"values":[]}`), &structpb.ListValue{}, "values")
	if !errors.As(err, &e) || e.Code != BadRequest || e.Message != `invalid input: input: want an array, got {"values":[]}` {
		t.Errorf("object for a list: %v", err)
	}
	err = UnmarshalField([]byte(`[1]`), &structpb.Struct{}, "fields")
	if !errors.As(err, &e) || e.Code != BadRequest || e.Message != "invalid input: input: want an object, got [1]" {
		t.Errorf("array for a map: %v", err)
	}

	if _, err := MarshalField(&structpb.ListValue{}, "nope"); err == nil {
		t.Error("MarshalField of a missing field succeeded")
	}
	if _, err := MarshalField(wrapperspb.String("x"), "value"); err == nil {
		t.Error("MarshalField of a singular field succeeded")
	}
	if err := UnmarshalField([]byte(`[]`), wrapperspb.String("x"), "value"); err == nil {
		t.Error("UnmarshalField of a singular field succeeded")
	}
}
