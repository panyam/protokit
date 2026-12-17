package main

import (
	"strings"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
)

// parse feeds a plugin parameter to the options the way protogen does: split on commas, then
// one Set call per name=value. protogen handles paths= itself, so tests leave it out.
func parse(t *testing.T, param string) *options {
	t.Helper()
	o := newOptions()
	for _, p := range strings.Split(param, ",") {
		name, value, _ := strings.Cut(p, "=")
		require.NoError(t, o.flags.Set(name, value), p)
	}
	return o
}

// TestVariantsRepeat checks that each variants option adds a variant. buf joins a plugin's opt
// list with commas, so "variants=inprocess" plus "variants=grpc" arrives as one parameter.
func TestVariantsRepeat(t *testing.T) {
	cfg := parse(t, "variants=inprocess,variants=grpc,variants=connect").config()
	assert.Equal(t, map[string]bool{"inprocess": true, "grpc": true, "connect": true}, cfg.Variants)
}

func TestVariantsDefault(t *testing.T) {
	cfg := parse(t, "package_suffix=mcp").config()
	assert.Nil(t, cfg.Variants)
	assert.Equal(t, "mcp", cfg.PackageSuffix)
	assert.False(t, cfg.HasVariant("inprocess"))
	assert.True(t, cfg.HasVariant("grpc"))
	assert.False(t, cfg.HasVariant("connect"))
}

// TestVariantsUnknown checks that a misspelt variant fails generation instead of emitting
// nothing for it.
func TestVariantsUnknown(t *testing.T) {
	o := newOptions()
	err := o.flags.Set("variants", "grcp")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "grcp")
}

func TestSnakeWordRepeats(t *testing.T) {
	cfg := parse(t, "snake_word=OAuth2,snake_word=gRPC").config()
	assert.Equal(t, []string{"OAuth2", "gRPC"}, cfg.SnakeWords)
}

func TestSnakeWordDefault(t *testing.T) {
	cfg := parse(t, "package_suffix=mcp").config()
	assert.Empty(t, cfg.SnakeWords)
}

// TestSnakeWordRejects checks that a word the caser can't match fails generation rather than
// being ignored.
func TestSnakeWordRejects(t *testing.T) {
	o := newOptions()
	err := o.flags.Set("snake_word", "OAuth-2")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "OAuth-2")
}

// TestFilterOptions checks that repeated service, include_method and exclude_method options
// become one filter.
func TestFilterOptions(t *testing.T) {
	cfg := parse(t, "service=BookService,service=AdminService,include_method=Get*,include_method=List*,exclude_method=*Internal").config()
	require.NotNil(t, cfg.Filter)
	assert.Equal(t, map[string]bool{"BookService": true, "AdminService": true}, cfg.Filter.ServicesSet)
	assert.Equal(t, []string{"Get*", "List*"}, cfg.Filter.MethodIncludes)
	assert.Equal(t, []string{"*Internal"}, cfg.Filter.MethodExcludes)

	assert.Nil(t, parse(t, "variants=grpc").config().Filter)
}
