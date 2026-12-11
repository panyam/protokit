package tests

import (
	"testing"

	pb "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1"
	lean "github.com/panyam/protokit/lean/tests/gen/go/fixtures/v1/lean"
	"google.golang.org/protobuf/proto"
)

// bigShape is one polygon with n points, the shape of a board outline or copper pour.
func bigShape(n int) *pb.Shape {
	s := &pb.Shape{Kind: pb.Shape_KIND_POLYGON}
	for i := 0; i < n; i++ {
		s.Points = append(s.Points, &pb.Point{X: int64(i * 7), Y: int64(-i * 3)})
	}
	return s
}

// nestedPin holds shapes shapes of points points each, so encoding walks three levels.
func nestedPin(shapes, points int) *pb.Pin {
	p := &pb.Pin{PortRef: "U1"}
	for i := 0; i < shapes; i++ {
		p.Shapes = append(p.Shapes, bigShape(points))
	}
	return p
}

type benchCase struct {
	name string
	pb   func() proto.Message
	lean func() leanMessage
}

var benchCases = []benchCase{
	{"Shape10k", func() proto.Message { return bigShape(10000) }, func() leanMessage { return &lean.Shape{} }},
	{"Pin100x100", func() proto.Message { return nestedPin(100, 100) }, func() leanMessage { return &lean.Pin{} }},
}

func BenchmarkUnmarshal(b *testing.B) {
	for _, c := range benchCases {
		data, _ := deterministic.Marshal(c.pb())
		b.Run(c.name+"/pb", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				m := c.pb().ProtoReflect().New().Interface()
				if err := proto.Unmarshal(data, m); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(c.name+"/lean", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if err := c.lean().Unmarshal(data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMarshal(b *testing.B) {
	for _, c := range benchCases {
		src := c.pb()
		data, _ := deterministic.Marshal(src)
		l := c.lean()
		l.Unmarshal(data)
		b.Run(c.name+"/pb", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := deterministic.Marshal(src); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(c.name+"/lean", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := l.Marshal(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkOneofShapes decodes 1000 expressions, each a literal integer, once through interface
// oneofs (Expr, Lit) and once through flat ones (FlatExpr, FlatLit). Each interface oneof
// allocates a wrapper per item, and a flat one doesn't.
func BenchmarkOneofShapes(b *testing.B) {
	iface := &pb.ExprList{}
	flat := &pb.FlatExprList{}
	for i := 0; i < 1000; i++ {
		iface.Items = append(iface.Items, &pb.Expr{Expr: &pb.Expr_Lit{Lit: &pb.Lit{Value: &pb.Lit_I{I: int64(i)}}}})
		flat.Items = append(flat.Items, &pb.FlatExpr{Expr: &pb.FlatExpr_Lit{Lit: &pb.FlatLit{Value: &pb.FlatLit_I{I: int64(i)}}}})
	}
	ib, _ := deterministic.Marshal(iface)
	fb, _ := deterministic.Marshal(flat)
	b.Run("interface", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var l lean.ExprList
			if err := l.Unmarshal(ib); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("flat", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var l lean.FlatExprList
			if err := l.Unmarshal(fb); err != nil {
				b.Fatal(err)
			}
		}
	})
}
