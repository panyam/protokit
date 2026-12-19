// Package servicekit adapts servicekit's tRPC router to protokit's trpc runtime, so code from
// protoc-gen-trpc serves through github.com/panyam/servicekit/trpc.
//
//	r := trpc.NewRouter()
//	if err := sessionv1.RegisterSessionServiceTRPC(servicekit.New(r), impl); err != nil {
//		log.Fatal(err)
//	}
//	mux.Handle("/trpc/", r.Handler("/trpc"))
//
// With [WithEventStore], a subscription whose rpc sets resume_key resumes after a reconnect.
// Publishers write each event with [StoreEvent] before they publish it, and the method calls
// stream.Live once it is listening.
//
// It is its own module, so only servers that use servicekit pull it in.
package servicekit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/panyam/protokit/trpc/runtime"
	gohttp "github.com/panyam/servicekit/http"
	"github.com/panyam/servicekit/trpc"
	"google.golang.org/protobuf/proto"
)

// Option configures the Server New returns.
type Option func(*server)

// WithEventStore turns on servicekit's trpc.WithResume for every subscription with a StreamID,
// which generated code sets from resume_key. A client that resubscribes with lastEventId gets
// the events in store after it, then the live ones, each once. Subscriptions without a StreamID
// don't resume.
func WithEventStore(store gohttp.EventStore) Option {
	return func(s *server) { s.store = store }
}

// New returns a runtime.Server that registers each procedure on r.
func New(r *trpc.Router, opts ...Option) runtime.Server {
	s := &server{r: r}
	for _, o := range opts {
		o(s)
	}
	return s
}

type server struct {
	r     *trpc.Router
	store gohttp.EventStore
}

// StoreEvent stores ev under id in streamID's stream, for a subscription to replay after a
// reconnect. It encodes ev with runtime.Marshal, as the subscription sends it. servicekit's own
// trpc.StoreEvent uses encoding/json, so a replayed event would lose its JSON names and flattened
// oneofs.
func StoreEvent(store gohttp.EventStore, streamID, id string, ev proto.Message) error {
	data, err := runtime.Marshal(ev)
	if err != nil {
		return err
	}
	return trpc.StoreEvent(store, streamID, id, json.RawMessage(data))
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
		var opts []trpc.SubscriptionOption[json.RawMessage]
		if s.store != nil && p.StreamID != nil {
			opts = append(opts, trpc.WithResume(s.store, func(in json.RawMessage) string { return p.StreamID(in) }))
		}
		trpc.Subscription(s.r, p.Path, func(ctx context.Context, in json.RawMessage, sink *trpc.Sink[json.RawMessage]) error {
			return toTRPC(subscribe(ctx, in, sinkOf{sink}))
		}, opts...)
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
