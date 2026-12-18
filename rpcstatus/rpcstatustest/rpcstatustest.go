// Package rpcstatustest builds errors shaped like grpc's status errors, for tests in modules
// that can't import grpc. rpcstatus.FromError reads them as it reads grpc's own.
package rpcstatustest

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/anypb"
)

// statusDesc describes google.rpc.Status. The file gets its own path, so it never clashes with
// the real status.proto when a binary links both.
var statusDesc = func() protoreflect.MessageDescriptor {
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	fdp := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("protokit/rpcstatustest/status.proto"),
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

// Proto returns the google.rpc.Status, as grpc's *status.Status does.
func (s *fakeStatus) Proto() proto.Message { return s.p }

// StatusError is an error with a GRPCStatus method, as grpc's status errors have.
type StatusError struct{ st *fakeStatus }

// Error returns "rpc error". Code and message live in the status.
func (e *StatusError) Error() string { return "rpc error" }

// GRPCStatus returns the status, or nil for an error built with no status.
func (e *StatusError) GRPCStatus() *fakeStatus { return e.st }

// NilStatus returns an error whose GRPCStatus returns nil. grpc treats that as no status.
func NilStatus() error { return &StatusError{} }

// Error returns a status error with code, message and details. It panics if a detail can't go
// in an Any.
func Error(code int32, message string, details ...proto.Message) error {
	m := dynamicpb.NewMessage(statusDesc)
	fds := statusDesc.Fields()
	m.Set(fds.ByName("code"), protoreflect.ValueOfInt32(code))
	m.Set(fds.ByName("message"), protoreflect.ValueOfString(message))
	list := m.Mutable(fds.ByName("details")).List()
	for _, d := range details {
		a, err := anypb.New(d)
		if err != nil {
			panic(err)
		}
		list.Append(protoreflect.ValueOfMessage(a.ProtoReflect()))
	}
	return &StatusError{st: &fakeStatus{p: m}}
}
