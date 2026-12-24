package gosdk

import (
	"context"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/panyam/protokit/mcp/runtime"
)

// CompletingServer is a [Server] that also serves completion/complete, as
// runtime.CompletionServer. [NewServer] returns one.
//
// go-sdk takes one completion handler, in ServerOptions, when the server is made. So an
// adapter made with [New] around a finished server can't add completions, and generated
// completion registration fails on it with runtime.ErrUnsupported.
type CompletingServer struct {
	*Server
	mu          sync.RWMutex
	completions map[completionRef]runtime.CompletionHandler
	next        func(context.Context, *mcp.CompleteRequest) (*mcp.CompleteResult, error)
}

var _ runtime.CompletionServer = (*CompletingServer)(nil)

type completionRef struct{ kind, name string }

// NewServer makes a go-sdk server with mcp.NewServer and returns it with an adapter that
// serves completion/complete. The adapter installs its own completion handler in a copy of
// opts. A request for a prompt or template with no registered completion goes to
// opts.CompletionHandler when it is set. Otherwise it gets no suggestions, as on mcpkit.
func NewServer(impl *mcp.Implementation, opts *mcp.ServerOptions) (*mcp.Server, *CompletingServer) {
	c := &CompletingServer{completions: map[completionRef]runtime.CompletionHandler{}}
	var o mcp.ServerOptions
	if opts != nil {
		o = *opts
	}
	c.next = o.CompletionHandler
	o.CompletionHandler = c.complete
	srv := mcp.NewServer(impl, &o)
	c.Server = New(srv)
	return srv, c
}

// AddCompletion registers c for its prompt or resource template, replacing an earlier one.
// A completion handler's context carries a session with no elicitation or sampling, since
// completion/complete has no multi round-trip form.
func (c *CompletingServer) AddCompletion(comp runtime.Completion) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.completions[completionRef{comp.RefType, comp.RefName}] = comp.Handler
	return nil
}

func (c *CompletingServer) complete(ctx context.Context, req *mcp.CompleteRequest) (*mcp.CompleteResult, error) {
	ref := req.Params.Ref
	if ref == nil {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "completion/complete: missing ref"}
	}
	name := ref.Name
	if ref.Type == "ref/resource" {
		name = ref.URI
	}
	c.mu.RLock()
	handler, ok := c.completions[completionRef{ref.Type, name}]
	c.mu.RUnlock()
	if !ok {
		if c.next != nil {
			return c.next(ctx, req)
		}
		return &mcp.CompleteResult{Completion: mcp.CompletionResultDetails{Values: []string{}}}, nil
	}
	result, err := handler(runtime.WithSession(ctx, &session{ss: req.Session}),
		runtime.CompletionRef{Type: ref.Type, Name: ref.Name, URI: ref.URI},
		runtime.CompletionArgument{Name: req.Params.Argument.Name, Value: req.Params.Argument.Value})
	if err != nil {
		return nil, err
	}
	values := result.Values
	if values == nil {
		values = []string{}
	}
	return &mcp.CompleteResult{Completion: mcp.CompletionResultDetails{Values: values, Total: result.Total, HasMore: result.HasMore}}, nil
}
