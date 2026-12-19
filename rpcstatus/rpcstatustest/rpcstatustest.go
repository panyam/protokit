// Package rpcstatustest builds errors shaped like grpc's status errors and connect's
// *connect.Error, in its v1 and v2 forms, for tests in modules that can't import either. rpcstatus.FromError reads them
// as it reads the real ones.
package rpcstatustest

import (
	"fmt"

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

// connectCode is a stand-in for connect.Code, a uint32.
type connectCode uint32

// ConnectDetail has the methods of connect's *ErrorDetail that rpcstatus reads.
type ConnectDetail struct{ a *anypb.Any }

// Type returns the detail's full message name, such as "google.protobuf.StringValue".
func (d *ConnectDetail) Type() string { return string(d.a.MessageName()) }

// Bytes returns the detail's encoded message.
func (d *ConnectDetail) Bytes() []byte { return d.a.GetValue() }

// ConnectError has the methods of connect's *Error that rpcstatus reads.
type ConnectError struct {
	code    connectCode
	message string
	details []*ConnectDetail
}

// Error returns "<code>: <message>", close to connect's own text.
func (e *ConnectError) Error() string { return fmt.Sprintf("code %d: %s", e.code, e.message) }

// Code returns the error's code, numbered as gRPC numbers codes.
func (e *ConnectError) Code() connectCode { return e.code }

// Message returns the message without the code.
func (e *ConnectError) Message() string { return e.message }

// Details returns the error's details.
func (e *ConnectError) Details() []*ConnectDetail { return e.details }

// Connect returns an error shaped like connect's *Error with code, message and details. It
// panics if a detail can't go in an Any.
func Connect(code int32, message string, details ...proto.Message) error {
	e := &ConnectError{code: connectCode(code), message: message}
	for _, d := range details {
		a, err := anypb.New(d)
		if err != nil {
			panic(err)
		}
		e.details = append(e.details, &ConnectDetail{a})
	}
	return e
}

// ConnectV2Detail has the fields of connect-go v2's *ErrorDetail that rpcstatus reads.
type ConnectV2Detail struct {
	Type  string
	Value []byte
}

// ConnectV2Error has the methods of connect-go v2's *Error. Its details are structs, where v1's
// have methods.
type ConnectV2Error struct {
	code    connectCode
	message string
	details []*ConnectV2Detail
}

// Error returns "<code>: <message>", close to connect's own text.
func (e *ConnectV2Error) Error() string { return fmt.Sprintf("code %d: %s", e.code, e.message) }

// Code returns the error's code, numbered as gRPC numbers codes.
func (e *ConnectV2Error) Code() connectCode { return e.code }

// Message returns the message without the code.
func (e *ConnectV2Error) Message() string { return e.message }

// Details returns the error's details.
func (e *ConnectV2Error) Details() []*ConnectV2Detail { return e.details }

// ConnectV2 returns an error shaped like connect-go v2's *Error with code, message and details.
// It panics if a detail can't go in an Any.
func ConnectV2(code int32, message string, details ...proto.Message) error {
	e := &ConnectV2Error{code: connectCode(code), message: message}
	for _, d := range details {
		a, err := anypb.New(d)
		if err != nil {
			panic(err)
		}
		e.details = append(e.details, &ConnectV2Detail{Type: string(a.MessageName()), Value: a.GetValue()})
	}
	return e
}
