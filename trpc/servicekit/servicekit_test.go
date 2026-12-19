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
	"github.com/panyam/servicekit/trpc"
)

func serve(t *testing.T, procs ...runtime.Procedure) *httptest.Server {
	t.Helper()
	r := trpc.NewRouter()
	if err := runtime.AddProcedures(New(r), procs...); err != nil {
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
