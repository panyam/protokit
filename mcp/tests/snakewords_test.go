package tests

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	authv1 "github.com/panyam/protokit/mcp/tests/gen/go/authservice/v1"
)

type authImpl struct{}

func (authImpl) RefreshOAuth2Token(ctx context.Context, req *authv1.RefreshOAuth2TokenRequest) (*authv1.RefreshOAuth2TokenResponse, error) {
	return &authv1.RefreshOAuth2TokenResponse{AccessToken: "new-" + req.RefreshToken}, nil
}

// TestPackageSnakeWordsNameTools checks the fixture whose words.proto declares OAuth2 for the
// authservice.v1 package. auth.proto's RefreshOAuth2Token then registers as
// auth_refresh_oauth2_token, with no snake_word option in buf.gen.yaml.
func TestPackageSnakeWordsNameTools(t *testing.T) {
	srv := &recorder{}
	require.NoError(t, authv1.RegisterAuthServiceMCP(srv, authImpl{}))
	require.Len(t, srv.tools, 1)
	assert.Equal(t, "auth_refresh_oauth2_token", srv.tools[0].Name)

	result, err := srv.tool("auth_refresh_oauth2_token").Handler(context.Background(), json.RawMessage(`{"refresh_token":"r1"}`))
	require.NoError(t, err)
	assert.False(t, result.IsError)
	assert.Contains(t, result.Content[0].Text, "new-r1")
}
