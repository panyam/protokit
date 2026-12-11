package tests

import (
	"bytes"
	"math"
	"testing"

	otherpb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/other/v1"
	otherlean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/other/v1/lean"
	pb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1"
	lean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/lean"
	"github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/leanpb"
	"google.golang.org/protobuf/proto"
)

// lits sets each member, some at their zero value: a set member is written even then.
func lits() []*pb.Lit {
	return []*pb.Lit{
		{},
		{Value: &pb.Lit_S{S: ""}},
		{Value: &pb.Lit_S{S: "hi"}},
		{Value: &pb.Lit_I{I: 0}},
		{Value: &pb.Lit_I{I: -5}},
		{Value: &pb.Lit_B{B: false}},
		{Value: &pb.Lit_D{D: math.Copysign(0, -1)}},
		{Value: &pb.Lit_Raw{Raw: []byte{}}},
		{Value: &pb.Lit_Kind{Kind: pb.Shape_KIND_CIRCLE}},
	}
}

// deepExpr nests every member kind, and the oneof's own type three levels down.
func deepExpr() *pb.Expr {
	return &pb.Expr{Label: "root", Expr: &pb.Expr_And{And: &pb.ExprList{Items: []*pb.Expr{
		{Expr: &pb.Expr_Not{Not: &pb.Expr{Expr: &pb.Expr_Lit{Lit: &pb.Lit{Value: &pb.Lit_I{I: 3}}}}}},
		{Expr: &pb.Expr_Or{Or: &pb.ExprList{}}},
		{Expr: &pb.Expr_At{At: &pb.Point{X: 1, Y: 2}}},
		{Expr: &pb.Expr_At{At: &pb.Point{}}},
		{Expr: &pb.Expr_Tag{Tag: &otherpb.Tag{Name: "t", Color: otherpb.Color_COLOR_RED}}},
		{Label: "no member"},
	}}}}
}

func TestOneofRoundTrip(t *testing.T) {
	for _, l := range lits() {
		roundTrip(t, l, &lean.Lit{})
	}
	roundTrip(t, deepExpr(), &lean.Expr{})
}

func TestOneofShape(t *testing.T) {
	b, _ := deterministic.Marshal(deepExpr())
	var e lean.Expr
	if err := e.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	and, ok := e.Expr.(*lean.Expr_And)
	if !ok || len(and.And.Items) != 6 {
		t.Fatalf("Expr = %#v, want an And of 6 items", e.Expr)
	}
	not, ok := and.And.Items[0].Expr.(*lean.Expr_Not)
	if !ok {
		t.Fatalf("Items[0] = %#v, want a Not", and.And.Items[0].Expr)
	}
	if lit, ok := not.Not.Expr.(*lean.Expr_Lit); !ok || lit.Lit.Value.(*lean.Lit_I).I != 3 {
		t.Errorf("Not.Lit = %#v, want I 3", not.Not.Expr)
	}
	if at, ok := and.And.Items[2].Expr.(*lean.Expr_At); !ok || at.At != (lean.Point{X: 1, Y: 2}) {
		t.Errorf("Items[2] = %#v, want At {1 2}, a Point value", and.And.Items[2].Expr)
	}
	if _, ok := and.And.Items[3].Expr.(*lean.Expr_At); !ok {
		t.Error("an At member holding a zero Point is still set")
	}
	if tag, ok := and.And.Items[4].Expr.(*lean.Expr_Tag); !ok || tag.Tag.Color != otherlean.Color_COLOR_RED {
		t.Errorf("Items[4] = %#v, want a cross-package Tag", and.And.Items[4].Expr)
	}
	if and.And.Items[5].Expr != nil {
		t.Error("an Expr with no member set should have a nil oneof")
	}
}

func TestOneofLastMemberWinsAndMessagesMerge(t *testing.T) {
	a, _ := deterministic.Marshal(&pb.Expr{Expr: &pb.Expr_Lit{Lit: &pb.Lit{Value: &pb.Lit_S{S: "x"}}}})
	b, _ := deterministic.Marshal(&pb.Expr{Expr: &pb.Expr_At{At: &pb.Point{X: 1}}})
	c, _ := deterministic.Marshal(&pb.Expr{Expr: &pb.Expr_At{At: &pb.Point{Y: 2}}})
	for _, in := range [][]byte{append(append([]byte(nil), a...), b...), append(append([]byte(nil), b...), c...)} {
		want := &pb.Expr{}
		if err := proto.Unmarshal(in, want); err != nil {
			t.Fatal(err)
		}
		var got lean.Expr
		if err := got.Unmarshal(in); err != nil {
			t.Fatal(err)
		}
		out, _ := got.Marshal()
		wantBytes, _ := deterministic.Marshal(want)
		if !bytes.Equal(out, wantBytes) {
			t.Errorf("decoding %x: lean %x, protobuf %x", in, out, wantBytes)
		}
	}
}

func TestOneofCloneAndEqual(t *testing.T) {
	b, _ := deterministic.Marshal(deepExpr())
	var orig lean.Expr
	orig.Unmarshal(b)
	c := orig.Clone()
	if !c.Equal(&orig) {
		t.Fatal("a clone should equal its original")
	}
	c.Expr.(*lean.Expr_And).And.Items[0].Expr.(*lean.Expr_Not).Not.Expr = &lean.Expr_Lit{Lit: &lean.Lit{Value: &lean.Lit_S{S: "changed"}}}
	var again lean.Expr
	again.Unmarshal(b)
	if !orig.Equal(&again) {
		t.Error("changing the clone's oneof changed the original")
	}
	if c.Equal(&orig) {
		t.Error("Equal missed a changed member")
	}
	x := &lean.Lit{Value: &lean.Lit_I{I: 0}}
	y := &lean.Lit{Value: &lean.Lit_B{B: false}}
	if x.Equal(y) || x.Equal(&lean.Lit{}) || !(&lean.Lit{}).Equal(&lean.Lit{}) {
		t.Error("different members, or set and unset, should differ")
	}
	nan := &lean.Lit{Value: &lean.Lit_D{D: math.NaN()}}
	if !nan.Equal(nan.Clone()) {
		t.Error("a NaN member should equal a NaN member, as in proto.Equal")
	}
}

func TestOneofConverters(t *testing.T) {
	src := deepExpr()
	b, _ := deterministic.Marshal(src)
	var want lean.Expr
	want.Unmarshal(b)
	got := fixturesv1leanpb.ExprToLean(src)
	if !got.Equal(&want) {
		t.Error("ExprToLean differs from decoding the same message's bytes")
	}
	if back := fixturesv1leanpb.ExprFromLean(got); !proto.Equal(back, src) {
		t.Errorf("ExprFromLean(ExprToLean(x)) = %v, want %v", back, src)
	}
	for _, l := range lits() {
		if back := fixturesv1leanpb.LitFromLean(fixturesv1leanpb.LitToLean(l)); !proto.Equal(back, l) {
			t.Errorf("Lit round trip through the converters: %v, want %v", back, l)
		}
	}
}

func FuzzExprAgreesWithProtobuf(f *testing.F) {
	full, _ := deterministic.Marshal(deepExpr())
	f.Add(full)
	for _, l := range lits() {
		b, _ := deterministic.Marshal(&pb.Expr{Expr: &pb.Expr_Lit{Lit: l}})
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		var l lean.Expr
		leanErr := l.Unmarshal(b)
		var p pb.Expr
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

func TestTwoOneofsOrder(t *testing.T) {
	for _, m := range []*pb.TwoOneofs{
		{First: &pb.TwoOneofs_AHigh{AHigh: 7}, Plain: 9, Second: &pb.TwoOneofs_B{B: "x"}},
		{First: &pb.TwoOneofs_ALow{ALow: 0}, Second: &pb.TwoOneofs_B{B: ""}},
	} {
		roundTrip(t, m, &lean.TwoOneofs{})
	}
}
