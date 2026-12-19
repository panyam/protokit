package runtime

import (
	"context"
	"errors"

	"google.golang.org/protobuf/proto"
)

// Stream sends the events of one subscription. Generated code passes one to a server-streaming
// method, in place of grpc's ServerStreamingServer. Context ends when the client stops the
// subscription or disconnects.
type Stream[T any] interface {
	Context() context.Context
	// Send encodes v with [Marshal] and sends it untracked. It fails when v doesn't encode, or
	// once the client has gone.
	Send(v *T) error
	// SendTracked sends v as Send does, with an event id. A client that reconnects sends back the
	// last id it got, and a resumable subscription replays the stored events after it. The id
	// can't be empty.
	SendTracked(id string, v *T) error
	// LastEventID returns the id the client resubscribed with, or "" on a first subscribe.
	LastEventID() string
	// Live tells the adapter the method is listening to its live source. A resumable
	// subscription must call it: the adapter holds back what the method sends until Live, then
	// sends the stored events after LastEventID, then the held ones. Returning nil also calls
	// it. On a subscription that isn't resuming it does nothing.
	Live() error
}

// NewStream returns a Stream that sends each event through sink.
func NewStream[T any, PT interface {
	*T
	proto.Message
}](ctx context.Context, sink Sink) Stream[T] {
	return &stream[T, PT]{ctx: ctx, sink: sink}
}

type stream[T any, PT interface {
	*T
	proto.Message
}] struct {
	ctx  context.Context
	sink Sink
}

func (s *stream[T, PT]) Context() context.Context { return s.ctx }

func (s *stream[T, PT]) Send(v *T) error { return s.send("", v) }

func (s *stream[T, PT]) SendTracked(id string, v *T) error {
	if id == "" {
		return errors.New("trpc: a tracked event needs an id")
	}
	return s.send(id, v)
}

func (s *stream[T, PT]) send(id string, v *T) error {
	data, err := Marshal(PT(v))
	if err != nil {
		return err
	}
	return s.sink.Send(id, data)
}

func (s *stream[T, PT]) LastEventID() string { return s.sink.LastEventID() }

func (s *stream[T, PT]) Live() error { return s.sink.Live() }
