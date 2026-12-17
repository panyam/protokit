package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/runtime"
	edgev1 "github.com/panyam/protokit/mcp/tests/gen/go/edgecases/v1"
	exprpb "google.golang.org/genproto/googleapis/api/expr/v1alpha1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/anypb"
)

// TestToolArgumentsRoundTrip fills each edgecases request with random values, sends it as
// the runtime's protojson, and checks the implementation gets an equal message (#47).
func TestToolArgumentsRoundTrip(t *testing.T) {
	tools, impl := edgeTools(t)
	requests := map[string]func() proto.Message{
		"edge_scalars":     func() proto.Message { return &edgev1.ScalarsRequest{} },
		"edge_collections": func() proto.Message { return &edgev1.CollectionsRequest{} },
		"edge_well_known":  func() proto.Message { return &edgev1.WellKnownRequest{} },
		"edge_nested":      func() proto.Message { return &edgev1.Level1{} },
		"edge_evaluate":    func() proto.Message { return &exprpb.Expr{} },
		"edge_hostile":     func() proto.Message { return &edgev1.HostileRequest{} },
	}
	require.Equal(t, len(tools), len(requests), "one request per edgecases tool")
	const iterations = 200
	for name, newMsg := range requests {
		t.Run(name, func(t *testing.T) {
			for seed := uint64(0); seed < iterations; seed++ {
				want := newMsg()
				filler{rand.New(rand.NewPCG(seed, 47))}.fill(want.ProtoReflect(), 0)
				text, err := runtime.ProtoTextResult(want)
				require.NoError(t, err)
				require.False(t, text.IsError, "seed", seed, text.Content[0].Text)
				args := text.Content[0].Text

				impl.got = nil
				res, err := tools[name].Handler(context.Background(), json.RawMessage(args))
				require.NoError(t, err)
				if res.IsError {
					t.Fatalf("seed %d: tool rejected its own protojson: %s\nargs: %s", seed, res.Content[0].Text, args)
				}
				if !proto.Equal(want, impl.got) {
					t.Fatalf("seed %d: implementation got a different message\nsent: %v\ngot:  %v", seed, want, impl.got)
				}
			}
		})
	}
}

// filler sets random values on a message. Well-known types stay in the ranges their JSON forms
// can hold, since a value outside them can't be sent at all.
type filler struct{ r *rand.Rand }

// maxDepth bounds recursion through messages such as Expr and Level5.back.
const maxDepth = 4

func (f filler) fill(m protoreflect.Message, depth int) {
	if f.wellKnown(m, depth) {
		return
	}
	fields := m.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if oneof := fd.ContainingOneof(); oneof != nil && !oneof.IsSynthetic() {
			continue
		}
		if fd.Message() != nil && depth >= maxDepth {
			continue
		}
		if f.r.IntN(3) == 0 {
			continue
		}
		f.set(m, fd, depth)
	}
	oneofs := m.Descriptor().Oneofs()
	for i := 0; i < oneofs.Len(); i++ {
		oneof := oneofs.Get(i)
		if oneof.IsSynthetic() || f.r.IntN(3) == 0 {
			continue
		}
		fd := oneof.Fields().Get(f.r.IntN(oneof.Fields().Len()))
		if fd.Message() != nil && depth >= maxDepth {
			continue
		}
		f.set(m, fd, depth)
	}
}

func (f filler) set(m protoreflect.Message, fd protoreflect.FieldDescriptor, depth int) {
	switch {
	case fd.IsMap():
		mp := m.Mutable(fd).Map()
		for n := f.r.IntN(4); n > 0; n-- {
			key := f.scalar(fd.MapKey()).MapKey()
			if fd.MapValue().Message() != nil {
				v := mp.NewValue()
				f.fill(v.Message(), depth+1)
				mp.Set(key, v)
			} else {
				mp.Set(key, f.scalar(fd.MapValue()))
			}
		}
	case fd.IsList():
		list := m.Mutable(fd).List()
		for n := f.r.IntN(4); n > 0; n-- {
			if fd.Message() != nil {
				v := list.NewElement()
				f.fill(v.Message(), depth+1)
				list.Append(v)
			} else {
				list.Append(f.scalar(fd))
			}
		}
	case fd.Message() != nil:
		f.fill(m.Mutable(fd).Message(), depth+1)
	default:
		m.Set(fd, f.scalar(fd))
	}
}

func (f filler) scalar(fd protoreflect.FieldDescriptor) protoreflect.Value {
	r := f.r
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return protoreflect.ValueOfBool(r.IntN(2) == 1)
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return protoreflect.ValueOfInt32(int32(r.Uint32()))
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return protoreflect.ValueOfInt64(int64(r.Uint64()))
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return protoreflect.ValueOfUint32(r.Uint32())
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return protoreflect.ValueOfUint64(r.Uint64())
	case protoreflect.FloatKind:
		return protoreflect.ValueOfFloat32(float32(f.float()))
	case protoreflect.DoubleKind:
		return protoreflect.ValueOfFloat64(f.float())
	case protoreflect.StringKind:
		return protoreflect.ValueOfString(f.text())
	case protoreflect.BytesKind:
		b := make([]byte, r.IntN(12))
		for i := range b {
			b[i] = byte(r.Uint32())
		}
		return protoreflect.ValueOfBytes(b)
	case protoreflect.EnumKind:
		values := fd.Enum().Values()
		return protoreflect.ValueOfEnum(values.Get(r.IntN(values.Len())).Number())
	}
	panic(fmt.Sprintf("no scalar for %s", fd.FullName()))
}

// float returns special values often, since they take a string form in protojson.
func (f filler) float() float64 {
	switch f.r.IntN(8) {
	case 0:
		return math.NaN()
	case 1:
		return math.Inf(1)
	case 2:
		return math.Inf(-1)
	case 3:
		return 0
	}
	return math.Float64frombits(f.r.Uint64()&^(0x7ff<<52) | uint64(f.r.IntN(0x7ff))<<52)
}

// textRunes mixes JSON-escaped characters, quotes, backticks and multibyte runes.
var textRunes = []rune("aZ09 _.-\"\\`'/\n\t\x00\x1f\u00e9\u65e5\U0001F680\u2028\ufffd")

func (f filler) text() string {
	var b strings.Builder
	for n := f.r.IntN(10); n > 0; n-- {
		b.WriteRune(textRunes[f.r.IntN(len(textRunes))])
	}
	return b.String()
}

// wellKnown fills a well-known type within its JSON form's range and reports whether m is one.
func (f filler) wellKnown(m protoreflect.Message, depth int) bool {
	r := f.r
	fields := m.Descriptor().Fields()
	set := func(name string, v protoreflect.Value) { m.Set(fields.ByName(protoreflect.Name(name)), v) }
	switch m.Descriptor().FullName() {
	case "google.protobuf.Timestamp":
		// 0001-01-01 to 9999-12-31, RFC 3339's range.
		set("seconds", protoreflect.ValueOfInt64(-62135596800+r.Int64N(253402300799+62135596800)))
		set("nanos", protoreflect.ValueOfInt32(r.Int32N(1e9)))
	case "google.protobuf.Duration":
		secs := r.Int64N(315576000000)
		nanos := r.Int32N(1e9)
		if r.IntN(2) == 0 {
			secs, nanos = -secs, -nanos
		}
		set("seconds", protoreflect.ValueOfInt64(secs))
		set("nanos", protoreflect.ValueOfInt32(nanos))
	case "google.protobuf.FieldMask":
		// JSON writes paths in lowerCamelCase, so each segment is lower case with single
		// underscores, each before a letter.
		list := m.Mutable(fields.ByName("paths")).List()
		for n := r.IntN(3); n > 0; n-- {
			var segs []string
			for s := 1 + r.IntN(3); s > 0; s-- {
				segs = append(segs, []string{"a", "bc", "user_id", "x_y_z"}[r.IntN(4)])
			}
			list.Append(protoreflect.ValueOfString(strings.Join(segs, ".")))
		}
	case "google.protobuf.Any":
		leaf := &edgev1.Leaf{Name: f.text(), Count: int64(r.Uint64())}
		a, err := anypb.New(leaf)
		if err != nil {
			panic(err)
		}
		proto.Merge(m.Interface(), a)
	case "google.protobuf.Value":
		f.value(m, depth)
	case "google.protobuf.Struct":
		fields := m.Mutable(fields.ByName("fields")).Map()
		for n := r.IntN(3); n > 0; n-- {
			v := fields.NewValue()
			f.value(v.Message(), depth+1)
			fields.Set(protoreflect.ValueOfString(f.text()).MapKey(), v)
		}
	case "google.protobuf.ListValue":
		list := m.Mutable(fields.ByName("values")).List()
		for n := r.IntN(3); n > 0; n-- {
			v := list.NewElement()
			f.value(v.Message(), depth+1)
			list.Append(v)
		}
	default:
		return false
	}
	return true
}

// value fills a google.protobuf.Value. JSON numbers are finite, so NaN and infinities stay out.
func (f filler) value(m protoreflect.Message, depth int) {
	fields := m.Descriptor().Fields()
	kinds := 4
	if depth < maxDepth {
		kinds = 6
	}
	switch f.r.IntN(kinds) {
	case 0:
		m.Set(fields.ByName("null_value"), protoreflect.ValueOfEnum(0))
	case 1:
		n := f.float()
		if math.IsNaN(n) || math.IsInf(n, 0) {
			n = 1.5
		}
		m.Set(fields.ByName("number_value"), protoreflect.ValueOfFloat64(n))
	case 2:
		m.Set(fields.ByName("string_value"), protoreflect.ValueOfString(f.text()))
	case 3:
		m.Set(fields.ByName("bool_value"), protoreflect.ValueOfBool(f.r.IntN(2) == 1))
	case 4:
		f.wellKnown(m.Mutable(fields.ByName("struct_value")).Message(), depth+1)
	case 5:
		f.wellKnown(m.Mutable(fields.ByName("list_value")).Message(), depth+1)
	}
}
