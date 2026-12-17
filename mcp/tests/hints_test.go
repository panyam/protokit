package tests

import (
	"context"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
	casesv1 "github.com/panyam/protokit/mcp/tests/gen/go/schemacases/v1"
)

type hintsImpl struct{}

func (hintsImpl) Lookup(context.Context, *casesv1.Empty) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}
func (hintsImpl) Purge(context.Context, *casesv1.Empty) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}
func (hintsImpl) Plain(context.Context, *casesv1.Empty) (*casesv1.Empty, error) {
	return &casesv1.Empty{}, nil
}

// TestToolHintsReachTheRuntime checks generated tools carry mcp_tool's hints, with
// idempotency_level filling read_only and idempotent.
func TestToolHintsReachTheRuntime(t *testing.T) {
	srv := &recorder{}
	require.NoError(t, casesv1.RegisterHintCasesMCP(srv, hintsImpl{}))
	yes, no := true, false
	assert.Equal(t, &runtime.ToolAnnotations{ReadOnlyHint: &yes, IdempotentHint: &yes, OpenWorldHint: &no}, srv.tool("hints_lookup").Annotations)
	assert.Equal(t, &runtime.ToolAnnotations{DestructiveHint: &yes, IdempotentHint: &yes}, srv.tool("hints_purge").Annotations)
	assert.Nil(t, srv.tool("hints_plain").Annotations)
}
