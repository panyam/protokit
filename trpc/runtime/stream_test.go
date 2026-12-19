package runtime

import (
	"context"
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

type sent struct{ id, data string }

type fakeSink struct {
	last  string
	sent  []sent
	lives int
}

func (f *fakeSink) Send(id string, ev json.RawMessage) error {
	f.sent = append(f.sent, sent{id, string(ev)})
	return nil
}

func (f *fakeSink) LastEventID() string { return f.last }

func (f *fakeSink) Live() error { f.lives++; return nil }

func TestStreamSends(t *testing.T) {
	sink := &fakeSink{last: "e3"}
	s := NewStream[wrapperspb.StringValue](context.Background(), sink)

	if got := s.LastEventID(); got != "e3" {
		t.Errorf("LastEventID = %q", got)
	}
	if err := s.Live(); err != nil || sink.lives != 1 {
		t.Errorf("Live = %v, sink saw %d calls", err, sink.lives)
	}
	if err := s.SendTracked("e4", wrapperspb.String("a")); err != nil {
		t.Fatal(err)
	}
	if err := s.Send(wrapperspb.String("b")); err != nil {
		t.Fatal(err)
	}
	want := []sent{{"e4", `"a"`}, {"", `"b"`}}
	if len(sink.sent) != len(want) || sink.sent[0] != want[0] || sink.sent[1] != want[1] {
		t.Errorf("sent %v, want %v", sink.sent, want)
	}

	if err := s.SendTracked("", wrapperspb.String("c")); err == nil {
		t.Error("SendTracked with no id succeeded")
	}
	if len(sink.sent) != 2 {
		t.Errorf("an event with no id reached the sink: %v", sink.sent)
	}
}
