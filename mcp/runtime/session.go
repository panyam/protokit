package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrUnsupported reports that the adapter or its library lacks an optional feature, such as
// completion or elicitation. Callers test for it with errors.Is.
var ErrUnsupported = errors.New("not supported by this MCP adapter")

type sessionKey struct{}

// WithSession returns ctx carrying session. An adapter calls it before running a handler. The
// session value is the adapter's own: it implements whichever of [Elicitor], [Sampler] and
// [ProgressReporter] the library supports, and the adapter can hand its native context back to
// handlers through it.
func WithSession(ctx context.Context, session any) context.Context {
	return context.WithValue(ctx, sessionKey{}, session)
}

// Session returns the value [WithSession] put in ctx, or nil.
func Session(ctx context.Context) any {
	return ctx.Value(sessionKey{})
}

// ElicitRequest asks the user for input matching RequestedSchema, a JSON Schema document.
type ElicitRequest struct {
	Message         string
	RequestedSchema json.RawMessage
}

// ElicitResult is the user's answer. Action is "accept", "decline" or "cancel". Content holds
// the answer when Action is "accept".
type ElicitResult struct {
	Action  string
	Content map[string]any
}

// Elicitor is a session that can send elicitation/create to the client.
type Elicitor interface {
	Elicit(ctx context.Context, req ElicitRequest) (ElicitResult, error)
}

// SamplingMessage is one message in a sampling request or result.
type SamplingMessage struct {
	Role    string
	Content Content
}

// ModelPreferences holds the sampling priorities, each from 0 to 1. A nil field is unset.
type ModelPreferences struct {
	IntelligencePriority *float64
	SpeedPriority        *float64
	CostPriority         *float64
}

// Bool returns a pointer to v, for the optional fields of [ToolAnnotations].
func Bool(v bool) *bool { return &v }

// Float64 returns a pointer to v, for the optional fields of [ModelPreferences].
func Float64(v float64) *float64 { return &v }

// SamplingRequest asks the client's model for a message. IncludeContext is "", "none",
// "thisServer" or "allServers".
type SamplingRequest struct {
	Messages         []SamplingMessage
	SystemPrompt     string
	MaxTokens        int
	IncludeContext   string
	ModelPreferences *ModelPreferences
}

// SamplingResult is the client's model's reply.
type SamplingResult struct {
	Role       string
	Content    Content
	Model      string
	StopReason string
}

// Sampler is a session that can send sampling/createMessage to the client.
type Sampler interface {
	Sample(ctx context.Context, req SamplingRequest) (SamplingResult, error)
}

// ProgressReporter is a session that can send notifications/progress for the current request.
// total is zero when unknown.
type ProgressReporter interface {
	ReportProgress(ctx context.Context, progress, total float64, message string) error
}

// Elicit sends req through the session in ctx. It fails with [ErrUnsupported] when the session
// is not an [Elicitor].
func Elicit(ctx context.Context, req ElicitRequest) (ElicitResult, error) {
	e, ok := Session(ctx).(Elicitor)
	if !ok {
		return ElicitResult{}, fmt.Errorf("elicitation: %w", ErrUnsupported)
	}
	return e.Elicit(ctx, req)
}

// Sample sends req through the session in ctx. It fails with [ErrUnsupported] when the session
// is not a [Sampler].
func Sample(ctx context.Context, req SamplingRequest) (SamplingResult, error) {
	s, ok := Session(ctx).(Sampler)
	if !ok {
		return SamplingResult{}, fmt.Errorf("sampling: %w", ErrUnsupported)
	}
	return s.Sample(ctx, req)
}

// ReportProgress sends a progress notification through the session in ctx. It fails with
// [ErrUnsupported] when the session is not a [ProgressReporter]. A handler that reports
// progress only as a courtesy can ignore that error.
func ReportProgress(ctx context.Context, progress, total float64, message string) error {
	p, ok := Session(ctx).(ProgressReporter)
	if !ok {
		return fmt.Errorf("progress: %w", ErrUnsupported)
	}
	return p.ReportProgress(ctx, progress, total, message)
}
