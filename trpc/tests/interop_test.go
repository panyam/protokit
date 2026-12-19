package tests

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/panyam/servicekit/trpc"
)

// TestInterop runs interop/client.test.mjs, the real @trpc/client at the versions pinned in
// interop/package.json, against the generated SessionService. CI sets TRPC_INTEROP=1 after
// `pnpm install`, which makes a missing install fail instead of skipping.
func TestInterop(t *testing.T) {
	dir := "interop"
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "@trpc", "client")); err != nil {
		if os.Getenv("TRPC_INTEROP") == "1" {
			t.Fatalf("TRPC_INTEROP=1 but %s has no node_modules: run pnpm install --frozen-lockfile there", dir)
		}
		t.Skip("interop suite not installed: run pnpm install in trpc/tests/interop, or set TRPC_INTEROP=1 to require it")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is not on PATH")
	}

	h := newHub()
	mux := http.NewServeMux()
	// wsLink dials the mount itself, with no trailing slash, so each mount takes both patterns.
	for mount, r := range map[string]*trpc.Router{
		"/trpc": newRouter(t, h),
		"/sj":   newRouter(t, h, trpc.WithTransformer(trpc.SuperJSON)),
	} {
		h := r.Handler(mount)
		mux.Handle(mount, h)
		mux.Handle(mount+"/", h)
	}

	// The resume test publishes Follow's events and drops the client's WebSocket through these.
	// With wait, publish first waits for the session to have a listener, since a first subscribe
	// replays nothing.
	var mu sync.Mutex
	var sockets []net.Conn
	mux.HandleFunc("POST /control/publish", func(w http.ResponseWriter, r *http.Request) {
		session := r.URL.Query().Get("session")
		if r.URL.Query().Has("wait") {
			h.waitListener(session)
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		var ids []string
		for range n {
			id, err := h.publish(session)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			ids = append(ids, id)
		}
		json.NewEncoder(w).Encode(ids)
	})
	mux.HandleFunc("POST /control/drop", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range sockets {
			c.Close()
		}
		sockets = nil
	})
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.ConnState = func(c net.Conn, state http.ConnState) {
		if state == http.StateHijacked {
			mu.Lock()
			defer mu.Unlock()
			sockets = append(sockets, c)
		}
	}
	srv.Start()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--test", "--test-reporter=spec", "client.test.mjs")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TRPC_URL="+srv.URL)
	out, err := cmd.CombinedOutput()
	t.Logf("node --test:\n%s", out)
	if err != nil {
		t.Fatalf("interop suite failed: %v", err)
	}
}
