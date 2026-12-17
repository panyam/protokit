package request

import (
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// withOption returns a request whose one file carries option 50000 on its FileOptions, as a
// string. The descriptor.proto it extends comes along, with the extension declared only when
// declare is true.
func withOption(declare bool) *pluginpb.CodeGeneratorRequest {
	var raw []byte
	raw = protowire.AppendTag(raw, 50000, protowire.BytesType)
	raw = protowire.AppendString(raw, "kept")
	opts := &descriptorpb.FileOptions{}
	opts.ProtoReflect().SetUnknown(raw)
	file := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("a.proto"),
		Package:    proto.String("a"),
		Dependency: []string{"google/protobuf/descriptor.proto"},
		Options:    opts,
		Syntax:     proto.String("proto3"),
	}
	if declare {
		file.Extension = []*descriptorpb.FieldDescriptorProto{{
			Name:     proto.String("tag"),
			Number:   proto.Int32(50000),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			Extendee: proto.String(".google.protobuf.FileOptions"),
			JsonName: proto.String("tag"),
		}}
	}
	return &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"a.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{descriptorFile(), file},
	}
}

func descriptorFile() *descriptorpb.FileDescriptorProto {
	return protodesc.ToFileDescriptorProto(descriptorpb.File_google_protobuf_descriptor_proto)
}

func TestRoundTripKeepsOptions(t *testing.T) {
	req := withOption(true)
	data, err := Encode(req)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"[a.tag]"`)
	back, err := Decode(data)
	require.NoError(t, err)
	// back holds the option as a resolved extension, req as unknown bytes, so compare the wire
	// form protoc-gen-mcp reads.
	det := proto.MarshalOptions{Deterministic: true}
	want, err := det.Marshal(req)
	require.NoError(t, err)
	got, err := det.Marshal(back)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestEncodeRefusesUndeclaredOption(t *testing.T) {
	_, err := Encode(withOption(false))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "proto_file[1].options")
}
