package tests

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/panyam/protokit/trpc/runtime"
	sessionv1 "github.com/panyam/protokit/trpc/tests/gen/go/session/v1"
)

func marshal(t *testing.T, m proto.Message) string {
	t.Helper()
	data, err := runtime.Marshal(m)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !json.Valid(data) {
		t.Fatalf("Marshal wrote invalid JSON: %s", data)
	}
	return string(data)
}

// roundTrip checks that m encodes as want, and that want decodes back to m.
func roundTrip[T any, PT interface {
	*T
	proto.Message
}](t *testing.T, m PT, want string) {
	t.Helper()
	if got := marshal(t, m); got != want {
		t.Fatalf("Marshal\n got %s\nwant %s", got, want)
	}
	back := PT(new(T))
	if err := runtime.Unmarshal([]byte(want), back); err != nil {
		t.Fatalf("Unmarshal(%s): %v", want, err)
	}
	if !proto.Equal(m, back) {
		t.Fatalf("round trip of %s\n got %v\nwant %v", want, back, m)
	}
}

// TestFlattenIssueExample is the example from panyam/protokit#63.
func TestFlattenIssueExample(t *testing.T) {
	ev := &sessionv1.Event{
		SessionId: "s1",
		Body:      &sessionv1.Event_ProcessingBegin{ProcessingBegin: &sessionv1.ProcessingBegin{MessageId: "m1"}},
	}
	roundTrip(t, ev, `{"sessionId":"s1","kind":"processing-begin","messageId":"m1"}`)

	pj, _ := protojson.Marshal(ev)
	if strings.Contains(string(pj), `"kind"`) {
		t.Fatalf("protojson flattened the oneof itself: %s", pj)
	}
}

func TestFlattenEveryVariant(t *testing.T) {
	cases := map[string]struct {
		ev   *sessionv1.Event
		want string
	}{
		"unset": {
			&sessionv1.Event{SessionId: "s1"},
			`{"sessionId":"s1"}`,
		},
		"message, no inner part": {
			&sessionv1.Event{SessionId: "s1", Body: &sessionv1.Event_Message{Message: &sessionv1.MessageDelta{MessageId: "m1", Text: "hi"}}},
			`{"sessionId":"s1","kind":"message","messageId":"m1","text":"hi"}`,
		},
		"message, text part": {
			&sessionv1.Event{SessionId: "s1", Body: &sessionv1.Event_Message{Message: &sessionv1.MessageDelta{
				MessageId: "m1", Part: &sessionv1.MessageDelta_TextPart{TextPart: &sessionv1.TextPart{Content: "c"}},
			}}},
			`{"sessionId":"s1","kind":"message","messageId":"m1","text":"","partType":"text","content":"c"}`,
		},
		"message, tool part": {
			&sessionv1.Event{SessionId: "s1", Body: &sessionv1.Event_Message{Message: &sessionv1.MessageDelta{
				MessageId: "m1", Part: &sessionv1.MessageDelta_ToolPart{ToolPart: &sessionv1.ToolPart{
					ToolName: "search", Args: mustStruct(t, map[string]any{"q": "go"}),
				}},
			}}},
			`{"sessionId":"s1","kind":"message","messageId":"m1","text":"","partType":"tool","toolName":"search","args":{"q":"go"}}`,
		},
		"empty variant, named by json_name": {
			&sessionv1.Event{SessionId: "s1", Body: &sessionv1.Event_Done{Done: &sessionv1.Done{}}},
			`{"sessionId":"s1","kind":"done"}`,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) { roundTrip(t, c.ev, c.want) })
	}
}

func TestFlattenDecodeErrors(t *testing.T) {
	cases := map[string]string{
		`{"kind":"nope"}`: `kind: unknown variant "nope", want one of "done", "message", "processing-begin"`,
		`{"kind":5}`:      `kind: want a string, got 5`,
	}
	for in, want := range cases {
		err := runtime.Unmarshal([]byte(in), &sessionv1.Event{})
		var te *runtime.Error
		if !errors.As(err, &te) || te.Code != runtime.BadRequest || !strings.Contains(te.Message, want) {
			t.Errorf("Unmarshal(%s) = %v, want BAD_REQUEST with %q", in, err, want)
		}
	}
}

func mustStruct(t *testing.T, v map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestZeroSession checks the rules for absent and zero values: fields without presence go out
// at zero, and optional and message fields that aren't set stay out.
func TestZeroSession(t *testing.T) {
	roundTrip(t, &sessionv1.Session{},
		`{"id":"","llm-name":"","createdMs":0,"turns":0,"status":"STATUS_UNSPECIFIED","tags":[],"counts":{},"blob":"","score":0,"archived":false,"size":0,"ratio":0,"viewers":[]}`)
}

func TestFullSession(t *testing.T) {
	title := "t"
	age := int32(0)
	s := &sessionv1.Session{
		Id:        "s1",
		LlmName:   "gpt",
		Title:     &title,
		CreatedMs: runtime.MaxSafeInteger,
		Metadata:  mustStruct(t, map[string]any{"a": []any{1.0, "x", nil, true}}),
		Turns:     -3,
		Status:    sessionv1.Status_STATUS_ARCHIVED,
		Tags:      []string{"a", "<b>"},
		Counts:    map[string]int64{"z": 1, "a": -2},
		UpdatedAt: timestamppb.New(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)),
		Blob:      []byte{0xff, 0x00},
		Score:     1.5,
		Archived:  true,
		Extra:     structpb.NewNullValue(),
		Quota:     wrapperspb.Int64(42),
		Ttl:       durationpb.New(90 * time.Second),
		Size:      7,
		Ratio:     0.25,
		Owner:     &sessionv1.Owner{Name: "o", Age: &age},
		Viewers:   []*sessionv1.Owner{{Name: "v"}},
		Source:    &sessionv1.Session_Url{Url: "http://x"},
	}
	roundTrip(t, s, `{"id":"s1","llm-name":"gpt","title":"t","createdMs":9007199254740991,`+
		`"metadata":{"a":[1,"x",null,true]},"turns":-3,"status":"STATUS_ARCHIVED","tags":["a","<b>"],`+
		`"counts":{"a":-2,"z":1},"updatedAt":"2026-01-02T03:04:05Z","blob":"/wA=","score":1.5,"archived":true,`+
		`"extra":null,"quota":42,"ttl":"90s","size":7,"ratio":0.25,"owner":{"name":"o","age":0},`+
		`"viewers":[{"name":"v"}],"url":"http://x"}`)
}

// TestInt64PastSafe checks that a 64-bit value a JavaScript number would round fails to encode,
// naming its field.
func TestInt64PastSafe(t *testing.T) {
	cases := map[string]proto.Message{
		"createdMs":     &sessionv1.Session{CreatedMs: runtime.MaxSafeInteger + 1},
		"createdMs ":    &sessionv1.Session{CreatedMs: -runtime.MaxSafeInteger - 1},
		"size":          &sessionv1.Session{Size: math.MaxUint64},
		"quota":         &sessionv1.Session{Quota: wrapperspb.Int64(math.MaxInt64)},
		"counts[\"k\"]": &sessionv1.Session{Counts: map[string]int64{"k": 1 << 60}},
	}
	for field, m := range cases {
		_, err := runtime.Marshal(m)
		if err == nil || !strings.HasPrefix(err.Error(), strings.TrimSpace(field)+": ") {
			t.Errorf("Marshal with %s past 2^53: %v", field, err)
		}
	}
}

// TestDecodeLenient checks the inputs Unmarshal accepts beyond what Marshal writes: protojson's
// forms, and fields the message doesn't have.
func TestDecodeLenient(t *testing.T) {
	in := `{"llm_name":"a","created_ms":"12","turns":"3","size":"8","score":"NaN","status":2,` +
		`"blob":"_wA","unknown":{"x":1},"title":null,"owner":null,"counts":{"k":"9"},"ratio":1e0}`
	var s sessionv1.Session
	if err := runtime.Unmarshal([]byte(in), &s); err != nil {
		t.Fatal(err)
	}
	if s.LlmName != "a" || s.CreatedMs != 12 || s.Turns != 3 || s.Size != 8 || !math.IsNaN(s.Score) ||
		s.Status != sessionv1.Status_STATUS_ARCHIVED || string(s.Blob) != "\xff\x00" || s.Title != nil ||
		s.Owner != nil || s.Counts["k"] != 9 || s.Ratio != 1 {
		t.Fatalf("Unmarshal(%s) = %v", in, &s)
	}

	for _, empty := range []string{``, ` `, `null`} {
		s := &sessionv1.Session{Id: "old"}
		if err := runtime.Unmarshal([]byte(empty), s); err != nil || s.Id != "" {
			t.Errorf("Unmarshal(%q) = %v, left %v", empty, err, s)
		}
	}
}

func TestDecodeErrors(t *testing.T) {
	cases := map[string]string{
		`[]`:                          `input: want an object, got []`,
		`{"turns":"x"}`:               `turns: want a 32-bit integer, got "x"`,
		`{"turns":1.5}`:               `turns: want a 32-bit integer, got 1.5`,
		`{"turns":4294967296}`:        `turns: want a 32-bit integer`,
		`{"size":-1}`:                 `size: want an unsigned 64-bit integer, got -1`,
		`{"status":"NOPE"}`:           `status: want a value of session.v1.Status, got "NOPE"`,
		`{"tags":"a"}`:                `tags: want an array, got "a"`,
		`{"tags":[1]}`:                `tags[0]: want a string, got 1`,
		`{"owner":{"age":"x"}}`:       `owner.age: want a 32-bit integer, got "x"`,
		`{"viewers":[{},{"name":2}]}`: `viewers[1].name: want a string, got 2`,
		`{"url":"a","upload":{}}`:     `upload: oneof source already has url set`,
		`{"updatedAt":"yesterday"}`:   `updatedAt: `,
		`{"archived":"yes"}`:          `archived: want a boolean, got "yes"`,
		`{"counts":{"k":"x"}}`:        `counts["k"]: want a 64-bit integer, got "x"`,
	}
	for in, want := range cases {
		err := runtime.Unmarshal([]byte(in), &sessionv1.Session{})
		var te *runtime.Error
		if !errors.As(err, &te) || te.Code != runtime.BadRequest || !strings.Contains(te.Message, want) {
			t.Errorf("Unmarshal(%s) = %v, want BAD_REQUEST with %q", in, err, want)
		}
	}
	err := runtime.Unmarshal([]byte(`{"kind":"message","messageId":5}`), &sessionv1.Event{})
	if err == nil || !strings.Contains(err.Error(), `message.messageId: want a string, got 5`) {
		t.Errorf("flattened member field error = %v", err)
	}
}

// TestStringEscapes checks that strings stay valid JSON and keep <, > and & as they are.
func TestStringEscapes(t *testing.T) {
	roundTrip(t, &sessionv1.Owner{Name: "a\"b\\c\nd\x01<&>é"}, `{"name":"a\"b\\c\nd\u0001<&>é"}`)
	if _, err := runtime.Marshal(&sessionv1.Owner{Name: "\xff"}); err == nil || !strings.Contains(err.Error(), "name: invalid UTF-8") {
		t.Fatalf("Marshal of invalid UTF-8: %v", err)
	}
}
