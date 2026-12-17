// Package request saves a CodeGeneratorRequest as protojson and reads it back, with every
// option intact.
//
// A request's options hold extensions such as mcp.v1.mcp_tool and google.api.http. Their Go
// types aren't linked here, so a plain protojson round trip would drop them as unknown fields.
// The request carries the files that declare them, so both directions resolve extensions
// from its own descriptors instead.
package request

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Encode returns req as multiline protojson. It fails if any option still holds a field no
// file in req declares, rather than drop it.
func Encode(req *pluginpb.CodeGeneratorRequest) ([]byte, error) {
	types, err := typesOf(req.ProtoFile)
	if err != nil {
		return nil, err
	}
	// Reparse with the request's own extensions, so options keep them as fields.
	b, err := proto.Marshal(req)
	if err != nil {
		return nil, err
	}
	resolved := &pluginpb.CodeGeneratorRequest{}
	if err := (proto.UnmarshalOptions{Resolver: types}).Unmarshal(b, resolved); err != nil {
		return nil, err
	}
	// buf adds its own extension to source_code_info, declared in no file it sends. No
	// generator reads it.
	for _, f := range resolved.ProtoFile {
		if f.SourceCodeInfo != nil {
			f.SourceCodeInfo.ProtoReflect().SetUnknown(nil)
		}
	}
	if path := firstUnknown(resolved.ProtoReflect(), string(resolved.ProtoReflect().Descriptor().Name())); path != "" {
		return nil, fmt.Errorf("%s holds a field no file in the request declares", path)
	}
	return protojson.MarshalOptions{Multiline: true, Resolver: types}.Marshal(resolved)
}

// Decode reads a request Encode wrote.
func Decode(data []byte) (*pluginpb.CodeGeneratorRequest, error) {
	// The first pass reads the files and skips extensions, which it can't resolve yet.
	files := &pluginpb.CodeGeneratorRequest{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(data, files); err != nil {
		return nil, err
	}
	types, err := typesOf(files.ProtoFile)
	if err != nil {
		return nil, err
	}
	req := &pluginpb.CodeGeneratorRequest{}
	if err := (protojson.UnmarshalOptions{Resolver: types}).Unmarshal(data, req); err != nil {
		return nil, err
	}
	return req, nil
}

// typesOf returns the messages and extensions that files declare.
func typesOf(files []*descriptorpb.FileDescriptorProto) (*dynamicpb.Types, error) {
	reg, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: files})
	if err != nil {
		return nil, err
	}
	return dynamicpb.NewTypes(reg), nil
}

// firstUnknown returns the path of the first message under m with unknown fields, or "".
func firstUnknown(m protoreflect.Message, path string) string {
	if len(m.GetUnknown()) > 0 {
		return path
	}
	var found string
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Message() == nil || fd.IsMap() {
			return true
		}
		name := path + "." + string(fd.Name())
		if fd.IsList() {
			for i := 0; i < v.List().Len() && found == ""; i++ {
				found = firstUnknown(v.List().Get(i).Message(), fmt.Sprintf("%s[%d]", name, i))
			}
		} else {
			found = firstUnknown(v.Message(), name)
		}
		return found == ""
	})
	return found
}
