package tests

import (
	"testing"

	pb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1"
	lean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/lean"
	"github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/leanpb"
	"google.golang.org/protobuf/proto"
)

// The converters must agree with the wire: converting a pb message gives the same lean value
// as decoding its bytes, and converting back gives the original.
func TestConvertersAgreeWithTheWire(t *testing.T) {
	t.Run("Pin", func(t *testing.T) {
		src := fullPin()
		got := fixturesv1leanpb.PinToLean(src)
		if !got.Equal(decodePin(t)) {
			t.Errorf("PinToLean differs from decoding the same message's bytes")
		}
		if back := fixturesv1leanpb.PinFromLean(got); !proto.Equal(back, src) {
			t.Errorf("PinFromLean(PinToLean(x)) = %v, want %v", back, src)
		}
	})
	t.Run("Scalars", func(t *testing.T) {
		src := fullScalars()
		b, _ := deterministic.Marshal(src)
		var want lean.Scalars
		if err := want.Unmarshal(b); err != nil {
			t.Fatal(err)
		}
		got := fixturesv1leanpb.ScalarsToLean(src)
		if !got.Equal(&want) {
			t.Errorf("ScalarsToLean differs from decoding the same message's bytes")
		}
		if back := fixturesv1leanpb.ScalarsFromLean(got); !proto.Equal(back, src) {
			t.Errorf("ScalarsFromLean(ScalarsToLean(x)) = %v, want %v", back, src)
		}
	})
}

func TestConvertersCopy(t *testing.T) {
	src := fullPin()
	l := fixturesv1leanpb.PinToLean(src)
	l.Data[0] = 'R'
	l.Shapes[0].Points[1].X = 99
	l.PinNames["1"] = "GND"
	if string(src.Data) != "raw" || src.Shapes[0].Points[1].X != 3 || src.PinNames["1"] != "VCC" {
		t.Error("changing ToLean's result changed the source")
	}
	back := fixturesv1leanpb.PinFromLean(l)
	back.Route.Points[0].X = 77
	if l.Route.Points[0].X == 77 {
		t.Error("changing FromLean's result changed the source")
	}
}

func TestConvertersNilAndEmpty(t *testing.T) {
	if fixturesv1leanpb.PinToLean(nil) != nil || fixturesv1leanpb.PinFromLean(nil) != nil {
		t.Error("nil should convert to nil")
	}
	back := fixturesv1leanpb.PinFromLean(&lean.Pin{PortRef: "p"})
	if back.Loc != nil || back.Route != nil {
		t.Errorf("an empty value field should stay unset, as on the wire: %v", back)
	}
	l := fixturesv1leanpb.PinToLean(&pb.Pin{Wires: []*pb.Polyline{nil, {}}, Named: map[string]*pb.Point{"n": nil}})
	if len(l.Wires) != 2 || l.Named["n"] != (lean.Point{}) {
		t.Errorf("nil pb elements should become zero lean values: %+v", l)
	}
}
