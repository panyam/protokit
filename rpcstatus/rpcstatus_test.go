package rpcstatus

import (
	"errors"
	"fmt"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// The root module can't import grpc, so these tests build a google.rpc.Status at runtime and wrap
// it in an error shaped like grpc's *status.Error. mcp/tests runs the same cases against real
// grpc errors.

var statusDesc = func() protoreflect.MessageDescriptor {
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	fdp := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("fake/google/rpc/status.proto"),
		Package:    proto.String("google.rpc"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"google/protobuf/any.proto"},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Status"),
			Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("code"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(), Label: opt},
				{Name: proto.String("message"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: opt},
				{Name: proto.String("details"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(), TypeName: proto.String(".google.protobuf.Any")},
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
		if err != nil {
			t.Fatal(err)
		}
		list.Append(protoreflect.ValueOfMessage(a.ProtoReflect()))
	}
	return &fakeStatusError{st: &fakeStatus{p: m}}
}

func TestFromError(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		ok      bool
		code    int32
		message string
		details int
	}{
		{"plain", errors.New("boom"), false, 0, "", 0},
		{"nil", nil, false, 0, "", 0},
		{"status", newStatusError(t, NotFound, "no user"), true, NotFound, "no user", 0},
		{"details", newStatusError(t, Aborted, "conflict", wrapperspb.String("v=5")), true, Aborted, "conflict", 1},
		{"wrapped", fmt.Errorf("loading: %w", newStatusError(t, NotFound, "no user")), true, NotFound, "loading: rpc error", 0},
		{"joined", errors.Join(errors.New("first"), newStatusError(t, Unavailable, "down")), true, Unavailable, "first\nrpc error", 0},
		{"nil status", &fakeStatusError{}, false, 0, "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st, ok := FromError(c.err)
			if ok != c.ok || st.Code != c.code || st.Message != c.message || len(st.Details) != c.details {
				t.Fatalf("FromError = %+v, %v; want code %d, message %q, %d details, ok %v", st, ok, c.code, c.message, c.details, c.ok)
			}
		})
	}
}

func TestCodeName(t *testing.T) {
	for c, want := range map[int32]string{OK: "OK", NotFound: "NotFound", Unauthenticated: "Unauthenticated", 99: "Code(99)"} {
		if got := CodeName(c); got != want {
			t.Errorf("CodeName(%d) = %q, want %q", c, got, want)
		}
	}
}
