package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// The module can't import grpc, so these tests build a google.rpc.Status at runtime and wrap it
// in an error shaped like grpc's *status.Error. The fixture module in mcp/tests runs the same
// cases against real grpc errors.

var statusDesc = func() protoreflect.MessageDescriptor {
	fdp := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("fake/google/rpc/status.proto"),
		Package:    proto.String("google.rpc"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"google/protobuf/any.proto"},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Status"),
			Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("code"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), JsonName: proto.String("code")},
				{Name: proto.String("message"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), JsonName: proto.String("message")},
				{Name: proto.String("details"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(), TypeName: proto.String(".google.protobuf.Any"), JsonName: proto.String("details")},
			},
		}},
	}
	fd, err := protodesc.NewFile(fdp, protoregistry.GlobalFiles)
	if err != nil {
		panic(err)
	}
	return fd.Messages().Get(0)
}()

type fakeStatus struct{ p proto.Message }

func (s *fakeStatus) Proto() proto.Message { return s.p }

type fakeStatusError struct{ st *fakeStatus }

func (e *fakeStatusError) Error() string { return "rpc error" }

func (e *fakeStatusError) GRPCStatus() *fakeStatus { return e.st }

func newStatusError(t *testing.T, code int32, message string, details ...proto.Message) error {
	t.Helper()
	m := dynamicpb.NewMessage(statusDesc)
	fds := statusDesc.Fields()
	m.Set(fds.ByName("code"), protoreflect.ValueOfInt32(code))
	m.Set(fds.ByName("message"), protoreflect.ValueOfString(message))
	list := m.Mutable(fds.ByName("details")).List()
	for _, d := range details {
		a, err := anypb.New(d)
		require.NoError(t, err)
		list.Append(protoreflect.ValueOfMessage(a.ProtoReflect()))
	}
	return &fakeStatusError{st: &fakeStatus{p: m}}
}

func structured(t *testing.T, result ToolResult) map[string]any {
	t.Helper()
	require.NotNil(t, result.StructuredContent)
	raw, _ := json.Marshal(result.StructuredContent)
	var data map[string]any
	require.NoError(t, json.Unmarshal(raw, &data))
	return data
}

// TestRPCErrorPlain verifies that non-gRPC errors produce a plain error result.
func TestRPCErrorPlain(t *testing.T) {
	result, err := RPCError(errors.New("permission denied"))
	require.NoError(t, err)
	assert.True(t, result.IsError)
	require.Len(t, result.Content, 1)
	assert.Equal(t, "permission denied", result.Content[0].Text)
	assert.Nil(t, result.StructuredContent)
}

// TestRPCErrorGRPCStatus verifies that gRPC status errors produce structured
// error content with the code and message preserved.
func TestRPCErrorGRPCStatus(t *testing.T) {
	result, err := RPCError(newStatusError(t, 5, "user not found"))
	require.NoError(t, err)
	assert.True(t, result.IsError)
	require.Len(t, result.Content, 1)
	assert.Equal(t, "user not found", result.Content[0].Text)
	data := structured(t, result)
	assert.Equal(t, "NotFound", data["code"])
	assert.Equal(t, "user not found", data["message"])
	assert.NotContains(t, data, "details")
}

// TestRPCErrorGRPCStatusWithDetails verifies that gRPC status details
// (proto Any messages) are extracted and included as structured JSON.
func TestRPCErrorGRPCStatusWithDetails(t *testing.T) {
	result, err := RPCError(newStatusError(t, 10, "version conflict", wrapperspb.String("current_version=5")))
	require.NoError(t, err)
	data := structured(t, result)
	assert.Equal(t, "Aborted", data["code"])
	details, ok := data["details"].([]any)
	require.True(t, ok, "details should be an array, got %T", data["details"])
	require.Len(t, details, 1)
	// StringValue unwraps to its scalar value via protojson.
	assert.Equal(t, "current_version=5", details[0])
}

// TestRPCErrorWrappedStatus checks grpc's rule for a status under a wrapper: the code comes
// from the status, and the message is the whole wrapped text.
func TestRPCErrorWrappedStatus(t *testing.T) {
	wrapped := fmt.Errorf("loading book: %w", newStatusError(t, 5, "user not found"))
	result, err := RPCError(wrapped)
	require.NoError(t, err)
	data := structured(t, result)
	assert.Equal(t, "NotFound", data["code"])
	assert.Equal(t, "loading book: rpc error", data["message"])

	joined := errors.Join(errors.New("first"), newStatusError(t, 14, "down"))
	result, err = RPCError(joined)
	require.NoError(t, err)
	assert.Equal(t, "Unavailable", structured(t, result)["code"])
}

// TestRPCErrorNilStatus checks that an error whose GRPCStatus returns nil is a plain error, as
// in grpc's status.FromError.
func TestRPCErrorNilStatus(t *testing.T) {
	result, err := RPCError(&fakeStatusError{})
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Nil(t, result.StructuredContent)
	assert.Equal(t, "rpc error", result.Content[0].Text)
}

func TestCodeName(t *testing.T) {
	assert.Equal(t, "OK", codeName(0))
	assert.Equal(t, "Unauthenticated", codeName(16))
	assert.Equal(t, "Code(99)", codeName(99))
}
