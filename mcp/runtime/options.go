package runtime

import (
	"path/filepath"
	"strings"
)

// Option changes how generated code registers on a Server. Register functions take options
// and pass the server through WithOptions.
type Option func(*options)

type options struct {
	include []string
	exclude []string
	profile *Profile
}

// IncludeMethods registers only the definitions whose rpc matches one of the globs. A glob
// matches the method's short name ("Get*") or its full name ("books.v1.BookService.*"), as
// filepath.Match does. A definition without a Method always registers.
func IncludeMethods(globs ...string) Option {
	return func(o *options) { o.include = append(o.include, globs...) }
}

// ExcludeMethods skips the definitions whose rpc matches one of the globs. Exclusion wins
// over IncludeMethods.
func ExcludeMethods(globs ...string) Option {
	return func(o *options) { o.exclude = append(o.exclude, globs...) }
}

// WithOptions returns srv with opts applied to every definition added through it. With no
// options it returns srv itself. The result is a CompletionServer exactly when srv is one.
func WithOptions(srv Server, opts ...Option) Server {
	if len(opts) == 0 {
		return srv
	}
	o := &options{}
	for _, opt := range opts {
		opt(o)
	}
	base := &optionServer{inner: srv, o: o}
	if cs, ok := srv.(CompletionServer); ok {
		return &optionCompletionServer{optionServer: base, cs: cs}
	}
	return base
}

type optionServer struct {
	inner Server
	o     *options
}

func (s *optionServer) AddTool(t Tool) error {
	if !s.o.keep(t.Method) {
		return nil
	}
	if s.o.profile != nil {
		var err error
		if t, err = strictTool(t, s.o.profile); err != nil {
			return err
		}
	}
	return s.inner.AddTool(t)
}

func (s *optionServer) AddResource(r Resource) error {
	if !s.o.keep(r.Method) {
		return nil
	}
	return s.inner.AddResource(r)
}

func (s *optionServer) AddResourceTemplate(t ResourceTemplate) error {
	if !s.o.keep(t.Method) {
		return nil
	}
	return s.inner.AddResourceTemplate(t)
}

func (s *optionServer) AddPrompt(p Prompt) error {
	if !s.o.keep(p.Method) {
		return nil
	}
	return s.inner.AddPrompt(p)
}

type optionCompletionServer struct {
	*optionServer
	cs CompletionServer
}

func (s *optionCompletionServer) AddCompletion(c Completion) error {
	if !s.o.keep(c.Method) {
		return nil
	}
	return s.cs.AddCompletion(c)
}

// keep reports whether the definition for method passes the include and exclude globs.
func (o *options) keep(method string) bool {
	if method == "" {
		return true
	}
	short := method[strings.LastIndexByte(method, '.')+1:]
	matches := func(globs []string) bool {
		for _, g := range globs {
			if ok, _ := filepath.Match(g, short); ok {
				return true
			}
			if ok, _ := filepath.Match(g, method); ok {
				return true
			}
		}
		return false
	}
	if matches(o.exclude) {
		return false
	}
	return len(o.include) == 0 || matches(o.include)
}
