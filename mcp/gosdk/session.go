package gosdk

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/panyam/protokit/mcp/runtime"
)

var _ runtime.FeatureServer = (*Server)(nil)

// ErrInputRequired reports that Elicit or Sample sent its request to the client and has no
// answer yet. A handler that gets it should return. The adapter then answers the call with the
// pending requests in place of the handler's result, and go-sdk runs the handler again with
// the answers. The generated helpers pass the error up, so generated handlers do this already.
var ErrInputRequired = errors.New("waiting for the client's answer")

// Supports reports true for elicitation and sampling, in tool, prompt and resource handlers.
//
// Both go through multi round-trip requests (SEP-2322), since go-sdk refuses a request sent to
// the client in the middle of a call on protocol 2026-07-28. The first Elicit or Sample in a
// handler fails with [ErrInputRequired], and the adapter returns the request to the client.
// The client answers and calls again, and the handler runs again from the top. This time the
// same call returns the answer. On an older protocol go-sdk sends the request itself and calls
// the handler again, so the handler sees the same thing.
//
// So a handler runs once more for each Elicit or Sample. It has to ask in the same order on
// every run, since the adapter matches answers to calls by their order. Work done before an
// Elicit runs again too. Earlier answers travel in the request's requestState, which the client
// sends back. A client can change them, but it supplied them in the first place.
//
// The spec deprecated sampling in protocol 2026-07-28 (SEP-2577). go-sdk keeps it working
// during the deprecation window, so the adapter keeps reporting it.
func (s *Server) Supports(f runtime.Feature) bool {
	return f == runtime.FeatureElicitation || f == runtime.FeatureSampling
}

// ServerSession returns the go-sdk session behind ctx, when ctx came from any handler this
// adapter registered. A handler uses it for go-sdk features the runtime doesn't cover, such as
// logging.
func ServerSession(ctx context.Context) (*mcp.ServerSession, bool) {
	switch s := runtime.Session(ctx).(type) {
	case *session:
		return s.ss, true
	case *toolSession:
		return s.ss, true
	}
	return nil, false
}

// CallToolRequest returns the tools/call request behind ctx, when ctx came from a tool handler
// this adapter registered. It holds the request's _meta and the transport's extra data, such
// as HTTP headers and the bearer token's info.
func CallToolRequest(ctx context.Context) (*mcp.CallToolRequest, bool) {
	s, ok := runtime.Session(ctx).(*toolSession)
	if !ok {
		return nil, false
	}
	return s.call, true
}

// session is the session for tool, prompt, resource and completion handlers. rounds is nil in
// a completion handler, since completion/complete has no multi round-trip form.
type session struct {
	ss     *mcp.ServerSession
	rounds *rounds
}

// toolSession adds progress, sent with the tools/call request's progress token. Without a
// token it sends nothing, since the client asked for no progress.
type toolSession struct {
	session
	call *mcp.CallToolRequest
}

func (s *session) Elicit(ctx context.Context, req runtime.ElicitRequest) (runtime.ElicitResult, error) {
	if s.rounds == nil {
		return runtime.ElicitResult{}, fmt.Errorf("elicitation outside a tool, prompt or resource: %w", runtime.ErrUnsupported)
	}
	params := &mcp.ElicitParams{Message: req.Message}
	if len(req.RequestedSchema) > 0 {
		params.RequestedSchema = json.RawMessage(req.RequestedSchema)
	}
	answer, err := s.rounds.ask(params)
	if err != nil {
		return runtime.ElicitResult{}, err
	}
	res, ok := answer.(*mcp.ElicitResult)
	if !ok {
		return runtime.ElicitResult{}, fmt.Errorf("elicitation: the client answered with %T", answer)
	}
	return runtime.ElicitResult{Action: res.Action, Content: res.Content}, nil
}

func (s *session) Sample(ctx context.Context, req runtime.SamplingRequest) (runtime.SamplingResult, error) {
	if s.rounds == nil {
		return runtime.SamplingResult{}, fmt.Errorf("sampling outside a tool, prompt or resource: %w", runtime.ErrUnsupported)
	}
	params := &mcp.CreateMessageParams{
		SystemPrompt:   req.SystemPrompt,
		MaxTokens:      int64(req.MaxTokens),
		IncludeContext: req.IncludeContext,
	}
	for _, m := range req.Messages {
		content, err := toContent(m.Content)
		if err != nil {
			return runtime.SamplingResult{}, err
		}
		params.Messages = append(params.Messages, &mcp.SamplingMessage{Role: mcp.Role(m.Role), Content: content})
	}
	if p := req.ModelPreferences; p != nil {
		params.ModelPreferences = &mcp.ModelPreferences{
			IntelligencePriority: value(p.IntelligencePriority),
			SpeedPriority:        value(p.SpeedPriority),
			CostPriority:         value(p.CostPriority),
		}
	}
	answer, err := s.rounds.ask(params)
	if err != nil {
		return runtime.SamplingResult{}, err
	}
	// go-sdk decodes a sampling answer as CreateMessageWithToolsResult, which holds a list of
	// content. The runtime's result holds one item, as CreateMessage requires.
	var role mcp.Role
	var model, stop string
	var contents []mcp.Content
	switch res := answer.(type) {
	case *mcp.CreateMessageResult:
		role, model, stop, contents = res.Role, res.Model, res.StopReason, []mcp.Content{res.Content}
	case *mcp.CreateMessageWithToolsResult:
		role, model, stop, contents = res.Role, res.Model, res.StopReason, res.Content
	default:
		return runtime.SamplingResult{}, fmt.Errorf("sampling: the client answered with %T", answer)
	}
	if len(contents) != 1 {
		return runtime.SamplingResult{}, fmt.Errorf("sampling: the client answered with %d content items, want 1", len(contents))
	}
	content, err := fromContent(contents[0])
	if err != nil {
		return runtime.SamplingResult{}, err
	}
	return runtime.SamplingResult{Role: string(role), Content: content, Model: model, StopReason: stop}, nil
}

func (s *toolSession) ReportProgress(ctx context.Context, progress, total float64, message string) error {
	token := s.call.Params.GetProgressToken()
	if token == nil {
		return nil
	}
	return s.ss.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
		ProgressToken: token,
		Progress:      progress,
		Total:         total,
		Message:       message,
	})
}

// rounds holds one call's multi round-trip state. answers holds the client's answers so far,
// from requestState and inputResponses. pending holds the requests this run asked for and
// found no answer to. Calls take keys in order, so a run asks protokit-0, then protokit-1.
type rounds struct {
	mu      sync.Mutex
	answers mcp.InputResponseMap
	next    int
	pending mcp.InputRequestMap
}

// newRounds starts a run of a handler. state is the requestState of an earlier answer from the
// adapter, or empty on the first run.
func newRounds(responses mcp.InputResponseMap, state string) (*rounds, error) {
	answers := mcp.InputResponseMap{}
	if state != "" {
		if err := json.Unmarshal([]byte(state), &answers); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "requestState: " + err.Error()}
		}
	}
	for k, v := range responses {
		answers[k] = v
	}
	return &rounds{answers: answers}, nil
}

// ask returns the answer to the next request, or records the request and fails with
// ErrInputRequired.
func (r *rounds) ask(req mcp.InputRequest) (mcp.InputResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := fmt.Sprintf("protokit-%d", r.next)
	r.next++
	if answer, ok := r.answers[key]; ok {
		return answer, nil
	}
	if r.pending == nil {
		r.pending = mcp.InputRequestMap{}
	}
	r.pending[key] = req
	return nil, ErrInputRequired
}

// waiting returns the pending requests and the state to send with them. requests is nil when
// the run asked for nothing new.
func (r *rounds) waiting() (requests mcp.InputRequestMap, state string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pending) == 0 {
		return nil, "", nil
	}
	data, err := json.Marshal(r.answers)
	if err != nil {
		return nil, "", err
	}
	return r.pending, string(data), nil
}

// value returns *p, or 0 when p is nil. go-sdk leaves a zero priority out of the request, so
// zero means unset there.
func value(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// fromContent converts go-sdk content back to runtime.Content, encoding image and audio data as
// base64 text.
func fromContent(c mcp.Content) (runtime.Content, error) {
	switch c := c.(type) {
	case *mcp.TextContent:
		return runtime.Content{Type: "text", Text: c.Text}, nil
	case *mcp.ImageContent:
		return runtime.Content{Type: "image", Data: base64.StdEncoding.EncodeToString(c.Data), MimeType: c.MIMEType}, nil
	case *mcp.AudioContent:
		return runtime.Content{Type: "audio", Data: base64.StdEncoding.EncodeToString(c.Data), MimeType: c.MIMEType}, nil
	}
	return runtime.Content{}, fmt.Errorf("unsupported content %T", c)
}
