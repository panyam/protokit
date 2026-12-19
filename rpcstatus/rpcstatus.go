// Package rpcstatus finds the gRPC status in an error, or a ConnectRPC error's code, without
// importing grpc or connect. Generated servers
// use it to map a handler's status error onto their own protocol's errors, such as an MCP error
// result or a tRPC error code.
package rpcstatus

import (
	"fmt"
	"reflect"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/anypb"
)

// The gRPC status codes, numbered as google.rpc.Code numbers them.
const (
	OK                 int32 = 0
	Canceled           int32 = 1
	Unknown            int32 = 2
	InvalidArgument    int32 = 3
	DeadlineExceeded   int32 = 4
	NotFound           int32 = 5
	AlreadyExists      int32 = 6
	PermissionDenied   int32 = 7
	ResourceExhausted  int32 = 8
	FailedPrecondition int32 = 9
	Aborted            int32 = 10
	OutOfRange         int32 = 11
	Unimplemented      int32 = 12
	Internal           int32 = 13
	Unavailable        int32 = 14
	DataLoss           int32 = 15
	Unauthenticated    int32 = 16
)

// Status is the google.rpc.Status found in an error.
type Status struct {
	Code    int32
	Message string
	Details []*anypb.Any
}

// FromError finds the status in err the way grpc's status.FromError does. It takes the first
// error in the chain with a GRPCStatus() method, walking joined errors depth first as errors.As
// does. That method's result must have a Proto() method that returns a google.rpc.Status. A
// GRPCStatus() that returns nil means no status at all, as in grpc. A status found under a
// wrapper takes the wrapper's text as its message, also as in grpc.
//
// ok is false when err holds no status.
func FromError(err error) (st Status, ok bool) {
	return find(err, statusOf, true)
}

// FromConnectError finds a ConnectRPC *connect.Error in err and returns its code, message and
// details as a Status. connect numbers its codes as gRPC does. The error is read through its
// methods, Code, Message and Details, so this package doesn't import connect. It walks chains
// and joined errors as errors.As does. The message is always the connect error's own, even
// under a wrapper, as errors.As into *connect.Error gives it. connect-go v2's client returns
// every call's error inside errors.Join, so grpc's rule of taking the wrapper's text would
// prefix each message with its code.
//
// ok is false when err holds no connect error.
func FromConnectError(err error) (st Status, ok bool) {
	return find(err, connectStatusOf, false)
}

// find walks err's chain as errors.As does and returns the first status read finds. read's
// hasMethod stops the walk at an error shaped like a status holder, even when it holds none.
// With wrapperText, a status found under a wrapper takes the wrapper's whole text as its
// message, as grpc's status.FromError does.
func find(err error, read func(error) (s Status, hasMethod, ok bool), wrapperText bool) (st Status, ok bool) {
	var walk func(e error, top bool) bool
	walk = func(e error, top bool) bool {
		if e == nil {
			return false
		}
		if s, hasMethod, isStatus := read(e); hasMethod {
			if isStatus && !top && wrapperText {
				s.Message = err.Error()
			}
			st, ok = s, isStatus
			return true
		}
		switch u := e.(type) {
		case interface{ Unwrap() error }:
			return walk(u.Unwrap(), false)
		case interface{ Unwrap() []error }:
			for _, inner := range u.Unwrap() {
				if walk(inner, false) {
					return true
				}
			}
		}
		return false
	}
	walk(err, true)
	return st, ok
}

// statusOf reads e's google.rpc.Status through GRPCStatus().Proto(), by reflection. hasMethod
// reports whether e has a GRPCStatus method at all.
func statusOf(e error) (s Status, hasMethod, ok bool) {
	m := reflect.ValueOf(e).MethodByName("GRPCStatus")
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 1 {
		return Status{}, false, false
	}
	s, ok = readStatus(m.Call(nil)[0])
	return s, true, ok
}

// connectStatusOf reads a *connect.Error through its methods: Code() returns an unsigned code,
// Message() the text without the code, and Details() a slice of details (see detailOf). A
// detail's Type is its full message name, without the type URL prefix.
func connectStatusOf(e error) (s Status, hasMethod, ok bool) {
	v := reflect.ValueOf(e)
	if isNilValue(v) {
		return Status{}, false, false
	}
	code, msg, details := method(v, "Code", reflect.Uint32), method(v, "Message", reflect.String), method(v, "Details", reflect.Slice)
	if !code.IsValid() || !msg.IsValid() || !details.IsValid() {
		return Status{}, false, false
	}
	s = Status{Code: int32(code.Call(nil)[0].Uint()), Message: msg.Call(nil)[0].String()}
	list := details.Call(nil)[0]
	for i := range list.Len() {
		d := list.Index(i)
		if isNilValue(d) {
			continue
		}
		typ, data, ok := detailOf(d)
		if !ok {
			continue
		}
		s.Details = append(s.Details, &anypb.Any{TypeUrl: "type.googleapis.com/" + typ, Value: data})
	}
	return s, true, true
}

// detailOf reads one connect error detail. connect-go v1's *ErrorDetail has Type() and Bytes()
// methods. v2's is a struct with Type and Value fields.
func detailOf(d reflect.Value) (typ string, data []byte, ok bool) {
	if t, b := method(d, "Type", reflect.String), method(d, "Bytes", reflect.Slice); t.IsValid() && b.IsValid() {
		return t.Call(nil)[0].String(), b.Call(nil)[0].Bytes(), true
	}
	sv := reflect.Indirect(d)
	if sv.Kind() != reflect.Struct {
		return "", nil, false
	}
	t, v := sv.FieldByName("Type"), sv.FieldByName("Value")
	if !t.IsValid() || t.Kind() != reflect.String || !v.IsValid() || v.Kind() != reflect.Slice || v.Type().Elem().Kind() != reflect.Uint8 {
		return "", nil, false
	}
	return t.String(), v.Bytes(), true
}

// method returns v's method name when it takes no arguments and returns one value of kind out.
func method(v reflect.Value, name string, out reflect.Kind) reflect.Value {
	m := v.MethodByName(name)
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 1 || m.Type().Out(0).Kind() != out {
		return reflect.Value{}
	}
	return m
}

// readStatus reads a GRPCStatus() result: something with a Proto() method that returns a
// google.rpc.Status message.
func readStatus(st reflect.Value) (Status, bool) {
	if isNilValue(st) {
		return Status{}, false
	}
	p := st.MethodByName("Proto")
	if !p.IsValid() || p.Type().NumIn() != 0 || p.Type().NumOut() != 1 {
		return Status{}, false
	}
	out := p.Call(nil)[0]
	if isNilValue(out) {
		return Status{}, false
	}
	pm, isProto := out.Interface().(proto.Message)
	if !isProto {
		return Status{}, false
	}
	msg := pm.ProtoReflect()
	if msg.Descriptor().FullName() != "google.rpc.Status" {
		return Status{}, false
	}
	fds := msg.Descriptor().Fields()
	var s Status
	if fd := fds.ByName("code"); fd != nil {
		s.Code = int32(msg.Get(fd).Int())
	}
	if fd := fds.ByName("message"); fd != nil {
		s.Message = msg.Get(fd).String()
	}
	if fd := fds.ByName("details"); fd != nil && fd.IsList() {
		list := msg.Get(fd).List()
		for i := 0; i < list.Len(); i++ {
			s.Details = append(s.Details, toAny(list.Get(i).Message()))
		}
	}
	return s, true
}

func isNilValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return v.IsNil()
	}
	return false
}

// toAny returns m as an *anypb.Any, copying through the wire when m is another implementation
// of google.protobuf.Any.
func toAny(m protoreflect.Message) *anypb.Any {
	if a, ok := m.Interface().(*anypb.Any); ok {
		return a
	}
	a := &anypb.Any{}
	if b, err := proto.Marshal(m.Interface()); err == nil {
		_ = proto.Unmarshal(b, a)
	}
	return a
}

// codeNames are grpc's codes.Code.String() names.
var codeNames = [...]string{
	"OK", "Canceled", "Unknown", "InvalidArgument", "DeadlineExceeded", "NotFound",
	"AlreadyExists", "PermissionDenied", "ResourceExhausted", "FailedPrecondition", "Aborted",
	"OutOfRange", "Unimplemented", "Internal", "Unavailable", "DataLoss", "Unauthenticated",
}

// CodeName returns grpc's name for code c, such as "NotFound", or "Code(42)" for a code grpc
// doesn't define.
func CodeName(c int32) string {
	if c >= 0 && int(c) < len(codeNames) {
		return codeNames[c]
	}
	return fmt.Sprintf("Code(%d)", c)
}
