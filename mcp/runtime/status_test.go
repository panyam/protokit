package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/rpcstatus/rpcstatustest"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func structured(t *testing.T, result ToolResult) map[string]any {
	t.Helper()
	require.NotNil(t, result.StructuredContent)
	raw, _ := json.Marshal(result.StructuredContent)
	var data map[string]any
	require.NoError(t, json.Unmarshal(raw, &data))
	return data
}

// TestRPCErrorPlain verifies that non-gRPC errors produce a plain error result.
func TestRPCErrorPlain(t *testing.T) {
	result, err := RPCError(errors.New("permission denied"))
	require.NoError(t, err)
	assert.True(t, result.IsError)
	require.Len(t, result.Content, 1)
	assert.Equal(t, "permission denied", result.Content[0].Text)
	assert.Nil(t, result.StructuredContent)
}

// TestRPCErrorGRPCStatus verifies that gRPC status errors produce structured
// error content with the code and message preserved.
func TestRPCErrorGRPCStatus(t *testing.T) {
	result, err := RPCError(rpcstatustest.Error(5, "user not found"))
	require.NoError(t, err)
	assert.True(t, result.IsError)
	require.Len(t, result.Content, 1)
	assert.Equal(t, "user not found", result.Content[0].Text)
	data := structured(t, result)
	assert.Equal(t, "NotFound", data["code"])
	assert.Equal(t, "user not found", data["message"])
	assert.NotContains(t, data, "details")
}

// TestRPCErrorGRPCStatusWithDetails verifies that gRPC status details
// (proto Any messages) are extracted and included as structured JSON.
func TestRPCErrorGRPCStatusWithDetails(t *testing.T) {
	result, err := RPCError(rpcstatustest.Error(10, "version conflict", wrapperspb.String("current_version=5")))
	require.NoError(t, err)
	data := structured(t, result)
	assert.Equal(t, "Aborted", data["code"])
	details, ok := data["details"].([]any)
	require.True(t, ok, "details should be an array, got %T", data["details"])
	require.Len(t, details, 1)
	// StringValue unwraps to its scalar value via protojson.
	assert.Equal(t, "current_version=5", details[0])
}

// TestRPCErrorWrappedStatus checks grpc's rule for a status under a wrapper: the code comes
// from the status, and the message is the whole wrapped text.
func TestRPCErrorWrappedStatus(t *testing.T) {
	wrapped := fmt.Errorf("loading book: %w", rpcstatustest.Error(5, "user not found"))
	result, err := RPCError(wrapped)
	require.NoError(t, err)
	data := structured(t, result)
	assert.Equal(t, "NotFound", data["code"])
	assert.Equal(t, "loading book: rpc error", data["message"])

	joined := errors.Join(errors.New("first"), rpcstatustest.Error(14, "down"))
	result, err = RPCError(joined)
	require.NoError(t, err)
	assert.Equal(t, "Unavailable", structured(t, result)["code"])
}

// TestRPCErrorConnect checks a Connect error gets the same structured result as a gRPC status,
// from either connect-go version.
func TestRPCErrorConnect(t *testing.T) {
	for _, err := range []error{
		rpcstatustest.Connect(5, "user not found", wrapperspb.String("id=7")),
		rpcstatustest.ConnectV2(5, "user not found", wrapperspb.String("id=7")),
	} {
		result, rerr := RPCError(err)
		require.NoError(t, rerr)
		assert.True(t, result.IsError)
		assert.Equal(t, "user not found", result.Content[0].Text)
		data := structured(t, result)
		assert.Equal(t, "NotFound", data["code"])
		assert.Equal(t, "user not found", data["message"])
		assert.Equal(t, []any{"id=7"}, data["details"])
	}
}

// TestRPCErrorNilStatus checks that an error whose GRPCStatus returns nil is a plain error, as
// in grpc's status.FromError.
func TestRPCErrorNilStatus(t *testing.T) {
	result, err := RPCError(rpcstatustest.NilStatus())
	require.NoError(t, err)
	assert.True(t, result.IsError)
	assert.Nil(t, result.StructuredContent)
	assert.Equal(t, "rpc error", result.Content[0].Text)
}

func TestCodeName(t *testing.T) {
	assert.Equal(t, "OK", codeName(0))
	assert.Equal(t, "Unauthenticated", codeName(16))
	assert.Equal(t, "Code(99)", codeName(99))
}
