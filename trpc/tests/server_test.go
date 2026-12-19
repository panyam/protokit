package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/panyam/servicekit/trpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/panyam/protokit/trpc/runtime"
	"github.com/panyam/protokit/trpc/servicekit"
	sessionv1 "github.com/panyam/protokit/trpc/tests/gen/go/session/v1"
)

// sessions implements SessionServiceTRPCServer for the parity and interop tests. Follow's events
// come from hub.
type sessions struct{ hub *hub }

func (sessions) GetSession(_ context.Context, req *sessionv1.GetSessionRequest) (*sessionv1.Session, error) {
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	if req.Id == "huge" {
		return &sessionv1.Session{Id: "huge", CreatedMs: 1 << 60}, nil
	}
	title := "first"
	meta, _ := structpb.NewStruct(map[string]any{"source": "web", "tags": []any{"a", 1.0}})
	return &sessionv1.Session{
		Id: req.Id, LlmName: "gpt", Title: &title, CreatedMs: 1767225600000, Metadata: meta,
		Status: sessionv1.Status_STATUS_ACTIVE, Quota: wrapperspb.Int64(5),
	}, nil
}

func (sessions) RenameSession(_ context.Context, req *sessionv1.RenameSessionRequest) (*sessionv1.Session, error) {
	return &sessionv1.Session{Id: req.Id, Title: &req.Title}, nil
}

func (sessions) CountSessions(context.Context, *sessionv1.CountSessionsRequest) (*sessionv1.CountSessionsResponse, error) {
	return &sessionv1.CountSessionsResponse{Count: 3}, nil
}

// Events sends the issue's three kinds of event in turn, limit events in all, then ends. A
// limit of zero sends events until the client stops the subscription.
func (sessions) Events(req *sessionv1.EventsRequest, stream runtime.Stream[sessionv1.Event]) error {
	for i := 0; req.Limit == 0 || i < int(req.Limit); i++ {
		ev := &sessionv1.Event{SessionId: req.SessionId}
		switch i % 3 {
		case 0:
			ev.Body = &sessionv1.Event_ProcessingBegin{ProcessingBegin: &sessionv1.ProcessingBegin{MessageId: fmt.Sprint("m", i)}}
		case 1:
			ev.Body = &sessionv1.Event_Message{Message: &sessionv1.MessageDelta{
				MessageId: fmt.Sprint("m", i), Text: "hi",
				Part: &sessionv1.MessageDelta_TextPart{TextPart: &sessionv1.TextPart{Content: "c"}},
			}}
		case 2:
			ev.Body = &sessionv1.Event_Done{Done: &sessionv1.Done{}}
		}
		if err := stream.Send(ev); err != nil {
			return err
		}
		if req.Limit == 0 {
			select {
			case <-stream.Context().Done():
				return nil
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	return nil
}

func (sessions) ListSessions(context.Context, *sessionv1.ListSessionsRequest) (*sessionv1.ListSessionsResponse, error) {
	return &sessionv1.ListSessionsResponse{Sessions: []*sessionv1.Summary{{Id: "s1", Title: "first"}, {Id: "s2", Title: "second"}}}, nil
}

// GetSessions returns a summary for each id, titled "title <id>". An empty id is an error.
func (sessions) GetSessions(_ context.Context, req *sessionv1.GetSessionsRequest) (*sessionv1.SessionsByID, error) {
	out := &sessionv1.SessionsByID{Sessions: map[string]*sessionv1.Summary{}}
	for _, id := range req.Ids {
		if id == "" {
			return nil, status.Error(codes.InvalidArgument, "empty id")
		}
		out.Sessions[id] = &sessionv1.Summary{Id: id, Title: "title " + id}
	}
	return out, nil
}

func (sessions) Fail(_ context.Context, req *sessionv1.FailRequest) (*sessionv1.Session, error) {
	st := status.New(codes.Code(req.Code), req.Message)
	if req.Code == int32(codes.FailedPrecondition) {
		st, _ = st.WithDetails(wrapperspb.String("version=5"))
	}
	return nil, st.Err()
}

// newRouter serves SessionService with h's store, so Follow resumes.
func newRouter(t testing.TB, h *hub, opts ...trpc.Option) *trpc.Router {
	t.Helper()
	r := trpc.NewRouter(opts...)
	if err := sessionv1.RegisterSessionServiceTRPC(servicekit.New(r, servicekit.WithEventStore(h.store)), sessions{h}); err != nil {
		t.Fatal(err)
	}
	return r
}

func serveHub(t *testing.T) (*httptest.Server, *hub) {
	t.Helper()
	h := newHub()
	srv := httptest.NewServer(newRouter(t, h).Handler("/trpc"))
	t.Cleanup(srv.Close)
	return srv, h
}

func call(t *testing.T, srv *httptest.Server, method, path, input string) (int, string) {
	t.Helper()
	var resp *http.Response
	var err error
	if method == "GET" {
		resp, err = http.Get(srv.URL + "/trpc/" + path + "?input=" + url.QueryEscape(input))
	} else {
		resp, err = http.Post(srv.URL+"/trpc/"+path, "application/json", strings.NewReader(input))
	}
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func sameJSON(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("not JSON: %s", got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("want is not JSON: %s", want)
	}
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Fatalf("got  %s\nwant %s", gb, wb)
	}
}

func TestQuery(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		code, body := call(t, srv, "GET", "get-session", `{"id":"s1"}`)
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		sameJSON(t, body, `{"result":{"data":{"id":"s1","llm-name":"gpt","title":"first","createdMs":1767225600000,`+
			`"metadata":{"source":"web","tags":["a",1]},"turns":0,"status":"STATUS_ACTIVE","tags":[],"counts":{},`+
			`"blob":"","score":0,"archived":false,"quota":5,"size":0,"ratio":0,"viewers":[]}}}`)

		code, body = call(t, srv, "GET", "count-sessions", ``)
		if code != 200 {
			t.Fatalf("count-sessions: %d %s", code, body)
		}
		sameJSON(t, body, `{"result":{"data":{"count":3}}}`)
	})
}

func TestMutation(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		code, body := call(t, srv, "POST", "session.rename", `{"id":"s1","title":"new"}`)
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		var out struct{ Result struct{ Data map[string]any } }
		json.Unmarshal([]byte(body), &out)
		if out.Result.Data["title"] != "new" || out.Result.Data["id"] != "s1" {
			t.Fatalf("rename: %s", body)
		}

		if code, body := call(t, srv, "GET", "session.rename", `{}`); code != 405 {
			t.Fatalf("a mutation over GET: %d %s", code, body)
		}
	})
}

func TestExcludedMethod(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		if code, body := call(t, srv, "GET", "internal", `{"id":"s1"}`); code != 404 {
			t.Fatalf("excluded rpc: %d %s", code, body)
		}
	})
}

// TestErrorCodes checks that each gRPC status a handler returns reaches the client with the
// mapped tRPC code and HTTP status. Forwarded, the status crosses gRPC, or becomes a connect
// error, first.
func TestErrorCodes(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		cases := []struct {
			grpc codes.Code
			trpc string
			http int
		}{
			{codes.InvalidArgument, "BAD_REQUEST", 400},
			{codes.NotFound, "NOT_FOUND", 404},
			{codes.AlreadyExists, "CONFLICT", 409},
			{codes.PermissionDenied, "FORBIDDEN", 403},
			{codes.Unauthenticated, "UNAUTHORIZED", 401},
			{codes.ResourceExhausted, "TOO_MANY_REQUESTS", 429},
			{codes.Unimplemented, "NOT_IMPLEMENTED", 501},
			{codes.Unavailable, "SERVICE_UNAVAILABLE", 503},
			{codes.DeadlineExceeded, "TIMEOUT", 408},
			{codes.Internal, "INTERNAL_SERVER_ERROR", 500},
		}
		for _, c := range cases {
			code, body := call(t, srv, "POST", "fail", fmt.Sprintf(`{"code":%d,"message":"m"}`, c.grpc))
			var out struct {
				Error struct {
					Message string
					Data    struct{ Code string }
				}
			}
			json.Unmarshal([]byte(body), &out)
			if code != c.http || out.Error.Data.Code != c.trpc || out.Error.Message != "m" {
				t.Errorf("%s: %d %s, want %d %s", c.grpc, code, body, c.http, c.trpc)
			}
		}

		_, body := call(t, srv, "POST", "fail", fmt.Sprintf(`{"code":%d,"message":"stale"}`, codes.FailedPrecondition))
		sameJSON(t, body, `{"error":{"message":"stale","code":-32012,"data":{"code":"PRECONDITION_FAILED","httpStatus":412,"path":"fail",`+
			`"details":[{"@type":"type.googleapis.com/google.protobuf.StringValue","value":"version=5"}]}}}`)
	})
}

func TestBadInput(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		code, body := call(t, srv, "GET", "get-session", `{"id":5}`)
		if code != 400 || !strings.Contains(body, `invalid input: id: want a string, got 5`) {
			t.Fatalf("%d %s", code, body)
		}
	})
}

// TestUnsafeInt64 checks that an int64 a JavaScript client would round fails on the server, as
// an internal error, rather than reaching the client rounded.
func TestUnsafeInt64(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		code, body := call(t, srv, "GET", "get-session", `{"id":"huge"}`)
		if code != 500 || strings.Contains(body, "1152921504606846976") {
			t.Fatalf("%d %s", code, body)
		}
	})
}

func TestSubscription(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/trpc", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.WriteMessage(websocket.TextMessage, []byte(`{"id":1,"method":"subscription","params":{"path":"ai-response","input":{"sessionId":"s1","limit":3}}}`))
		for _, want := range []string{
			`{"id":1,"result":{"type":"started"}}`,
			`{"id":1,"result":{"type":"data","data":{"sessionId":"s1","kind":"processing-begin","messageId":"m0"}}}`,
			`{"id":1,"result":{"type":"data","data":{"sessionId":"s1","kind":"message","messageId":"m1","text":"hi","partType":"text","content":"c"}}}`,
			`{"id":1,"result":{"type":"data","data":{"sessionId":"s1","kind":"done"}}}`,
			`{"id":1,"result":{"type":"stopped"}}`,
		} {
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			_, msg, err := conn.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			sameJSON(t, string(msg), want)
		}
	})
}

// TestResume stores e1 to e3 for session r1, then subscribes to follow with lastEventId e1. The
// client should get e2 and e3 from the store, then e4 once the hub publishes it.
func TestResume(t *testing.T) {
	srv, h := serveHub(t)
	for range 3 {
		if _, err := h.publish("r1"); err != nil {
			t.Fatal(err)
		}
	}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/trpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.WriteMessage(websocket.TextMessage, []byte(`{"id":1,"method":"subscription","params":{"path":"follow","input":{"sessionId":"r1"},"lastEventId":"e1"}}`))
	event := func(id string) string {
		return `{"id":1,"result":{"type":"data","id":"` + id + `","data":{"id":"` + id + `","data":` +
			`{"sessionId":"r1","kind":"processing-begin","messageId":"` + id + `"}}}}`
	}
	read := func(want string) {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for %s: %v", want, err)
		}
		sameJSON(t, string(msg), want)
	}
	read(`{"id":1,"result":{"type":"started"}}`)
	read(event("e2"))
	read(event("e3"))
	if _, err := h.publish("r1"); err != nil {
		t.Fatal(err)
	}
	read(event("e4"))
}

// TestOutputBody checks that list-sessions sends its summaries as a bare array.
func TestOutputBody(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		code, body := call(t, srv, "GET", "list-sessions", ``)
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		sameJSON(t, body, `{"result":{"data":[{"id":"s1","title":"first"},{"id":"s2","title":"second"}]}}`)
	})
}

// TestInputBody checks that get-sessions takes a bare array of ids and sends a bare object.
func TestInputBody(t *testing.T) {
	eachBackend(t, func(t *testing.T, srv *httptest.Server) {
		code, body := call(t, srv, "GET", "get-sessions", `["s1","s2"]`)
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		sameJSON(t, body, `{"result":{"data":{"s1":{"id":"s1","title":"title s1"},"s2":{"id":"s2","title":"title s2"}}}}`)

		code, body = call(t, srv, "GET", "get-sessions", ``)
		if code != 200 {
			t.Fatalf("no input: %d %s", code, body)
		}
		sameJSON(t, body, `{"result":{"data":{}}}`)

		code, body = call(t, srv, "GET", "get-sessions", `{"ids":["s1"]}`)
		if code != 400 || !strings.Contains(body, `invalid input: input: want an array, got {\"ids\":[\"s1\"]}`) {
			t.Fatalf("an object for a bare array: %d %s", code, body)
		}
	})
}
