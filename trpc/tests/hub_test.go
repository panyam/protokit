package tests

import (
	"fmt"
	"sync"

	gohttp "github.com/panyam/servicekit/http"

	"github.com/panyam/protokit/trpc/runtime"
	"github.com/panyam/protokit/trpc/servicekit"
	sessionv1 "github.com/panyam/protokit/trpc/tests/gen/go/session/v1"
)

// tracked is one published event and its id.
type tracked struct {
	id string
	ev *sessionv1.Event
}

// hub publishes Follow's events. It stores each one before it sends it to the live listeners, as
// a resumable publisher must.
type hub struct {
	store *gohttp.MemoryEventStore

	mu        sync.Mutex
	seq       map[string]int
	listeners map[string]map[chan tracked]bool
	joined    *sync.Cond
}

func newHub() *hub {
	h := &hub{
		store:     gohttp.NewMemoryEventStore(100),
		seq:       map[string]int{},
		listeners: map[string]map[chan tracked]bool{},
	}
	h.joined = sync.NewCond(&h.mu)
	return h
}

// listen returns a channel of sessionID's events, and a func that stops them.
func (h *hub) listen(sessionID string) (<-chan tracked, func()) {
	ch := make(chan tracked, 16)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.listeners[sessionID] == nil {
		h.listeners[sessionID] = map[chan tracked]bool{}
	}
	h.listeners[sessionID][ch] = true
	h.joined.Broadcast()
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.listeners[sessionID], ch)
	}
}

// waitListener blocks until sessionID has a listener, so an event published to a first
// subscribe isn't lost.
func (h *hub) waitListener(sessionID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for len(h.listeners[sessionID]) == 0 {
		h.joined.Wait()
	}
}

// publish stores sessionID's next event, then sends it to the listeners. The event's id is
// e1, e2 and so on, and its message id repeats it.
func (h *hub) publish(sessionID string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq[sessionID]++
	id := fmt.Sprint("e", h.seq[sessionID])
	ev := &sessionv1.Event{SessionId: sessionID, Body: &sessionv1.Event_ProcessingBegin{
		ProcessingBegin: &sessionv1.ProcessingBegin{MessageId: id},
	}}
	if err := servicekit.StoreEvent(h.store, sessionID, id, ev); err != nil {
		return "", err
	}
	for ch := range h.listeners[sessionID] {
		select {
		case ch <- tracked{id, ev}:
		default: // a listener that fell behind resumes from the store
		}
	}
	return id, nil
}

// Follow sends sessionID's events as the hub publishes them. It listens before it calls Live,
// so an event published in between comes from the store or the hub, and the adapter drops the
// copy.
func (s sessions) Follow(req *sessionv1.EventsRequest, stream runtime.Stream[sessionv1.Event]) error {
	events, stop := s.hub.listen(req.SessionId)
	defer stop()
	if err := stream.Live(); err != nil {
		return err
	}
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case t := <-events:
			if err := stream.SendTracked(t.id, t.ev); err != nil {
				return err
			}
		}
	}
}
