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

package convert

import (
	"testing"

	"github.com/panyam/protokit/testutil"
	"google.golang.org/protobuf/compiler/protogen"
)

func TestMatchOneofColumn(t *testing.T) {
	req := testutil.BuildCodeGeneratorRequest(t, &testutil.TestProtoSet{Files: []testutil.TestFile{
		{Name: "google/protobuf/any.proto", Pkg: "google.protobuf", Messages: []testutil.TestMessage{
			{Name: "Any", Fields: []testutil.TestField{{Name: "type_url", Number: 1, TypeName: "string"}}},
		}},
		{Name: "ev.proto", Pkg: "ev", Messages: []testutil.TestMessage{
			{Name: "Event", Oneofs: []string{"payload", "extra"}, Fields: []testutil.TestField{
				{Name: "note", Number: 1, TypeName: "string", OneofIndex: 0},
				{Name: "count", Number: 2, TypeName: "int64", OneofIndex: 0},
				{Name: "tag", Number: 3, TypeName: "string", OneofIndex: 1},
				{Name: "maybe", Number: 4, TypeName: "string", Optional: true},
			}},
			{Name: "EventRow", Fields: []testutil.TestField{
				{Name: "payload", Number: 1, TypeName: "google.protobuf.Any"},
				{Name: "extra", Number: 2, TypeName: "bytes"},
				{Name: "other", Number: 3, TypeName: "bytes"},
				{Name: "_maybe", Number: 4, TypeName: "bytes"},
			}},
			{Name: "WrongType", Fields: []testutil.TestField{
				{Name: "payload", Number: 1, TypeName: "string"},
				{Name: "extra", Number: 2, TypeName: "bytes", Repeated: true},
			}},
		}},
	}})
	// testutil doesn't write imports, so ev.proto imports any.proto here.
	req.ProtoFile[1].Dependency = []string{"google/protobuf/any.proto"}
	plugin, err := protogen.Options{}.New(req)
	if err != nil {
		t.Fatal(err)
	}
	msgs := map[string]*protogen.Message{}
	for _, f := range plugin.Files {
		for _, m := range f.Messages {
			msgs[string(m.Desc.Name())] = m
		}
	}
	event := msgs["Event"]
	want := map[string]string{
		"payload": "payload", // an Any column named after the oneof
		"extra":   "extra",   // a bytes column named after the oneof
		"other":   "",        // no oneof by that name
		"_maybe":  "",        // proto3 optional's synthetic oneof
	}
	for _, f := range msgs["EventRow"].Fields {
		got := ""
		if o := MatchOneofColumn(event, f); o != nil {
			got = string(o.Desc.Name())
		}
		if got != want[string(f.Desc.Name())] {
			t.Errorf("MatchOneofColumn(%s) = %q, want %q", f.Desc.Name(), got, want[string(f.Desc.Name())])
		}
	}
	for _, f := range msgs["WrongType"].Fields {
		if o := MatchOneofColumn(event, f); o != nil {
			t.Errorf("MatchOneofColumn(WrongType.%s) = %s, want nil: a string or repeated column can't hold a oneof", f.Desc.Name(), o.Desc.Name())
		}
	}
	if MatchOneofColumn(nil, msgs["EventRow"].Fields[0]) != nil {
		t.Error("a nil source should match nothing")
	}
}
