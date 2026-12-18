package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/panyam/protokit/mcp/runtime"
)

// recorder is a minimal runtime adapter. It keeps what generated code registers, renders it as
// MCP's */list results, and runs handlers with a session in their context. It supports every
// session feature except those in lacks.
type recorder struct {
	lacks       map[runtime.Feature]bool
	tools       []runtime.Tool
	resources   []runtime.Resource
	templates   []runtime.ResourceTemplate
	prompts     []runtime.Prompt
	completions []runtime.Completion
}

func (r *recorder) AddTool(t runtime.Tool) error {
	for _, have := range r.tools {
		if have.Name == t.Name {
			return errors.New("duplicate tool")
		}
	}
	r.tools = append(r.tools, t)
	return nil
}
func (r *recorder) Supports(f runtime.Feature) bool { return !r.lacks[f] }

func (r *recorder) AddResource(res runtime.Resource) error {
	r.resources = append(r.resources, res)
	return nil
}
func (r *recorder) AddResourceTemplate(t runtime.ResourceTemplate) error {
	r.templates = append(r.templates, t)
	return nil
}
func (r *recorder) AddPrompt(p runtime.Prompt) error { r.prompts = append(r.prompts, p); return nil }

// completingRecorder adds completion support, as runtime.CompletionServer.
type completingRecorder struct{ recorder }

func (r *completingRecorder) AddCompletion(c runtime.Completion) error {
	r.completions = append(r.completions, c)
	return nil
}

func (r *recorder) tool(name string) runtime.Tool {
	for _, t := range r.tools {
		if t.Name == name {
			return t
		}
	}
	panic("no tool " + name)
}

func (r *recorder) template(uri string) runtime.ResourceTemplate {
	for _, t := range r.templates {
		if t.URITemplate == uri {
			return t
		}
	}
	panic("no template " + uri)
}

func (r *recorder) prompt(name string) runtime.Prompt {
	for _, p := range r.prompts {
		if p.Name == name {
			return p
		}
	}
	panic("no prompt " + name)
}

// lists renders the registrations with the field names and omissions of MCP's */list results.
func (r *recorder) lists() map[string]any {
	tools := []map[string]any{}
	for _, t := range r.tools {
		m := map[string]any{"name": t.Name, "description": t.Description, "inputSchema": json.RawMessage(t.InputSchema)}
		if len(t.OutputSchema) > 0 {
			m["outputSchema"] = json.RawMessage(t.OutputSchema)
		}
		tools = append(tools, m)
	}
	resources := []map[string]any{}
	for _, res := range r.resources {
		resources = append(resources, omitEmpty(map[string]any{"uri": res.URI, "name": res.Name, "description": res.Description, "mimeType": res.MimeType}))
	}
	templates := []map[string]any{}
	for _, t := range r.templates {
		templates = append(templates, omitEmpty(map[string]any{"uriTemplate": t.URITemplate, "name": t.Name, "description": t.Description, "mimeType": t.MimeType}))
	}
	prompts := []map[string]any{}
	for _, p := range r.prompts {
		args := []map[string]any{}
		for _, a := range p.Arguments {
			m := omitEmpty(map[string]any{"name": a.Name, "description": a.Description})
			if a.Required {
				m["required"] = true
			}
			args = append(args, m)
		}
		m := omitEmpty(map[string]any{"name": p.Name, "description": p.Description})
		if len(args) > 0 {
			m["arguments"] = args
		}
		prompts = append(prompts, m)
	}
	return map[string]any{"tools": tools, "resources": resources, "resourceTemplates": templates, "prompts": prompts}
}

func omitEmpty(m map[string]any) map[string]any {
	for k, v := range m {
		if v == "" {
			delete(m, k)
		}
	}
	return m
}

// session implements every optional session interface and records what handlers send.
type session struct {
	elicitAnswer runtime.ElicitResult
	elicited     []runtime.ElicitRequest
	sampled      []runtime.SamplingRequest
	progress     []float64
}

func (s *session) Elicit(_ context.Context, req runtime.ElicitRequest) (runtime.ElicitResult, error) {
	s.elicited = append(s.elicited, req)
	return s.elicitAnswer, nil
}

func (s *session) Sample(_ context.Context, req runtime.SamplingRequest) (runtime.SamplingResult, error) {
	s.sampled = append(s.sampled, req)
	return runtime.SamplingResult{Role: "assistant", Content: runtime.Content{Type: "text", Text: "A fine book."}, Model: "test"}, nil
}

func (s *session) ReportProgress(_ context.Context, progress, _ float64, _ string) error {
	s.progress = append(s.progress, progress)
	return nil
}

func (s *session) String() string { return fmt.Sprintf("session(%d elicited)", len(s.elicited)) }
