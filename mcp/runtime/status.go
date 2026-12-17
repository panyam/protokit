package runtime

import (
	"encoding/json"
	"fmt"
	"reflect"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/anypb"
)

// RPCError turns a handler's error into an error result. A gRPC status error gives structured
// content with "code" (the code's name, such as "NotFound"), "message" and, when the status has
// any, "details" (each detail as protojson). Any other error gives its text alone.
//
// It finds the status the way grpc's status.FromError does, without importing grpc: the first
// error in the chain with a GRPCStatus() method whose result has a Proto() method returning a
// google.rpc.Status. As in grpc, a status found under a wrapper takes the wrapper's text as its
// message.
func RPCError(err error) (ToolResult, error) {
	st, ok := statusFromError(err)
	if !ok {
		return ErrorResult(err.Error()), nil
	}
	data := map[string]any{"code": codeName(st.code), "message": st.message}
	if len(st.details) > 0 {
		details := make([]any, 0, len(st.details))
		for _, d := range st.details {
			details = append(details, detailJSON(d))
		}
		data["details"] = details
	}
	return ToolResult{Content: []Content{{Type: "text", Text: st.message}}, IsError: true, StructuredContent: data}, nil
}

type rpcStatus struct {
	code    int32
	message string
	details []*anypb.Any
}

// statusFromError walks err's chain, including joined errors, depth first as errors.As does. It
// stops at the first error with a GRPCStatus method. As in grpc, a nil status there means no
// status at all.
func statusFromError(err error) (rpcStatus, bool) {
	var found rpcStatus
	var ok bool
	var walk func(e error, top bool) bool
	walk = func(e error, top bool) bool {
		if e == nil {
			return false
		}
		if st, hasMethod, isStatus := statusOf(e); hasMethod {
			if isStatus && !top {
				st.message = err.Error()
			}
			found, ok = st, isStatus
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
	return found, ok
}

// statusOf reads e's google.rpc.Status through GRPCStatus().Proto(), by reflection. hasMethod
// reports whether e has a GRPCStatus method at all.
func statusOf(e error) (s rpcStatus, hasMethod, ok bool) {
	m := reflect.ValueOf(e).MethodByName("GRPCStatus")
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 1 {
		return rpcStatus{}, false, false
	}
	s, ok = readStatus(m.Call(nil)[0])
	return s, true, ok
}

// readStatus reads a GRPCStatus() result: something with a Proto() method that returns a
// google.rpc.Status message.
func readStatus(st reflect.Value) (rpcStatus, bool) {
	if isNilValue(st) {
		return rpcStatus{}, false
	}
	p := st.MethodByName("Proto")
	if !p.IsValid() || p.Type().NumIn() != 0 || p.Type().NumOut() != 1 {
		return rpcStatus{}, false
	}
	out := p.Call(nil)[0]
	if isNilValue(out) {
		return rpcStatus{}, false
	}
	pm, isProto := out.Interface().(proto.Message)
	if !isProto {
		return rpcStatus{}, false
	}
	msg := pm.ProtoReflect()
	if msg.Descriptor().FullName() != "google.rpc.Status" {
		return rpcStatus{}, false
	}
	fds := msg.Descriptor().Fields()
	var s rpcStatus
	if fd := fds.ByName("code"); fd != nil {
		s.code = int32(msg.Get(fd).Int())
	}
	if fd := fds.ByName("message"); fd != nil {
		s.message = msg.Get(fd).String()
	}
	if fd := fds.ByName("details"); fd != nil && fd.IsList() {
		list := msg.Get(fd).List()
		for i := 0; i < list.Len(); i++ {
			s.details = append(s.details, toAny(list.Get(i).Message()))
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

// detailJSON returns a detail as its protojson value, or as text when its type isn't linked
// into the binary or doesn't marshal.
func detailJSON(a *anypb.Any) any {
	m, err := a.UnmarshalNew()
	if err != nil {
		return err.Error()
	}
	data, err := marshalOpts.Marshal(m)
	if err != nil {
		return fmt.Sprintf("%v", m)
	}
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		return fmt.Sprintf("%v", m)
	}
	return parsed
}

// codeNames are grpc's codes.Code.String() names, which mcpkit's generated code put in "code".
var codeNames = [...]string{
	"OK", "Canceled", "Unknown", "InvalidArgument", "DeadlineExceeded", "NotFound",
	"AlreadyExists", "PermissionDenied", "ResourceExhausted", "FailedPrecondition", "Aborted",
	"OutOfRange", "Unimplemented", "Internal", "Unavailable", "DataLoss", "Unauthenticated",
}

func codeName(c int32) string {
	if c >= 0 && int(c) < len(codeNames) {
		return codeNames[c]
	}
	return fmt.Sprintf("Code(%d)", c)
}
