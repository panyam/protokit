package runtime

import (
	"encoding/json"
	"fmt"

	"github.com/panyam/protokit/rpcstatus"
	"google.golang.org/protobuf/types/known/anypb"
)

// RPCError turns a handler's error into an error result. A gRPC status error gives structured
// content with "code" (the code's name, such as "NotFound"), "message" and, when the status has
// any, "details" (each detail as protojson). A ConnectRPC error gives the same, since connect
// numbers its codes as gRPC does. Any other error gives its text alone.
//
// It finds the status with [rpcstatus.FromError], which follows grpc's status.FromError without
// importing grpc, then with [rpcstatus.FromConnectError].
func RPCError(err error) (ToolResult, error) {
	st, ok := rpcstatus.FromError(err)
	if !ok {
		st, ok = rpcstatus.FromConnectError(err)
	}
	if !ok {
		return ErrorResult(err.Error()), nil
	}
	data := map[string]any{"code": codeName(st.Code), "message": st.Message}
	if len(st.Details) > 0 {
		details := make([]any, 0, len(st.Details))
		for _, d := range st.Details {
			details = append(details, detailJSON(d))
		}
		data["details"] = details
	}
	return ToolResult{Content: []Content{{Type: "text", Text: st.Message}}, IsError: true, StructuredContent: data}, nil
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

func codeName(c int32) string { return rpcstatus.CodeName(c) }
