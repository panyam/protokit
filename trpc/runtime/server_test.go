package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type recorder struct{ paths []string }

func (r *recorder) AddProcedure(p Procedure) error {
	for _, have := range r.paths {
		if have == p.Path {
			return errors.New("duplicate path")
		}
	}
	r.paths = append(r.paths, p.Path)
	return nil
}

func unary(context.Context, json.RawMessage) (json.RawMessage, error) { return nil, nil }

func sub(context.Context, json.RawMessage, Sink) error { return nil }

func streamID(json.RawMessage) string { return "" }

func TestAddProcedures(t *testing.T) {
	r := &recorder{}
	err := AddProcedures(r,
		Procedure{Path: "a", Type: Query, Handler: unary},
		Procedure{Path: "b", Type: Mutation, Handler: unary},
		Procedure{Path: "c", Type: Subscription, Subscribe: sub, StreamID: streamID},
	)
	if err != nil || strings.Join(r.paths, ",") != "a,b,c" {
		t.Fatalf("AddProcedures = %v, paths %v", err, r.paths)
	}

	err = AddProcedures(r, Procedure{Path: "a", Type: Query, Handler: unary})
	if err == nil || !strings.Contains(err.Error(), `"a": duplicate path`) {
		t.Fatalf("duplicate path: %v", err)
	}
}

func TestAddProceduresChecksHandlers(t *testing.T) {
	for name, p := range map[string]Procedure{
		"query without handler":     {Path: "q", Type: Query},
		"query with subscribe":      {Path: "q", Type: Query, Handler: unary, Subscribe: sub},
		"query with stream id":      {Path: "q", Type: Query, Handler: unary, StreamID: streamID},
		"subscription with handler": {Path: "s", Type: Subscription, Handler: unary},
		"subscription with neither": {Path: "s", Type: Subscription},
		"unknown type":              {Path: "x", Type: "stream", Handler: unary},
	} {
		r := &recorder{}
		if err := AddProcedures(r, p); err == nil || len(r.paths) != 0 {
			t.Errorf("%s: err %v, added %v", name, err, r.paths)
		}
	}
}
