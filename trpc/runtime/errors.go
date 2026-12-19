package runtime

import (
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"

	"google.golang.org/protobuf/types/known/anypb"

	"github.com/panyam/protokit/rpcstatus"
)

// Code is a tRPC error code. The client reads it from error.data.code.
type Code string

// The tRPC v11 error codes, as @trpc/server's TRPC_ERROR_CODES_BY_KEY names them.
const (
	ParseError           Code = "PARSE_ERROR"
	BadRequest           Code = "BAD_REQUEST"
	InternalServerError  Code = "INTERNAL_SERVER_ERROR"
	NotImplemented       Code = "NOT_IMPLEMENTED"
	BadGateway           Code = "BAD_GATEWAY"
	ServiceUnavailable   Code = "SERVICE_UNAVAILABLE"
	GatewayTimeout       Code = "GATEWAY_TIMEOUT"
	Unauthorized         Code = "UNAUTHORIZED"
	PaymentRequired      Code = "PAYMENT_REQUIRED"
	Forbidden            Code = "FORBIDDEN"
	NotFound             Code = "NOT_FOUND"
	MethodNotSupported   Code = "METHOD_NOT_SUPPORTED"
	Timeout              Code = "TIMEOUT"
	Conflict             Code = "CONFLICT"
	PreconditionFailed   Code = "PRECONDITION_FAILED"
	PayloadTooLarge      Code = "PAYLOAD_TOO_LARGE"
	UnsupportedMediaType Code = "UNSUPPORTED_MEDIA_TYPE"
	UnprocessableContent Code = "UNPROCESSABLE_CONTENT"
	PreconditionRequired Code = "PRECONDITION_REQUIRED"
	TooManyRequests      Code = "TOO_MANY_REQUESTS"
	ClientClosedRequest  Code = "CLIENT_CLOSED_REQUEST"
)

// Error is a tRPC error. An adapter sends Code, Message and Data to the client as the library's
// error shape does. Data holds extra fields for error.data. Cause is the error it came from, for
// logs, and never reaches the client.
type Error struct {
	Code    Code
	Message string
	Data    map[string]any
	Cause   error
}

// NewError returns an Error with code and message.
func NewError(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Errorf returns an Error with code and a formatted message. A %w verb sets Cause.
func Errorf(code Code, format string, args ...any) *Error {
	err := fmt.Errorf(format, args...)
	return &Error{Code: code, Message: err.Error(), Cause: errors.Unwrap(err)}
}

// WithData sets e's Data and returns e.
func (e *Error) WithData(data map[string]any) *Error {
	e.Data = data
	return e
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

func (e *Error) Unwrap() error { return e.Cause }

// grpcCodes maps each gRPC code to the tRPC code with the nearest meaning. @trpc/server has no
// such table, so this one follows the HTTP statuses grpc-gateway gives each gRPC code.
var grpcCodes = map[int32]Code{
	rpcstatus.Canceled:           ClientClosedRequest,
	rpcstatus.Unknown:            InternalServerError,
	rpcstatus.InvalidArgument:    BadRequest,
	rpcstatus.DeadlineExceeded:   Timeout,
	rpcstatus.NotFound:           NotFound,
	rpcstatus.AlreadyExists:      Conflict,
	rpcstatus.PermissionDenied:   Forbidden,
	rpcstatus.ResourceExhausted:  TooManyRequests,
	rpcstatus.FailedPrecondition: PreconditionFailed,
	rpcstatus.Aborted:            Conflict,
	rpcstatus.OutOfRange:         BadRequest,
	rpcstatus.Unimplemented:      NotImplemented,
	rpcstatus.Internal:           InternalServerError,
	rpcstatus.Unavailable:        ServiceUnavailable,
	rpcstatus.DataLoss:           InternalServerError,
	rpcstatus.Unauthenticated:    Unauthorized,
}

// CodeForGRPC returns the tRPC code for gRPC code c. A code gRPC doesn't define, and OK, give
// INTERNAL_SERVER_ERROR.
func CodeForGRPC(c int32) Code {
	if code, ok := grpcCodes[c]; ok {
		return code
	}
	return InternalServerError
}

// FromError turns a handler's error into the error generated code returns:
//   - nil stays nil.
//   - An error holding an [*Error] returns that *Error.
//   - An error holding a gRPC status returns an *Error with the mapped code ([CodeForGRPC]) and
//     the status's message. When the status has details, Data["details"] lists them, each as
//     its protojson value. Cause is err.
//   - A ConnectRPC *connect.Error maps the same way, since connect numbers its codes as gRPC
//     does. A forwarder to a Connect client gets these.
//   - Any other error comes back unchanged. Adapters keep its text from the client.
func FromError(err error) error {
	if err == nil {
		return nil
	}
	var te *Error
	if errors.As(err, &te) {
		return te
	}
	st, ok := rpcstatus.FromError(err)
	if !ok {
		st, ok = rpcstatus.FromConnectError(err)
	}
	if !ok {
		return err
	}
	e := &Error{Code: CodeForGRPC(st.Code), Message: st.Message, Cause: err}
	if len(st.Details) > 0 {
		details := make([]any, 0, len(st.Details))
		for _, d := range st.Details {
			details = append(details, detailJSON(d))
		}
		e.Data = map[string]any{"details": details}
	}
	return e
}

// detailJSON returns a status detail as its protojson value, with its @type. A detail whose type
// isn't linked into the binary comes back as its @type alone.
func detailJSON(a *anypb.Any) any {
	unresolved := map[string]any{"@type": a.GetTypeUrl()}
	data, err := protojson.Marshal(a)
	if err != nil {
		return unresolved
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return unresolved
	}
	return v
}
