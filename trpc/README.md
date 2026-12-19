# protoc-gen-trpc

`protoc-gen-trpc` serves annotated proto services as tRPC v11 procedures. A TypeScript frontend
built on `@trpc/client` calls them unchanged. Each rpc you annotate becomes a query, a mutation
or a subscription. The generated Go code calls `github.com/panyam/protokit/trpc/runtime` and
never a tRPC library. An adapter connects the runtime to the library that serves the wire.
protokit ships one, for servicekit's `trpc` module.

The same proto can also generate gRPC, Connect or grpc-gateway code, so one service can serve
every protocol from one definition.

## Annotate a service

```proto
import "protokit/trpc/v1/annotations.proto";

service SessionService {
  option (protokit.trpc.v1.service) = { path_case: KEBAB };

  rpc GetSession(GetSessionRequest) returns (Session);   // query at get-session

  rpc RenameSession(RenameSessionRequest) returns (Session) {
    option (protokit.trpc.v1.method) = { path: "session.rename" };   // mutation
  }

  rpc Events(EventsRequest) returns (stream Event) {
    option (protokit.trpc.v1.method) = { path: "ai-response" };   // subscription
  }
}
```

An rpc becomes a procedure when it sets `(protokit.trpc.v1.method)`, or when its service sets
`(protokit.trpc.v1.service)`. `exclude: true` on the method leaves it out.

The procedure type comes from the rpc:

- A server-streaming rpc is a subscription.
- A unary rpc is a query when its name starts with the word `Get` or `List`, or when it sets
  `idempotency_level = NO_SIDE_EFFECTS`. Any other unary rpc is a mutation.
- `type: QUERY` or `type: MUTATION` on the method overrides the name rule.
- A client-streaming or bidirectional rpc fails generation.

A method without a `path` gets one from its name. The service's `path_case` picks
`LOWER_CAMEL` (`getSession`, the default), `KEBAB` (`get-session`) or `SNAKE` (`get_session`),
and `path_prefix` goes in front, as in `session.getSession`. Two procedures at one path fail
generation.

`trpc/protos/protokit/trpc/v1/annotations.proto` documents every option. The annotations publish
to `buf.build/protokit/trpc`.

## Generate

```yaml
# buf.gen.yaml
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen
    opt: paths=source_relative
  - local: protoc-gen-trpc
    out: gen
    opt: paths=source_relative
```

Install the plugin with `go install github.com/panyam/protokit/trpc/cmd/protoc-gen-trpc@latest`.
Each file with procedures gets a `.pb.trpc.go` next to its `.pb.go`, with two declarations per
service:

```go
type SessionServiceTRPCServer interface {
	GetSession(ctx context.Context, req *GetSessionRequest) (*Session, error)
	RenameSession(ctx context.Context, req *RenameSessionRequest) (*Session, error)
	Events(req *EventsRequest, stream runtime.Stream[Event]) error
}

func RegisterSessionServiceTRPC(srv runtime.Server, impl SessionServiceTRPCServer) error
```

The unary methods match the gRPC server interface, so a gRPC implementation satisfies them. A
streaming method gets a `runtime.Stream` in place of grpc's stream. Its `Context()` ends when the
client stops the subscription or disconnects.

### Forward to a gRPC or Connect service

The `variants` option adds forwarders. A tRPC server then fronts a service running elsewhere.

```yaml
  - local: protoc-gen-trpc
    out: gen
    opt:
      - paths=source_relative
      - variants=grpc     # ForwardSessionServiceTRPCToGRPC
      - variants=connect  # ForwardSessionServiceTRPCToConnect
```

```go
conn, _ := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
err := sessionv1.ForwardSessionServiceTRPCToGRPC(servicekit.New(r), sessionv1.NewSessionServiceClient(conn))

// connect-go v2: connectrpc.com/connect/v2 and its connecthttp package
client := connect.NewClient(connecthttp.NewTransport(http.DefaultClient, baseURL))
err = sessionv1.ForwardSessionServiceTRPCToConnect(servicekit.New(r), client)
```

The gRPC forwarder takes an interface with only the procedures' methods, so the client
protoc-gen-go-grpc generates satisfies it. The Connect forwarder takes connect-go v2's
`*connect.Client`, the same one you pass to the generated `NewSessionServiceClient`. It calls
`CallUnary` and `CallServerStream` itself, because v2's per-rpc stream types live in the
`...connect` package, and the forwarder's package can't import it. Repeat the option for both,
since protoc splits plugin options on commas. connect-go v1 isn't supported. A forwarded
subscription sends its events untracked, so it can't resume.

## Resume a subscription

wsLink reconnects after a dropped socket or a server's `Drain`. It resubscribes with the id of the
last tracked event it got. A resumable subscription replays the events the client missed, then
goes on with live ones. It needs three things.

`resume_key` names the request field that picks the stream of stored events:

```protobuf
rpc Follow(EventsRequest) returns (stream Event) {
  option (protokit.trpc.v1.method) = { resume_key: "session_id" };
}
```

The publisher stores each event before it publishes it, with the adapter's `StoreEvent`. It
encodes the event as the subscription would send it:

```go
store := gohttp.NewMemoryEventStore(1000) // github.com/panyam/servicekit/http
servicekit.StoreEvent(store, ev.SessionId, id, ev)
```

The method sends tracked events, and calls `Live` once it listens to its source:

```go
func (s *server) Follow(req *EventsRequest, stream runtime.Stream[Event]) error {
	events, stop := s.listen(req.SessionId)
	defer stop()
	if err := stream.Live(); err != nil {
		return err
	}
	for t := range events { // t.ID is the id the publisher stored the event under
		if err := stream.SendTracked(t.ID, t.Event); err != nil {
			return err
		}
	}
	return nil
}
```

`servicekit.New(r, servicekit.WithEventStore(store))` turns resume on. On a resumed subscription
the adapter holds back what the method sends until `Live`. Then it sends the stored events after
the client's last id, then the held ones, and skips any id it already sent. Without `Live` the
held events wait until the method returns. `stream.LastEventID()` gives the client's last id, or
`""` on a first subscribe.

## Serve through servicekit

```go
import (
	"github.com/panyam/protokit/trpc/servicekit"
	"github.com/panyam/servicekit/trpc"
)

r := trpc.NewRouter() // or trpc.NewRouter(trpc.WithTransformer(trpc.SuperJSON))
if err := sessionv1.RegisterSessionServiceTRPC(servicekit.New(r), impl); err != nil {
	log.Fatal(err)
}
mux.Handle("/trpc", r.Handler("/trpc"))  // wsLink dials the mount itself
mux.Handle("/trpc/", r.Handler("/trpc"))
```

`github.com/panyam/protokit/trpc/servicekit` is its own module, so only servers that use
servicekit pull it in. servicekit's
[README](https://github.com/panyam/servicekit/tree/main/trpc) lists the links it serves.

## JSON

The runtime has its own codec, `runtime.Marshal` and `runtime.Unmarshal`. It follows protojson
with three changes, each for a frontend written against a Node tRPC server:

- **Zero values go out.** A field without presence goes out even at its zero value, so the
  client reads `0`, `""` or `false`, never `undefined`. An unset proto3 `optional` field or
  message field is left out, and the client reads `undefined`.
- **64-bit integers are numbers.** `int64` and `uint64` go out as JSON numbers, not strings.
  JavaScript holds an integer exactly up to 2^53-1, so a larger value fails to encode on the
  server. The call then fails with `INTERNAL_SERVER_ERROR`. Use a `string` field for values
  such as snowflake IDs.
- **Flattened oneofs.** `(protokit.trpc.v1.flatten)` on a oneof encodes it as a discriminated
  union, the shape many TypeScript event streams use:

  ```proto
  message Event {
    string session_id = 1 [json_name = "sessionId"];
    oneof body {
      option (protokit.trpc.v1.flatten) = { discriminator: "kind" };
      ProcessingBegin processing_begin = 10 [(protokit.trpc.v1.variant) = "processing-begin"];
      MessageDelta message = 11 [(protokit.trpc.v1.variant) = "message"];
    }
  }
  ```

  An `Event` with `processing_begin { message_id: "m1" }` goes out as
  `{"sessionId":"s1","kind":"processing-begin","messageId":"m1"}`. protojson would give
  `{"sessionId":"s1","processingBegin":{"messageId":"m1"}}`. A member without `variant` takes its
  json_name as its value. Every member must be a message of your own. Generation fails when a
  member's keys collide with the parent's keys or the discriminator.

Field names come from `json_name`, so a name such as `llm-name` works. `google.protobuf.Struct`,
`Value` and `ListValue` pass through as plain JSON. Other well-known types encode as in protojson,
such as a `Timestamp` as an RFC 3339 string.

Decoding also accepts protojson's forms: proto field names, and 64-bit integers as strings. It
ignores fields the message doesn't have, as a tRPC server's zod input strips them by default.
Bad input fails with `BAD_REQUEST`, and the message gives the field's path, such as
`invalid input: owner.age: want a 32-bit integer, got "x"`.

### Bare arrays and objects

An rpc takes and returns messages, so a list result sits in a field of a response message. A
Node tRPC procedure often returns the bare array, and its frontend reads it as one.
`output_body` sends one field as the whole output, as google.api.http's `response_body` does.
`input_body` does the same for the input, as its `body` does:

```protobuf
rpc ListSessions(ListSessionsRequest) returns (ListSessionsResponse) {
  option (protokit.trpc.v1.method) = { output_body: "sessions" };
}
message ListSessionsResponse { repeated Summary sessions = 1; }
// sends [{"id":"s1","title":"first"}] in place of {"sessions":[...]}

rpc GetSessions(GetSessionsRequest) returns (SessionsByID) {
  option (protokit.trpc.v1.method) = { input_body: "ids", output_body: "sessions" };
}
message GetSessionsRequest { repeated string ids = 1; }
message SessionsByID { map<string, Summary> sessions = 1; }
// takes ["s1","s2"] and sends {"s1":{...},"s2":{...}}
```

The named field must be the message's only field, and must be repeated or a map. A repeated
field goes out as an array and a map as an object. An empty field gives `[]` or `{}`, and an
empty input decodes as an empty field. `output_body` works on queries and mutations, and
`input_body` on any procedure. The forwarders follow both options.

## Errors

A handler error reaches the client as follows:

- A gRPC status maps to the nearest tRPC code. Status details go in `error.data.details`, each
  as protojson. A ConnectRPC error maps the same way, for the Connect forwarder.
- A `*runtime.Error`, from `runtime.NewError(runtime.NotFound, "no session").WithData(...)`,
  reaches the client with its own code, message and data.
- servicekit sends any other error as `INTERNAL_SERVER_ERROR` and hides its text.

| gRPC | tRPC |
|---|---|
| `InvalidArgument`, `OutOfRange` | `BAD_REQUEST` |
| `NotFound` | `NOT_FOUND` |
| `AlreadyExists`, `Aborted` | `CONFLICT` |
| `PermissionDenied` | `FORBIDDEN` |
| `Unauthenticated` | `UNAUTHORIZED` |
| `ResourceExhausted` | `TOO_MANY_REQUESTS` |
| `FailedPrecondition` | `PRECONDITION_FAILED` |
| `DeadlineExceeded` | `TIMEOUT` |
| `Canceled` | `CLIENT_CLOSED_REQUEST` |
| `Unimplemented` | `NOT_IMPLEMENTED` |
| `Unavailable` | `SERVICE_UNAVAILABLE` |
| `Unknown`, `Internal`, `DataLoss` | `INTERNAL_SERVER_ERROR` |

## Write an adapter

An adapter implements `runtime.Server`, one method:

```go
AddProcedure(runtime.Procedure) error
```

A `Procedure` has a path, a type and a handler over raw JSON. A query or mutation sets `Handler`,
and a subscription sets `Subscribe`. `Subscribe` sends events through a `runtime.Sink`, with
`Send(id, event)`, `LastEventID` and `Live`. A resumable subscription also sets `StreamID`. The
adapter turns a returned `*runtime.Error` into its library's error. `trpc/servicekit` is about
130 lines.

## Tests

- `trpc/tests` holds a fixture service. Its tests serve it through servicekit and check the wire.
  Each runs three times: in-process, forwarded to gRPC, and forwarded to Connect (connect-go
  v2).
- `make test-trpc-integration` at the repo root regenerates the fixture and runs them.
- `TestInterop` runs the pinned `@trpc/client` against the fixture. Run `pnpm install` in
  `trpc/tests/interop` first. `make ci-ts` runs it the way CI does.
