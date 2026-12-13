package tests

import (
	"bytes"
	"math"
	"testing"

	otherpb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/other/v1"
	otherlean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/other/v1/lean"
	pb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1"
	lean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/lean"
	corev1 "github.com/panyam/protokit/protos/gen/protokit/core/v1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// leanMessage is what every lean struct implements.
type leanMessage interface {
	ProtoSize() int
	Marshal() ([]byte, error)
	Unmarshal([]byte) error
}

var deterministic = proto.MarshalOptions{Deterministic: true}

// roundTrip encodes want with protobuf, decodes it into l, and re-encodes it with lean. The two
// encodings must match byte for byte, and protobuf must read lean's bytes back as want.
func roundTrip(t *testing.T, want proto.Message, l leanMessage) {
	t.Helper()
	pbBytes, err := deterministic.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Unmarshal(pbBytes); err != nil {
		t.Fatalf("lean Unmarshal: %v", err)
	}
	leanBytes, err := l.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if l.ProtoSize() != len(leanBytes) {
		t.Errorf("ProtoSize() = %d, encoding is %d bytes", l.ProtoSize(), len(leanBytes))
	}
	if !bytes.Equal(pbBytes, leanBytes) {
		t.Errorf("lean re-encoding differs from protobuf's\n pb:   %x\n lean: %x", pbBytes, leanBytes)
	}
	got := want.ProtoReflect().New().Interface()
	if err := proto.Unmarshal(leanBytes, got); err != nil {
		t.Fatalf("protobuf can't read lean's bytes: %v", err)
	}
	if !proto.Equal(got, want) {
		t.Errorf("protobuf read back %v, want %v", got, want)
	}
}

func fullScalars() *pb.Scalars {
	return &pb.Scalars{
		FDouble: -1.5, FFloat: 2.25, FInt32: -7, FInt64: math.MinInt64, FUint32: math.MaxUint32,
		FUint64: math.MaxUint64, FSint32: math.MinInt32, FSint64: -300, FFixed32: 0xdeadbeef,
		FFixed64: 1 << 60, FSfixed32: -9, FSfixed64: math.MinInt64 + 1, FBool: true,
		FString: "héllo", FBytes: []byte{0, 1, 2, 255},

		OInt32: proto.Int32(0), OString: proto.String(""), OBool: proto.Bool(false), OFloat: proto.Float32(float32(math.Copysign(0, -1))),

		RDouble: []float64{0, -1.5, math.Inf(1)}, RFloat: []float32{1, -2},
		RInt32: []int32{0, -1, math.MaxInt32, math.MinInt32}, RInt64: []int64{-1, 1 << 40},
		RUint32: []uint32{0, 300}, RUint64: []uint64{math.MaxUint64}, RSint32: []int32{-1, 1, -64},
		RSint64: []int64{math.MinInt64, math.MaxInt64}, RFixed32: []uint32{1, 2}, RFixed64: []uint64{3},
		RSfixed32: []int32{-4}, RSfixed64: []int64{-5}, RBool: []bool{true, false, true},
		RString: []string{"", "a", "bc"}, RBytes: [][]byte{{}, {9}}, RUnpacked: []int32{-1, 0, 70000},

		MInt32:  map[int32]string{-1: "neg", 0: "", 5: "five"},
		MBool:   map[bool]int64{false: -1, true: 1},
		MUint64: map[uint64]float64{0: 0, math.MaxUint64: -0.5},
		MSint64: map[int64][]byte{-2: {}, 3: {1}},
		MSelf:   map[string]*pb.Scalars{"a": {FInt32: 1}, "": {}},

		Child: &pb.Scalars{FString: "child", RInt32: []int32{1}},
		FHigh: -2,
	}
}

func TestScalarsRoundTrip(t *testing.T) {
	roundTrip(t, fullScalars(), &lean.Scalars{})
	roundTrip(t, &pb.Scalars{}, &lean.Scalars{})
}

// fullPin sets every Pin field. Its value-message fields are non-empty: lean writes nothing for an
// empty one, so protobuf would read it back as unset (see TestZeroValueFieldIsUnsetOnTheWire).
func fullPin() *pb.Pin {
	return &pb.Pin{
		PortRef:     "U1.3",
		Loc:         &pb.Point{X: -10, Y: 20},
		LabelOrigin: &pb.Point{X: 1, Y: 1},
		HeightMm:    proto.Float64(0),
		Prov:        &pb.Provenance{SourceFile: "board.edif", SourceId: "&12"},
		History:     []*pb.Provenance{{SourceFile: "a"}, {}},
		Named:       map[string]*pb.Point{"origin": {X: 1}, "far": {X: 1 << 40, Y: -1}},
		PinNames:    map[string]string{"1": "VCC", "2": ""},
		Tag:         &otherpb.Tag{Name: "power", Color: otherpb.Color_COLOR_RED},
		Tags:        []*otherpb.Tag{{Name: "x"}, {Color: otherpb.Color_COLOR_BLUE}},
		Data:        []byte("raw"),
		ShapeKind:   pb.Shape_KIND_CIRCLE,
		Kinds:       []pb.Shape_Kind{pb.Shape_KIND_POLYGON, 7},
		Color:       otherpb.Color_COLOR_BLUE,
		Shapes: []*pb.Shape{
			{Kind: pb.Shape_KIND_POLYGON, Points: []*pb.Point{{X: 0, Y: 0}, {X: 3, Y: 4}, {X: 1}}, Bbox: &pb.BBox{Min: &pb.Point{X: -1}, Max: &pb.Point{X: 3, Y: 4}}},
			{Kind: pb.Shape_KIND_CIRCLE, Radius: 5},
		},
		ById:       map[int32]*pb.Provenance{-1: {SourceId: "neg"}, 7: {}},
		Route:      &pb.Polyline{Points: []*pb.Point{{X: 1}, {X: 2}}},
		Wires:      []*pb.Polyline{{Points: []*pb.Point{{Y: 1}}}, {}},
		NamedWires: map[string]*pb.Polyline{"w": {Points: []*pb.Point{{X: 5}}}},
	}
}

func TestPinRoundTrip(t *testing.T) {
	roundTrip(t, fullPin(), &lean.Pin{})
}

func TestAFieldNamedSizeRoundTrips(t *testing.T) {
	want := &pb.Pad{At: &pb.Point{X: 1, Y: 2}, Size: &pb.Point{X: 300, Y: -40}}
	var l lean.Pad
	roundTrip(t, want, &l)
	if l.Size != (lean.Point{X: 300, Y: -40}) {
		t.Errorf("Pad.Size = %+v, want {X:300 Y:-40}", l.Size)
	}
}

func TestLeanStructShape(t *testing.T) {
	var p lean.Pin
	b, _ := deterministic.Marshal(fullPin())
	if err := p.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	if p.Loc != (lean.Point{X: -10, Y: 20}) {
		t.Errorf("Loc = %+v, want a Point value {-10 20}", p.Loc)
	}
	if p.LabelOrigin == nil || *p.LabelOrigin != (lean.Point{X: 1, Y: 1}) {
		t.Errorf("LabelOrigin = %v, want a pointer to {1 1}", p.LabelOrigin)
	}
	if p.HeightMm == nil || *p.HeightMm != 0 {
		t.Errorf("HeightMm = %v, want a pointer to 0, since it was set", p.HeightMm)
	}
	if got := p.Shapes[0].Points; len(got) != 3 || got[1] != (lean.Point{X: 3, Y: 4}) {
		t.Errorf("Shapes[0].Points = %+v, want three Point values", got)
	}
	if p.Named["far"] != (lean.Point{X: 1 << 40, Y: -1}) {
		t.Errorf("Named[far] = %+v", p.Named["far"])
	}
	if p.Tag == nil || p.Tag.Color != otherlean.Color_COLOR_RED || p.Tag.Color.String() != "COLOR_RED" {
		t.Errorf("Tag = %+v, want a cross-package Tag with COLOR_RED", p.Tag)
	}
	if p.Kinds[1] != 7 || p.Kinds[1].String() != "7" {
		t.Errorf("an enum number this build doesn't know should survive as 7, got %v", p.Kinds[1])
	}
}

func TestLeanEncodesForProtobuf(t *testing.T) {
	l := &lean.Pin{
		PortRef: "J1",
		Loc:     lean.Point{X: 2},
		Shapes:  []*lean.Shape{{Points: []lean.Point{{}, {X: 1}}}},
		Named:   map[string]lean.Point{"z": {}},
	}
	b, _ := l.Marshal()
	var got pb.Pin
	if err := proto.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.PortRef != "J1" || got.Loc.GetX() != 2 {
		t.Errorf("protobuf read %v", &got)
	}
	if n := len(got.Shapes[0].Points); n != 2 {
		t.Errorf("a repeated zero Point must still be written: got %d points, want 2", n)
	}
	if _, ok := got.Named["z"]; !ok {
		t.Error("a map entry with a zero Point value must still be written")
	}
	if got.LabelOrigin != nil {
		t.Error("a nil nullable field must stay unset")
	}
}

// A zero value-message field isn't written, so protobuf reads it back as unset. Mark a field
// nullable where unset and empty differ.
func TestZeroValueFieldIsUnsetOnTheWire(t *testing.T) {
	l := &lean.Pin{PortRef: "p"}
	b, _ := l.Marshal()
	var got pb.Pin
	if err := proto.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Loc != nil {
		t.Errorf("Loc = %v, want unset", got.Loc)
	}
}

func TestUnknownFields(t *testing.T) {
	newer := &pb.RecordV2{X: 1, Extra: "kept?", More: []int32{4, 5}}
	b, _ := deterministic.Marshal(newer)

	var kept lean.KeptV1
	if err := kept.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	kept.X = 10
	out, _ := kept.Marshal()
	var back pb.RecordV2
	if err := proto.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back.X != 10 || back.Extra != "kept?" || len(back.More) != 2 {
		t.Errorf("keep_unknown: newer fields lost, got %v", &back)
	}
	if kept.ProtoSize() != len(out) {
		t.Errorf("ProtoSize() = %d, encoding is %d bytes", kept.ProtoSize(), len(out))
	}

	var dropped lean.DroppedV1
	if err := dropped.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	dropped.X = 10
	out, _ = dropped.Marshal()
	back.Reset()
	if err := proto.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back.X != 10 || back.Extra != "" || len(back.More) != 0 {
		t.Errorf("without keep_unknown, newer fields should be dropped, got %v", &back)
	}
}

func TestUnpackedInputForPackedField(t *testing.T) {
	var b []byte
	for _, v := range []int32{-1, 2} {
		b = protowire.AppendTag(b, 33, protowire.VarintType) // r_int32, packed by default
		b = protowire.AppendVarint(b, uint64(int64(v)))
	}
	var s lean.Scalars
	if err := s.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	if len(s.RInt32) != 2 || s.RInt32[0] != -1 || s.RInt32[1] != 2 {
		t.Errorf("RInt32 = %v, want [-1 2]", s.RInt32)
	}
}

func TestMergeMatchesProtobuf(t *testing.T) {
	a, _ := deterministic.Marshal(&pb.Pin{PortRef: "a", Loc: &pb.Point{X: 1}, Prov: &pb.Provenance{SourceFile: "f"}, Kinds: []pb.Shape_Kind{1}})
	b, _ := deterministic.Marshal(&pb.Pin{Loc: &pb.Point{Y: 2}, Prov: &pb.Provenance{SourceId: "i"}, Kinds: []pb.Shape_Kind{2}})
	both := append(append([]byte(nil), a...), b...)
	want := &pb.Pin{}
	if err := proto.Unmarshal(both, want); err != nil {
		t.Fatal(err)
	}
	roundTrip(t, want, &lean.Pin{})

	var l lean.Pin
	if err := l.Unmarshal(both); err != nil {
		t.Fatal(err)
	}
	if l.Loc != (lean.Point{X: 1, Y: 2}) || l.Prov.SourceFile != "f" || l.Prov.SourceId != "i" || len(l.Kinds) != 2 {
		t.Errorf("merged Pin = %+v", l)
	}
}

func TestMalformedInput(t *testing.T) {
	for _, in := range [][]byte{
		{0x0a, 0x05, 'a'},  // port_ref, length 5, one byte
		{0x12, 0x02, 0x08}, // loc, length 2, one byte
		{0x00},             // field number 0
		{0x0e},             // reserved wire type
	} {
		var p lean.Pin
		if err := p.Unmarshal(in); err == nil {
			t.Errorf("Unmarshal(%x) = nil error, want one", in)
		}
	}
}

func FuzzUnmarshalAgreesWithProtobuf(f *testing.F) {
	full, _ := deterministic.Marshal(fullPin())
	f.Add(full)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		var l lean.Pin
		leanErr := l.Unmarshal(b)
		var p pb.Pin
		pbErr := proto.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(b, &p)
		if pbErr != nil || leanErr != nil {
			return // validity can differ: lean doesn't check UTF-8 in strings
		}
		got, _ := l.Marshal()
		want, _ := deterministic.Marshal(&p)
		var gp, wp pb.Pin
		proto.Unmarshal(got, &gp)
		proto.Unmarshal(want, &wp)
		normalizeZeroValues(&wp)
		if !proto.Equal(&gp, &wp) {
			t.Fatalf("lean and protobuf disagree on %x", b)
		}
	})
}

// valueMessages are the fixtures marked (protokit.core.v1.message).value.
var valueMessages = map[protoreflect.FullName]bool{"fixtures.v1.Point": true, "fixtures.v1.BBox": true}

// normalizeZeroValues clears singular, non-nullable value-message fields that hold an empty
// message, children before parents, since lean reads an empty value message the same as unset.
func normalizeZeroValues(m proto.Message) {
	normalize(m.ProtoReflect())
}

func normalize(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					normalize(mv.Message())
					return true
				})
			}
		case fd.IsList():
			if fd.Message() != nil {
				for i := 0; i < v.List().Len(); i++ {
					normalize(v.List().Get(i).Message())
				}
			}
		case fd.Message() != nil:
			normalize(v.Message())
			nullable := false
			if fo, ok := proto.GetExtension(fd.Options(), corev1.E_Field).(*corev1.FieldOptions); ok && fo != nil {
				nullable = fo.Nullable
			}
			if !nullable && valueMessages[fd.Message().FullName()] && proto.Size(v.Message().Interface()) == 0 {
				m.Clear(fd)
			}
		}
		return true
	})
}

func FuzzScalarsAgreesWithProtobuf(f *testing.F) {
	full, _ := deterministic.Marshal(fullScalars())
	f.Add(full)
	f.Fuzz(func(t *testing.T, b []byte) {
		var l lean.Scalars
		leanErr := l.Unmarshal(b)
		var p pb.Scalars
		pbErr := proto.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(b, &p)
		if pbErr != nil || leanErr != nil {
			return
		}
		got, _ := l.Marshal()
		want, _ := deterministic.Marshal(&p)
		if !bytes.Equal(got, want) {
			t.Fatalf("lean and protobuf encode %x differently\n pb:   %x\n lean: %x", b, want, got)
		}
	})
}

func protoUnmarshal(b []byte, m proto.Message) error { return proto.Unmarshal(b, m) }
