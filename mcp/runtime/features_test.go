package runtime

import (
	"errors"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
)

// featureServer supports the features in has.
type featureServer struct {
	completingServer
	has map[Feature]bool
}

func (s *featureServer) Supports(f Feature) bool { return s.has[f] }

func TestAddToolsChecksNeeds(t *testing.T) {
	plain := &baseServer{}
	err := AddTools(plain, Tool{Name: "plain"}, Tool{Name: "review", Needs: []Feature{FeatureElicitation}})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrUnsupported))
	assert.Equal(t, `tool "review": needs elicitation: not supported by this MCP adapter`, err.Error())
	assert.Len(t, plain.tools, 1, "a server without FeatureServer supports no feature")

	srv := &featureServer{has: map[Feature]bool{FeatureElicitation: true}}
	require.NoError(t, AddTools(srv, Tool{Name: "review", Needs: []Feature{FeatureElicitation}}))
	err = AddTools(srv, Tool{Name: "summarize", Needs: []Feature{FeatureElicitation, FeatureSampling}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "needs sampling")
	assert.Len(t, srv.tools, 1)
}

func TestWithOptionsChecksNeedsAfterItsFilters(t *testing.T) {
	inner := &featureServer{has: map[Feature]bool{FeatureSampling: true}}
	srv := WithOptions(inner, ExcludeMethods("Review"))
	needsElicit := Tool{Name: "review", Method: "a.B.Review", Needs: []Feature{FeatureElicitation}}
	// The excluded tool never reaches the check.
	require.NoError(t, AddTools(srv, needsElicit, Tool{Name: "sample", Method: "a.B.Sample", Needs: []Feature{FeatureSampling}}))
	assert.Len(t, inner.tools, 1)

	needsElicit.Method = "a.B.Other"
	err := AddTools(srv, needsElicit)
	require.Error(t, err)
	assert.Equal(t, `tool "review": needs elicitation: not supported by this MCP adapter`, err.Error())

	fs, ok := srv.(FeatureServer)
	require.True(t, ok)
	assert.True(t, fs.Supports(FeatureSampling))
	assert.False(t, fs.Supports(FeatureElicitation))
}

func TestSkipUnsupportedLeavesOutTools(t *testing.T) {
	inner := &baseServer{}
	srv := WithOptions(inner, SkipUnsupported())
	require.NoError(t, AddTools(srv,
		Tool{Name: "review", Needs: []Feature{FeatureElicitation}},
		Tool{Name: "plain"},
	))
	require.Len(t, inner.tools, 1)
	assert.Equal(t, "plain", inner.tools[0].Name)
}

func TestSkipUnsupportedLeavesOutCompletions(t *testing.T) {
	require.NoError(t, AddCompletions(WithOptions(&baseServer{}, SkipUnsupported()), "BookService", Completion{RefType: "ref/prompt", RefName: "p"}))

	err := AddCompletions(WithOptions(&baseServer{}, ExcludeMethods("x")), "BookService", Completion{RefType: "ref/prompt", RefName: "p"})
	assert.True(t, errors.Is(err, ErrUnsupported))
}
