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
