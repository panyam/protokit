package tests

import (
	"errors"
	"fmt"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// TestRPCErrorMatchesGRPC checks runtime.RPCError, which reads statuses by reflection, against
// grpc's own status.FromError on real grpc errors.
func TestRPCErrorMatchesGRPC(t *testing.T) {
	withDetails, err := status.New(codes.Aborted, "version conflict").WithDetails(wrapperspb.String("current_version=5"))
	require.NoError(t, err)
	cases := map[string]error{
		"plain":        errors.New("permission denied"),
		"status":       status.Error(codes.NotFound, "user not found"),
		"every code":   status.Error(codes.Unauthenticated, "who are you"),
		"details":      withDetails.Err(),
		"wrapped":      fmt.Errorf("loading user: %w", status.Error(codes.NotFound, "user not found")),
		"joined":       errors.Join(errors.New("first"), status.Error(codes.Unavailable, "down")),
		"code outside": status.Error(codes.Code(42), "odd"),
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := runtime.RPCError(e)
			require.NoError(t, err)
			assert.True(t, result.IsError)
			st, isStatus := status.FromError(e)
			if !isStatus {
				assert.Nil(t, result.StructuredContent)
				assert.Equal(t, e.Error(), result.Content[0].Text)
				return
			}
			data := normalize(t, result.StructuredContent).(map[string]any)
			assert.Equal(t, st.Code().String(), data["code"])
			assert.Equal(t, st.Message(), data["message"])
			assert.Equal(t, st.Message(), result.Content[0].Text)
			if len(st.Details()) == 0 {
				assert.NotContains(t, data, "details")
				return
			}
			assert.Equal(t, []any{"current_version=5"}, data["details"])
		})
	}
}
