package runtime

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/panyam/protokit/rpcstatus"
	"github.com/panyam/protokit/rpcstatus/rpcstatustest"
)

func TestCodeForGRPC(t *testing.T) {
	want := map[int32]Code{
		rpcstatus.OK:                 InternalServerError,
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
		42:                           InternalServerError,
	}
	for c, code := range want {
		if got := CodeForGRPC(c); got != code {
			t.Errorf("CodeForGRPC(%s) = %s, want %s", rpcstatus.CodeName(c), got, code)
		}
	}
}

func TestFromError(t *testing.T) {
	if FromError(nil) != nil {
		t.Fatal("FromError(nil) != nil")
	}

	plain := errors.New("db password is hunter2")
	if got := FromError(plain); got != plain {
		t.Fatalf("FromError(plain) = %v, want it unchanged", got)
	}

	own := NewError(Forbidden, "no").WithData(map[string]any{"why": "x"})
	if got := FromError(fmt.Errorf("wrapped: %w", own)); got != own {
		t.Fatalf("FromError(wrapped *Error) = %v, want the *Error", got)
	}

	st := rpcstatustest.Error(rpcstatus.NotFound, "no session")
	got, ok := FromError(st).(*Error)
	if !ok || got.Code != NotFound || got.Message != "no session" || got.Data != nil || got.Cause != st {
		t.Fatalf("FromError(status) = %#v", FromError(st))
	}

	if got := FromError(rpcstatustest.NilStatus()); got.Error() != "rpc error" {
		t.Fatalf("FromError(nil status) = %v, want the plain error", got)
	}
}

func TestFromErrorDetails(t *testing.T) {
	got := FromError(rpcstatustest.Error(rpcstatus.Aborted, "conflict", wrapperspb.String("v=5"))).(*Error)
	want := map[string]any{"details": []any{map[string]any{
		"@type": "type.googleapis.com/google.protobuf.StringValue",
		"value": "v=5",
	}}}
	if got.Code != Conflict || !reflect.DeepEqual(got.Data, want) {
		t.Fatalf("FromError(status with details) = %#v", got)
	}
}

func TestFromErrorConnect(t *testing.T) {
	ce := rpcstatustest.Connect(rpcstatus.PermissionDenied, "not yours", wrapperspb.String("v=5"))
	got, ok := FromError(ce).(*Error)
	if !ok || got.Code != Forbidden || got.Message != "not yours" || got.Cause != ce {
		t.Fatalf("FromError(connect error) = %#v", FromError(ce))
	}
	want := map[string]any{"details": []any{map[string]any{
		"@type": "type.googleapis.com/google.protobuf.StringValue",
		"value": "v=5",
	}}}
	if !reflect.DeepEqual(got.Data, want) {
		t.Fatalf("details = %#v", got.Data)
	}
}

func TestErrorf(t *testing.T) {
	cause := errors.New("taken")
	e := Errorf(Conflict, "name: %w", cause)
	if e.Message != "name: taken" || !errors.Is(e, cause) || e.Error() != "CONFLICT: name: taken" {
		t.Fatalf("Errorf = %#v", e)
	}
}
