package generator

import (
	"strings"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
)

func TestValidateToolName(t *testing.T) {
	valid := []string{
		"get_user",
		"create",
		"list_decks_v2",
		"a",
		"tool_with_numbers_123",
		strings.Repeat("a", 64),
	}
	for _, name := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			assert.NoError(t, ValidateToolName(name))
		})
	}

	invalid := []struct {
		name    string
		wantErr string
	}{
		{"", "cannot be empty"},
		{strings.Repeat("a", 65), "exceeds 64"},
		{"GetUser", "must be snake_case"},
		{"get-user", "must be snake_case"},
		{"123tool", "must be snake_case"},
		{"get__user", "consecutive underscores"},
		{"get_user_", "end with underscore"},
		{"get user", "must be snake_case"},
		{"_private", "must be snake_case"},
	}
	for _, tt := range invalid {
		t.Run("invalid/"+tt.name, func(t *testing.T) {
			err := ValidateToolName(tt.name)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestValidateAutoName(t *testing.T) {
	// Auto-generated names allow mixed case.
	valid := []string{
		"users_v1_UserService_GetUser",
		"get_user",
		"GetUser",
	}
	for _, name := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			assert.NoError(t, ValidateAutoName(name))
		})
	}

	invalid := []struct {
		name    string
		wantErr string
	}{
		{"", "cannot be empty"},
		{"123bad", "must contain only"},
		{"has space", "must contain only"},
		{"has__double", "consecutive underscores"},
		{"trailing_", "end with underscore"},
	}
	for _, tt := range invalid {
		t.Run("invalid/"+tt.name, func(t *testing.T) {
			err := ValidateAutoName(tt.name)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestPrefixWithNamespace(t *testing.T) {
	assert.Equal(t, "users_get", PrefixWithNamespace("users", "get"))
	assert.Equal(t, "get", PrefixWithNamespace("", "get"))
}

func TestCleanComment(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			"simple",
			" GetUser retrieves a user by ID. ",
			"GetUser retrieves a user by ID.",
		},
		{
			"multiline",
			"// GetUser retrieves a user.\n// Returns NotFound if missing.",
			"GetUser retrieves a user. Returns NotFound if missing.",
		},
		{
			"strips linter directives",
			"// GetUser retrieves a user.\n// buf:lint:IGNORE\n// Good stuff.",
			"GetUser retrieves a user. Good stuff.",
		},
		{
			"strips @ignore",
			"// @ignore-comment\n// The real description.",
			"The real description.",
		},
		{
			"empty",
			"",
			"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, CleanComment(tt.input))
		})
	}
}
