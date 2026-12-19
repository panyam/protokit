package servicekit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/panyam/protokit/trpc/runtime"
	gohttp "github.com/panyam/servicekit/http"
	"github.com/panyam/servicekit/trpc"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func serve(t *testing.T, procs ...runtime.Procedure) *httptest.Server {
	t.Helper()
	return serveWith(t, nil, procs...)
}

func serveWith(t *testing.T, opts []Option, procs ...runtime.Procedure) *httptest.Server {
	t.Helper()
	r := trpc.NewRouter()
	if err := runtime.AddProcedures(New(r, opts...), procs...); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(r.Handler("/trpc"))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, srv *httptest.Server, path, input string) (int, string) {
	t.Helper()
	resp, err := http.Get(srv.URL + "/trpc/" + path + "?input=" + url.QueryEscape(input))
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
		t.Fatalf("response isn't JSON: %s", got)
	}
	json.Unmarshal([]byte(want), &w)
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Fatalf("got  %s\nwant %s", gb, wb)
	}
}

func echo(_ context.Context, in json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{"got":` + string(in) + `}`), nil
}

func TestQueryAndMutation(t *testing.T) {
	srv := serve(t,
		runtime.Procedure{Path: "echo", Type: runtime.Query, Handler: echo},
		runtime.Procedure{Path: "set", Type: runtime.Mutation, Handler: echo},
	)
	status, body := get(t, srv, "echo", `{"a":1}`)
	if status != 200 {
		t.Fatalf("query: %d %s", status, body)
	}
	sameJSON(t, body, `{"result":{"data":{"got":{"a":1}}}}`)

	resp, err := http.Post(srv.URL+"/trpc/set", "application/json", strings.NewReader(`{"b":2}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	sameJSON(t, string(b), `{"result":{"data":{"got":{"b":2}}}}`)
}

func TestErrors(t *testing.T) {
	srv := serve(t,
		runtime.Procedure{Path: "missing", Type: runtime.Query, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return nil, runtime.NewError(runtime.NotFound, "no session").WithData(map[string]any{"sessionId": "s1"})
		}},
		runtime.Procedure{Path: "plain", Type: runtime.Query, Handler: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			return nil, errors.New("db password is hunter2")
		}},
	)
	status, body := get(t, srv, "missing", `{}`)
	if status != 404 {
		t.Fatalf("status %d", status)
	}
	sameJSON(t, body, `{"error":{"message":"no session","code":-32004,"data":{"code":"NOT_FOUND","httpStatus":404,"path":"missing","sessionId":"s1"}}}`)

	status, body = get(t, srv, "plain", `{}`)
	if status != 500 || strings.Contains(body, "hunter2") {
		t.Fatalf("plain error: %d %s", status, body)
	}
}

func TestDuplicatePath(t *testing.T) {
	r := trpc.NewRouter()
	s := New(r)
	p := runtime.Procedure{Path: "a", Type: runtime.Query, Handler: echo}
	if err := s.AddProcedure(p); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProcedure(p); err == nil || !strings.Contains(err.Error(), "registered twice") {
		t.Fatalf("second AddProcedure = %v", err)
	}
}

func TestSubscription(t *testing.T) {
	srv := serve(t, runtime.Procedure{Path: "count", Type: runtime.Subscription,
		Subscribe: func(ctx context.Context, in json.RawMessage, sink runtime.Sink) error {
			var req struct{ N int }
			json.Unmarshal(in, &req)
			for i := 1; i <= req.N; i++ {
				id := ""
				if i%2 == 0 {
					id = "e" + string(rune('0'+i))
				}
				if err := sink.Send(id, json.RawMessage(`{"i":`+string(rune('0'+i))+`}`)); err != nil {
					return err
				}
			}
			return runtime.NewError(runtime.Conflict, "done early")
		}})
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/trpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.WriteMessage(websocket.TextMessage, []byte(`{"id":1,"method":"subscription","params":{"path":"count","input":{"N":2}}}`))
	want := []string{
		`{"id":1,"result":{"type":"started"}}`,
		`{"id":1,"result":{"type":"data","data":{"i":1}}}`,
		`{"id":1,"result":{"type":"data","id":"e2","data":{"id":"e2","data":{"i":2}}}}`,
		`{"id":1,"error":{"message":"done early","code":-32009,"data":{"code":"CONFLICT","httpStatus":409,"path":"count"}}}`,
	}
	for _, w := range want {
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		sameJSON(t, string(msg), w)
	}
}

// readFrames subscribes over WS with msg and checks the frames that come back.
func readFrames(t *testing.T, srv *httptest.Server, msg string, want []string) {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/trpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.WriteMessage(websocket.TextMessage, []byte(msg))
	for _, w := range want {
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, got, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for %s: %v", w, err)
		}
		sameJSON(t, string(got), w)
	}
}

// TestResume subscribes with lastEventId "e1" to a stream holding e1, e2 and e3. The handler
// sends e3 and e4 live. The client should get e2 and e3 from the store, then e4, with e3 once.
func TestResume(t *testing.T) {
	store := gohttp.NewMemoryEventStore(10)
	for _, ev := range [][2]string{{"e1", "a"}, {"e2", "b"}, {"e3", "c"}} {
		if err := StoreEvent(store, "s1", ev[0], wrapperspb.String(ev[1])); err != nil {
			t.Fatal(err)
		}
	}
	var lastSeen string
	proc := runtime.Procedure{Path: "events", Type: runtime.Subscription,
		StreamID: func(in json.RawMessage) string {
			var req struct{ Stream string }
			json.Unmarshal(in, &req)
			return req.Stream
		},
		Subscribe: func(ctx context.Context, in json.RawMessage, sink runtime.Sink) error {
			lastSeen = sink.LastEventID()
			if err := sink.Send("e3", json.RawMessage(`"c"`)); err != nil {
				return err
			}
			if err := sink.Live(); err != nil {
				return err
			}
			return sink.Send("e4", json.RawMessage(`"d"`))
		}}
	sub := `{"id":1,"method":"subscription","params":{"path":"events","input":{"Stream":"s1"},"lastEventId":"e1"}}`
	tracked := func(id, data string) string {
		return `{"id":1,"result":{"type":"data","id":"` + id + `","data":{"id":"` + id + `","data":` + data + `}}}`
	}

	readFrames(t, serveWith(t, []Option{WithEventStore(store)}, proc), sub, []string{
		`{"id":1,"result":{"type":"started"}}`,
		tracked("e2", `"b"`),
		tracked("e3", `"c"`),
		tracked("e4", `"d"`),
		`{"id":1,"result":{"type":"stopped"}}`,
	})
	if lastSeen != "e1" {
		t.Errorf("LastEventID = %q, want e1", lastSeen)
	}

	// Without a store the same subscription sends only its live events.
	readFrames(t, serve(t, proc), sub, []string{
		`{"id":1,"result":{"type":"started"}}`,
		tracked("e3", `"c"`),
		tracked("e4", `"d"`),
		`{"id":1,"result":{"type":"stopped"}}`,
	})
}
