package tests

import (
	"math"
	"testing"

	pb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1"
	lean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/lean"
	"google.golang.org/protobuf/proto"
)

func decodePin(t *testing.T) *lean.Pin {
	t.Helper()
	b, _ := deterministic.Marshal(fullPin())
	var p lean.Pin
	if err := p.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	return &p
}

func TestCloneIsDeep(t *testing.T) {
	orig := decodePin(t)
	c := orig.Clone()
	if !c.Equal(orig) {
		t.Fatal("a clone should equal its original")
	}
	mutations := map[string]func(*lean.Pin){
		"a value field":                 func(p *lean.Pin) { p.Loc.X++ },
		"a nullable pointer":            func(p *lean.Pin) { p.LabelOrigin.Y++ },
		"an optional scalar":            func(p *lean.Pin) { *p.HeightMm = 9 },
		"a pointer message":             func(p *lean.Pin) { p.Prov.SourceFile = "other" },
		"a repeated pointer message":    func(p *lean.Pin) { p.History[0].SourceFile = "other" },
		"a map of value messages":       func(p *lean.Pin) { p.Named["far"] = lean.Point{} },
		"a map of scalars":              func(p *lean.Pin) { p.PinNames["1"] = "GND" },
		"bytes":                         func(p *lean.Pin) { p.Data[0] = 'R' },
		"a repeated enum":               func(p *lean.Pin) { p.Kinds[0] = 0 },
		"value messages inside a list":  func(p *lean.Pin) { p.Shapes[0].Points[1].X = 99 },
		"a value message's value field": func(p *lean.Pin) { p.Shapes[0].Bbox.Max.Y = 99 },
		"a map of pointer messages":     func(p *lean.Pin) { p.ById[-1].SourceId = "x" },
		"a cross-package message":       func(p *lean.Pin) { p.Tag.Name = "x" },
		"a slice inside a value field":  func(p *lean.Pin) { p.Route.Points[0].X = 99 },
		"a slice inside listed values":  func(p *lean.Pin) { p.Wires[0].Points[0].Y = 99 },
		"a slice inside a map value":    func(p *lean.Pin) { p.NamedWires["w"].Points[0].X = 99 },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			orig := decodePin(t)
			c := orig.Clone()
			mutate(c)
			if !orig.Equal(decodePin(t)) {
				t.Errorf("changing the clone's %s changed the original", name)
			}
			if c.Equal(orig) {
				t.Errorf("Equal missed a change to %s", name)
			}
		})
	}
}

func TestEqualMatchesTheWire(t *testing.T) {
	a := decodePin(t)
	b := decodePin(t)
	if !a.Equal(b) {
		t.Error("two decodes of the same bytes should be equal")
	}
	var nilPin *lean.Pin
	if !nilPin.Equal(nil) || nilPin.Equal(&lean.Pin{}) || (&lean.Pin{}).Equal(nil) {
		t.Error("two nils are equal, and nil differs from an empty Pin")
	}
	if nilPin.Clone() != nil {
		t.Error("Clone of nil should be nil")
	}
	empty := &lean.Pin{}
	withEmpty := &lean.Pin{Data: []byte{}}
	if !empty.Equal(withEmpty) {
		t.Error("nil and empty bytes encode the same, so they should be equal")
	}
}

func TestCloneAndEqualKeepUnknownFields(t *testing.T) {
	b1, _ := deterministic.Marshal(&pb.RecordV2{X: 1, Extra: "a"})
	b2, _ := deterministic.Marshal(&pb.RecordV2{X: 1, Extra: "b"})
	var k1, k2 lean.KeptV1
	k1.Unmarshal(b1)
	k2.Unmarshal(b2)
	if k1.Equal(&k2) {
		t.Error("KeptV1 values with different unknown fields should differ")
	}
	c := k1.Clone()
	if !c.Equal(&k1) {
		t.Error("a clone keeps the unknown fields")
	}
	out, _ := c.Marshal()
	var back pb.RecordV2
	if err := protoUnmarshal(out, &back); err != nil || back.Extra != "a" {
		t.Errorf("clone lost its unknown fields: %v, %v", &back, err)
	}
}

func TestEqualTreatsNaNLikeProtoEqual(t *testing.T) {
	nan := math.NaN()
	a := &lean.Scalars{FDouble: nan, RFloat: []float32{float32(nan)}, MUint64: map[uint64]float64{1: nan}}
	b := &lean.Scalars{FDouble: nan, RFloat: []float32{float32(nan)}, MUint64: map[uint64]float64{1: nan}}
	if !a.Equal(b) {
		t.Error("a NaN should equal a NaN, as in proto.Equal")
	}
	pa, pb2 := &pb.Scalars{FDouble: nan}, &pb.Scalars{FDouble: nan}
	if !proto.Equal(pa, pb2) {
		t.Fatal("proto.Equal treats NaN as equal; the test's premise is wrong")
	}
	b.FDouble = 1
	if a.Equal(b) {
		t.Error("NaN shouldn't equal 1")
	}
}
