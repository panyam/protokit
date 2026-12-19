package tests

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/panyam/servicekit/trpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/panyam/protokit/trpc/runtime"
	"github.com/panyam/protokit/trpc/servicekit"
	sessionv1 "github.com/panyam/protokit/trpc/tests/gen/go/session/v1"
	"github.com/panyam/protokit/trpc/tests/gen/go/session/v1/sessionv1connect"
)

// backend registers SessionService's procedures on a router. The parity tests run against
// each one, and expect the same responses.
type backend struct {
	name     string
	register func(t *testing.T, r *trpc.Router)
}

var backends = []backend{
	{"inprocess", func(t *testing.T, r *trpc.Router) {
		h := newHub()
		if err := sessionv1.RegisterSessionServiceTRPC(servicekit.New(r, servicekit.WithEventStore(h.store)), sessions{h}); err != nil {
			t.Fatal(err)
		}
	}},
	{"grpc", func(t *testing.T, r *trpc.Router) {
		if err := sessionv1.ForwardSessionServiceTRPCToGRPC(servicekit.New(r), sessionv1.NewSessionServiceClient(grpcServer(t))); err != nil {
			t.Fatal(err)
		}
	}},
	{"connect", func(t *testing.T, r *trpc.Router) {
		if err := sessionv1.ForwardSessionServiceTRPCToConnect(servicekit.New(r), connectClient(t)); err != nil {
			t.Fatal(err)
		}
	}},
}

// eachBackend runs test once per backend, each with a tRPC server of its own.
func eachBackend(t *testing.T, test func(t *testing.T, srv *httptest.Server)) {
	for _, b := range backends {
		t.Run(b.name, func(t *testing.T) {
			r := trpc.NewRouter()
			b.register(t, r)
			srv := httptest.NewServer(r.Handler("/trpc"))
			t.Cleanup(srv.Close)
			test(t, srv)
		})
	}
}

// grpcServer serves sessions over gRPC on a local port and returns a connection to it.
func grpcServer(t *testing.T) *grpc.ClientConn {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gs := grpc.NewServer()
	sessionv1.RegisterSessionServiceServer(gs, grpcSessions{sessions: sessions{newHub()}})
	go gs.Serve(lis)
	t.Cleanup(gs.Stop)
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// connectClient serves sessions over Connect and returns a client for it.
func connectClient(t *testing.T) sessionv1connect.SessionServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(sessionv1connect.NewSessionServiceHandler(connectSessions{sessions{newHub()}}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return sessionv1connect.NewSessionServiceClient(srv.Client(), srv.URL)
}

// sendStream is a runtime.Stream over a gRPC or Connect server stream, so the gRPC and Connect
// servers run the same Events as the tRPC one.
type sendStream struct {
	ctx  context.Context
	send func(*sessionv1.Event) error
}

func (s sendStream) Context() context.Context                       { return s.ctx }
func (s sendStream) Send(v *sessionv1.Event) error                  { return s.send(v) }
func (s sendStream) SendTracked(_ string, v *sessionv1.Event) error { return s.send(v) }
func (s sendStream) LastEventID() string                            { return "" }
func (s sendStream) Live() error                                    { return nil }

var _ runtime.Stream[sessionv1.Event] = sendStream{}

// grpcSessions serves sessions over gRPC. unimplemented sits one level down, so sessions' methods
// win over its own.
type grpcSessions struct {
	unimplemented
	sessions
}

type unimplemented struct {
	sessionv1.UnimplementedSessionServiceServer
}

func (g grpcSessions) Events(req *sessionv1.EventsRequest, s grpc.ServerStreamingServer[sessionv1.Event]) error {
	return g.sessions.Events(req, sendStream{s.Context(), s.Send})
}

func (g grpcSessions) Follow(req *sessionv1.EventsRequest, s grpc.ServerStreamingServer[sessionv1.Event]) error {
	return g.sessions.Follow(req, sendStream{s.Context(), s.Send})
}

// connectSessions serves sessions as a Connect handler. It turns a gRPC status error into a
// connect error with the same code, message and details.
type connectSessions struct{ s sessions }

func (c connectSessions) GetSession(ctx context.Context, req *connect.Request[sessionv1.GetSessionRequest]) (*connect.Response[sessionv1.Session], error) {
	return unary(c.s.GetSession(ctx, req.Msg))
}

func (c connectSessions) RenameSession(ctx context.Context, req *connect.Request[sessionv1.RenameSessionRequest]) (*connect.Response[sessionv1.Session], error) {
	return unary(c.s.RenameSession(ctx, req.Msg))
}

func (c connectSessions) CountSessions(ctx context.Context, req *connect.Request[sessionv1.CountSessionsRequest]) (*connect.Response[sessionv1.CountSessionsResponse], error) {
	return unary(c.s.CountSessions(ctx, req.Msg))
}

func (c connectSessions) ListSessions(ctx context.Context, req *connect.Request[sessionv1.ListSessionsRequest]) (*connect.Response[sessionv1.ListSessionsResponse], error) {
	return unary(c.s.ListSessions(ctx, req.Msg))
}

func (c connectSessions) GetSessions(ctx context.Context, req *connect.Request[sessionv1.GetSessionsRequest]) (*connect.Response[sessionv1.SessionsByID], error) {
	return unary(c.s.GetSessions(ctx, req.Msg))
}

func (c connectSessions) Fail(ctx context.Context, req *connect.Request[sessionv1.FailRequest]) (*connect.Response[sessionv1.Session], error) {
	return unary(c.s.Fail(ctx, req.Msg))
}

func (c connectSessions) Internal(ctx context.Context, req *connect.Request[sessionv1.GetSessionRequest]) (*connect.Response[sessionv1.Session], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("internal"))
}

func (c connectSessions) Events(ctx context.Context, req *connect.Request[sessionv1.EventsRequest], s *connect.ServerStream[sessionv1.Event]) error {
	return toConnect(c.s.Events(req.Msg, sendStream{ctx, s.Send}))
}

func (c connectSessions) Follow(ctx context.Context, req *connect.Request[sessionv1.EventsRequest], s *connect.ServerStream[sessionv1.Event]) error {
	return toConnect(c.s.Follow(req.Msg, sendStream{ctx, s.Send}))
}

func unary[T any](out *T, err error) (*connect.Response[T], error) {
	if err != nil {
		return nil, toConnect(err)
	}
	return connect.NewResponse(out), nil
}

func toConnect(err error) error {
	st, ok := status.FromError(err)
	if !ok || err == nil {
		return err
	}
	ce := connect.NewError(connect.Code(st.Code()), errors.New(st.Message()))
	for _, d := range st.Proto().GetDetails() {
		msg, uerr := anypb.UnmarshalNew(d, proto.UnmarshalOptions{})
		if uerr != nil {
			continue
		}
		if detail, derr := connect.NewErrorDetail(msg); derr == nil {
			ce.AddDetail(detail)
		}
	}
	return ce
}
