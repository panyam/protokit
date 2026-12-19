package rpcstatus

import (
	"errors"
	"fmt"
	"testing"

	"github.com/panyam/protokit/rpcstatus/rpcstatustest"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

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
		{"status", rpcstatustest.Error(NotFound, "no user"), true, NotFound, "no user", 0},
		{"details", rpcstatustest.Error(Aborted, "conflict", wrapperspb.String("v=5")), true, Aborted, "conflict", 1},
		{"wrapped", fmt.Errorf("loading: %w", rpcstatustest.Error(NotFound, "no user")), true, NotFound, "loading: rpc error", 0},
		{"joined", errors.Join(errors.New("first"), rpcstatustest.Error(Unavailable, "down")), true, Unavailable, "first\nrpc error", 0},
		{"nil status", rpcstatustest.NilStatus(), false, 0, "", 0},
		{"connect", rpcstatustest.Connect(NotFound, "no user"), false, 0, "", 0},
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

func TestFromConnectError(t *testing.T) {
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
		{"grpc status", rpcstatustest.Error(NotFound, "no user"), false, 0, "", 0},
		{"connect", rpcstatustest.Connect(NotFound, "no user"), true, NotFound, "no user", 0},
		{"details", rpcstatustest.Connect(Aborted, "conflict", wrapperspb.String("v=5")), true, Aborted, "conflict", 1},
		{"wrapped", fmt.Errorf("loading: %w", rpcstatustest.Connect(NotFound, "no user")), true, NotFound, "no user", 0},
		{"joined", errors.Join(errors.New("first"), rpcstatustest.Connect(Unavailable, "down")), true, Unavailable, "down", 0},
		{"joined alone, as v2's client returns it", errors.Join(rpcstatustest.ConnectV2(NotFound, "missing")), true, NotFound, "missing", 0},
		{"nil connect", (*rpcstatustest.ConnectError)(nil), false, 0, "", 0},
		{"v2", rpcstatustest.ConnectV2(NotFound, "no user"), true, NotFound, "no user", 0},
		{"v2 details", rpcstatustest.ConnectV2(Aborted, "conflict", wrapperspb.String("v=5")), true, Aborted, "conflict", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st, ok := FromConnectError(c.err)
			if ok != c.ok || st.Code != c.code || st.Message != c.message || len(st.Details) != c.details {
				t.Fatalf("FromConnectError = %+v, %v; want code %d, message %q, %d details, ok %v", st, ok, c.code, c.message, c.details, c.ok)
			}
		})
	}
}

// TestConnectDetail checks a connect detail comes back as an Any that unpacks to the original.
func TestConnectDetail(t *testing.T) {
	st, ok := FromConnectError(rpcstatustest.Connect(Aborted, "conflict", wrapperspb.String("v=5")))
	if !ok || len(st.Details) != 1 {
		t.Fatalf("FromError = %+v, %v", st, ok)
	}
	var got wrapperspb.StringValue
	if err := st.Details[0].UnmarshalTo(&got); err != nil || got.Value != "v=5" {
		t.Fatalf("detail = %v (%s), %v", &got, st.Details[0].TypeUrl, err)
	}
}

// TestConnectV2Detail checks a v2 detail, a struct where v1's has methods, unpacks the same way.
func TestConnectV2Detail(t *testing.T) {
	st, ok := FromConnectError(rpcstatustest.ConnectV2(Aborted, "conflict", wrapperspb.String("v=5")))
	if !ok || len(st.Details) != 1 {
		t.Fatalf("FromConnectError = %+v, %v", st, ok)
	}
	var got wrapperspb.StringValue
	if err := st.Details[0].UnmarshalTo(&got); err != nil || got.Value != "v=5" {
		t.Fatalf("detail = %v (%s), %v", &got, st.Details[0].TypeUrl, err)
	}
}

func TestCodeName(t *testing.T) {
	for c, want := range map[int32]string{OK: "OK", NotFound: "NotFound", Unauthenticated: "Unauthenticated", 99: "Code(99)"} {
		if got := CodeName(c); got != want {
			t.Errorf("CodeName(%d) = %q, want %q", c, got, want)
		}
	}
}
