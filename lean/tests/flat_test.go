package tests

import (
	"bytes"
	"math"
	"testing"

	otherpb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/other/v1"
	otherlean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/other/v1/lean"
	pb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1"
	lean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/lean"
	fixturesv1leanpb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/leanpb"
	"google.golang.org/protobuf/proto"
)

// flatLits sets each member, some at their zero value: a set member is written even then.
func flatLits() []*pb.FlatLit {
	return []*pb.FlatLit{
		{},
		{Value: &pb.FlatLit_S{S: ""}},
		{Value: &pb.FlatLit_S{S: "hi"}},
		{Value: &pb.FlatLit_I{I: 0}},
		{Value: &pb.FlatLit_I{I: -5}},
		{Value: &pb.FlatLit_B{B: false}},
		{Value: &pb.FlatLit_D{D: math.Copysign(0, -1)}},
		{Value: &pb.FlatLit_Raw{Raw: []byte{}}},
		{Value: &pb.FlatLit_Kind{Kind: pb.Shape_KIND_CIRCLE}},
	}
}

func deepFlatExpr() *pb.FlatExpr {
	return &pb.FlatExpr{Label: "root", Expr: &pb.FlatExpr_And{And: &pb.FlatExprList{Items: []*pb.FlatExpr{
		{Expr: &pb.FlatExpr_Not{Not: &pb.FlatExpr{Expr: &pb.FlatExpr_Lit{Lit: &pb.FlatLit{Value: &pb.FlatLit_I{I: 3}}}}}},
		{Expr: &pb.FlatExpr_Or{Or: &pb.FlatExprList{}}},
		{Expr: &pb.FlatExpr_At{At: &pb.Point{X: 1, Y: 2}}},
		{Expr: &pb.FlatExpr_At{At: &pb.Point{}}},
		{Expr: &pb.FlatExpr_Tag{Tag: &otherpb.Tag{Name: "t", Color: otherpb.Color_COLOR_RED}}},
		{Label: "no member"},
	}}}}
}

func TestFlatOneofRoundTrip(t *testing.T) {
	for _, l := range flatLits() {
		roundTrip(t, l, &lean.FlatLit{})
	}
	roundTrip(t, deepFlatExpr(), &lean.FlatExpr{})
	for _, m := range []*pb.FlatTwoOneofs{
		{First: &pb.FlatTwoOneofs_AHigh{AHigh: 7}, Plain: 9, Second: &pb.FlatTwoOneofs_B{B: "x"}},
		{First: &pb.FlatTwoOneofs_ALow{ALow: 0}, Second: &pb.FlatTwoOneofs_B{B: ""}},
	} {
		roundTrip(t, m, &lean.FlatTwoOneofs{})
	}
}

func TestFlatOneofShape(t *testing.T) {
	b, _ := deterministic.Marshal(deepFlatExpr())
	var e lean.FlatExpr
	if err := e.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	if e.Expr != lean.FlatExpr_And_case || len(e.And.Items) != 6 {
		t.Fatalf("Expr = %v with And %v, want an And of 6 items", e.Expr, e.And)
	}
	items := e.And.Items
	if items[0].Expr != lean.FlatExpr_Not_case || items[0].Not.Expr != lean.FlatExpr_Lit_case || items[0].Not.Lit.I != 3 {
		t.Errorf("Items[0] = %+v, want Not of Lit I 3", items[0])
	}
	if items[2].Expr != lean.FlatExpr_At_case || items[2].At != (lean.Point{X: 1, Y: 2}) {
		t.Errorf("Items[2] = %+v, want At {1 2}", items[2])
	}
	if items[3].Expr != lean.FlatExpr_At_case {
		t.Error("an At member holding a zero Point is still set")
	}
	if items[4].Tag == nil || items[4].Tag.Color != otherlean.Color_COLOR_RED {
		t.Errorf("Items[4] = %+v, want a cross-package Tag", items[4])
	}
	if items[5].Expr != lean.FlatExpr_Expr_not_set_case {
		t.Errorf("Items[5].Expr = %v, want not set", items[5].Expr)
	}
	if lean.FlatLit_Kind_case != 6 {
		t.Errorf("FlatLit_Kind_case = %d, want its field number 6", lean.FlatLit_Kind_case)
	}
}

// TestFlatMemberSwitchStartsFresh decodes and{a}, then not, then and{b}. protobuf keeps and{b}:
// the not replaced the first and, so the second starts empty. A flat struct still holds a in its
// And field, so the decoder has to zero it on the switch, not merge into it.
func TestFlatMemberSwitchStartsFresh(t *testing.T) {
	item := func(s string) *pb.FlatExpr { return &pb.FlatExpr{Label: s} }
	var in []byte
	for _, m := range []*pb.FlatExpr{
		{Expr: &pb.FlatExpr_And{And: &pb.FlatExprList{Items: []*pb.FlatExpr{item("a")}}}},
		{Expr: &pb.FlatExpr_Not{Not: &pb.FlatExpr{}}},
		{Expr: &pb.FlatExpr_And{And: &pb.FlatExprList{Items: []*pb.FlatExpr{item("b")}}}},
	} {
		b, _ := deterministic.Marshal(m)
		in = append(in, b...)
	}
	want := &pb.FlatExpr{}
	if err := proto.Unmarshal(in, want); err != nil {
		t.Fatal(err)
	}
	var got lean.FlatExpr
	if err := got.Unmarshal(in); err != nil {
		t.Fatal(err)
	}
	out, _ := got.Marshal()
	wantBytes, _ := deterministic.Marshal(want)
	if !bytes.Equal(out, wantBytes) {
		t.Errorf("lean decoded %+v, protobuf %v", got.And, want.GetAnd())
	}
	if got.Not != nil {
		t.Error("the Not member set before the switch still holds its message")
	}
}

func TestFlatOneofCloneAndEqual(t *testing.T) {
	b, _ := deterministic.Marshal(deepFlatExpr())
	var orig lean.FlatExpr
	orig.Unmarshal(b)
	c := orig.Clone()
	if !c.Equal(&orig) {
		t.Fatal("a clone should equal its original")
	}
	c.And.Items[0].Not.Lit.I = 99
	var again lean.FlatExpr
	again.Unmarshal(b)
	if !orig.Equal(&again) {
		t.Error("changing the clone's member changed the original")
	}
	if c.Equal(&orig) {
		t.Error("Equal missed a changed member")
	}

	// A member left over from before doesn't count, and a clone doesn't carry it.
	stale := &lean.FlatExpr{Expr: lean.FlatExpr_Lit_case, Lit: &lean.FlatLit{}, Not: &lean.FlatExpr{Label: "old"}}
	clean := &lean.FlatExpr{Expr: lean.FlatExpr_Lit_case, Lit: &lean.FlatLit{}}
	if !stale.Equal(clean) {
		t.Error("Equal should ignore a member the kind doesn't name")
	}
	if stale.Clone().Not != nil {
		t.Error("a clone should drop members the kind doesn't name")
	}

	x := &lean.FlatLit{Value: lean.FlatLit_I_case}
	y := &lean.FlatLit{Value: lean.FlatLit_B_case}
	if x.Equal(y) || x.Equal(&lean.FlatLit{}) || !(&lean.FlatLit{}).Equal(&lean.FlatLit{}) {
		t.Error("different members, or set and unset, should differ")
	}
	nan := &lean.FlatLit{Value: lean.FlatLit_D_case, D: math.NaN()}
	if !nan.Equal(nan.Clone()) {
		t.Error("a NaN member should equal a NaN member, as in proto.Equal")
	}
	raw := &lean.FlatLit{Value: lean.FlatLit_Raw_case, Raw: []byte{1}}
	rc := raw.Clone()
	rc.Raw[0] = 2
	if raw.Raw[0] != 1 {
		t.Error("a cloned bytes member shares memory with the original")
	}
}

func TestFlatOneofConverters(t *testing.T) {
	src := deepFlatExpr()
	b, _ := deterministic.Marshal(src)
	var want lean.FlatExpr
	want.Unmarshal(b)
	got := fixturesv1leanpb.FlatExprToLean(src)
	if !got.Equal(&want) {
		t.Error("FlatExprToLean differs from decoding the same message's bytes")
	}
	if back := fixturesv1leanpb.FlatExprFromLean(got); !proto.Equal(back, src) {
		t.Errorf("FlatExprFromLean(FlatExprToLean(x)) = %v, want %v", back, src)
	}
	for _, l := range flatLits() {
		if back := fixturesv1leanpb.FlatLitFromLean(fixturesv1leanpb.FlatLitToLean(l)); !proto.Equal(back, l) {
			t.Errorf("FlatLit round trip through the converters: %v, want %v", back, l)
		}
	}
}

func FuzzFlatExprAgreesWithProtobuf(f *testing.F) {
	full, _ := deterministic.Marshal(deepFlatExpr())
	f.Add(full)
	for _, l := range flatLits() {
		b, _ := deterministic.Marshal(&pb.FlatExpr{Expr: &pb.FlatExpr_Lit{Lit: l}})
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		var l lean.FlatExpr
		leanErr := l.Unmarshal(b)
		var p pb.FlatExpr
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
