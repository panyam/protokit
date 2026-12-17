package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
)

// baseServer implements only Server.
type baseServer struct {
	tools   []Tool
	prompts []Prompt
	refuse  string
}

func (s *baseServer) AddTool(t Tool) error {
	if t.Name == s.refuse {
		return errors.New("duplicate")
	}
	s.tools = append(s.tools, t)
	return nil
}
func (s *baseServer) AddResource(Resource) error                 { return nil }
func (s *baseServer) AddResourceTemplate(ResourceTemplate) error { return nil }
func (s *baseServer) AddPrompt(p Prompt) error {
	if p.Name == s.refuse {
		return errors.New("duplicate")
	}
	s.prompts = append(s.prompts, p)
	return nil
}

type completingServer struct {
	baseServer
	completions []Completion
}

func (s *completingServer) AddCompletion(c Completion) error {
	s.completions = append(s.completions, c)
	return nil
}

func TestAddToolsStopsAtTheFirstRefusal(t *testing.T) {
	srv := &baseServer{refuse: "b"}
	err := AddTools(srv, Tool{Name: "a"}, Tool{Name: "b"}, Tool{Name: "c"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `tool "b"`)
	assert.Len(t, srv.tools, 1)

	err = AddPrompts(srv, Prompt{Name: "b"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `prompt "b"`)
}

func TestAddCompletionsNeedsACompletionServer(t *testing.T) {
	err := AddCompletions(&baseServer{}, "BookService", Completion{RefType: "ref/prompt", RefName: "p"})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrUnsupported))
	assert.Contains(t, err.Error(), "BookService")

	cs := &completingServer{}
	require.NoError(t, AddCompletions(cs, "BookService", Completion{RefType: "ref/prompt", RefName: "p"}))
	assert.Len(t, cs.completions, 1)
}

type fullSession struct{ progress []float64 }

func (s *fullSession) Elicit(context.Context, ElicitRequest) (ElicitResult, error) {
	return ElicitResult{Action: "accept"}, nil
}
func (s *fullSession) Sample(context.Context, SamplingRequest) (SamplingResult, error) {
	return SamplingResult{Model: "m"}, nil
}
func (s *fullSession) ReportProgress(_ context.Context, p, _ float64, _ string) error {
	s.progress = append(s.progress, p)
	return nil
}

func TestSessionFeatures(t *testing.T) {
	t.Run("no session", func(t *testing.T) {
		ctx := context.Background()
		_, err := Elicit(ctx, ElicitRequest{})
		assert.True(t, errors.Is(err, ErrUnsupported))
		_, err = Sample(ctx, SamplingRequest{})
		assert.True(t, errors.Is(err, ErrUnsupported))
		assert.True(t, errors.Is(ReportProgress(ctx, 1, 2, ""), ErrUnsupported))
	})
	t.Run("session without the features", func(t *testing.T) {
		ctx := WithSession(context.Background(), struct{}{})
		_, err := Elicit(ctx, ElicitRequest{})
		assert.True(t, errors.Is(err, ErrUnsupported))
	})
	t.Run("full session", func(t *testing.T) {
		s := &fullSession{}
		ctx := WithSession(context.Background(), s)
		assert.Equal(t, any(s), Session(ctx))
		r, err := Elicit(ctx, ElicitRequest{})
		require.NoError(t, err)
		assert.Equal(t, "accept", r.Action)
		sr, err := Sample(ctx, SamplingRequest{})
		require.NoError(t, err)
		assert.Equal(t, "m", sr.Model)
		require.NoError(t, ReportProgress(ctx, 1, 2, ""))
		assert.Equal(t, []float64{1}, s.progress)
	})
}
