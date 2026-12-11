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

package converters

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestOneofJSONRoundTrip(t *testing.T) {
	// ListValue holds Values, whose kind is a oneof with scalar and message members.
	src := &structpb.ListValue{Values: []*structpb.Value{structpb.NewStringValue("x"), structpb.NewNumberValue(0)}}
	b, err := OneofToJSON(src)
	if err != nil {
		t.Fatal(err)
	}
	var got structpb.ListValue
	if err := OneofFromJSON(b, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(&got, src) {
		t.Errorf("round trip gave %v, want %v", &got, src)
	}
}

func TestOneofFromJSONEmptyAndUnknown(t *testing.T) {
	var empty wrapperspb.StringValue
	if err := OneofFromJSON(nil, &empty); err != nil || empty.Value != "" {
		t.Errorf("empty data: err %v, value %q, want no error and an empty message", err, empty.Value)
	}
	var v descriptorpb.FieldDescriptorProto
	if err := OneofFromJSON([]byte(`{"name":"x","notAField":1}`), &v); err != nil || v.GetName() != "x" {
		t.Errorf("unknown field: err %v, name %q, want no error and x", err, v.GetName())
	}
	if err := OneofFromJSON([]byte(`{`), &v); err == nil {
		t.Error("malformed JSON should fail")
	}
}
