package runtime

import (
	"context"

	"google.golang.org/protobuf/proto"
)

// Stream sends the events of one subscription. Generated code passes one to a server-streaming
// method, in place of grpc's ServerStreamingServer. Context ends when the client stops the
// subscription or disconnects.
type Stream[T any] interface {
	Context() context.Context
	// Send encodes v with [Marshal] and sends it. It fails when v doesn't encode, or once the
	// client has gone.
	Send(v *T) error
}

// NewStream returns a Stream that sends each event through emit.
func NewStream[T any, PT interface {
	*T
	proto.Message
}](ctx context.Context, emit Emit) Stream[T] {
	return &stream[T, PT]{ctx: ctx, emit: emit}
}

type stream[T any, PT interface {
	*T
	proto.Message
}] struct {
	ctx  context.Context
	emit Emit
}

func (s *stream[T, PT]) Context() context.Context { return s.ctx }

func (s *stream[T, PT]) Send(v *T) error {
	data, err := Marshal(PT(v))
	if err != nil {
		return err
	}
	return s.emit(data)
}
