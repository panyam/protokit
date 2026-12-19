// Package servicekit adapts servicekit's tRPC router to protokit's trpc runtime, so code from
// protoc-gen-trpc serves through github.com/panyam/servicekit/trpc.
//
//	r := trpc.NewRouter()
//	if err := sessionv1.RegisterSessionServiceTRPC(servicekit.New(r), impl); err != nil {
//		log.Fatal(err)
//	}
//	mux.Handle("/trpc/", r.Handler("/trpc"))
//
// It is its own module, so only servers that use servicekit pull it in.
package servicekit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/panyam/protokit/trpc/runtime"
	"github.com/panyam/servicekit/trpc"
)

// New returns a runtime.Server that registers each procedure on r.
func New(r *trpc.Router) runtime.Server {
	return &server{r: r}
}

type server struct {
	r *trpc.Router
}

// AddProcedure registers p on the router. servicekit panics on a path it already has, and
// AddProcedure returns that as an error instead.
func (s *server) AddProcedure(p runtime.Procedure) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("%v", rec)
		}
	}()
	switch p.Type {
	case runtime.Query:
		trpc.Query(s.r, p.Path, unary(p.Handler))
	case runtime.Mutation:
		trpc.Mutation(s.r, p.Path, unary(p.Handler))
	case runtime.Subscription:
		subscribe := p.Subscribe
		trpc.Subscription(s.r, p.Path, func(ctx context.Context, in json.RawMessage, sink *trpc.Sink[json.RawMessage]) error {
			return toTRPC(subscribe(ctx, in, sinkOf{sink}))
		})
	default:
		return fmt.Errorf("unknown procedure type %q", p.Type)
	}
	return nil
}

// sinkOf hands servicekit's Sink to a runtime.SubscribeHandler.
type sinkOf struct{ s *trpc.Sink[json.RawMessage] }

func (k sinkOf) Send(id string, ev json.RawMessage) error {
	if id == "" {
		return k.s.Send(ev)
	}
	return k.s.SendTracked(id, ev)
}

func (k sinkOf) LastEventID() string { return k.s.LastEventID() }

func (k sinkOf) Live() error { return k.s.Live() }

func unary(h runtime.Handler) func(context.Context, json.RawMessage) (json.RawMessage, error) {
	return func(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
		out, err := h(ctx, in)
		if err != nil {
			return nil, toTRPC(err)
		}
		return out, nil
	}
}

// toTRPC turns a runtime.Error into servicekit's error with the same code, message and data.
// servicekit sends any other error as INTERNAL_SERVER_ERROR without its text.
func toTRPC(err error) error {
	var re *runtime.Error
	if !errors.As(err, &re) {
		return err
	}
	te := trpc.NewError(trpc.Code(re.Code), re.Message).WithData(re.Data)
	te.Cause = err
	return te
}
