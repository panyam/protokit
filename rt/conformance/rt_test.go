// Package conformance checks rt against protowire, byte for byte. It's its own module so rt's
// go.mod needs no requirements: these tests import protobuf, and rt must not.
package conformance

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"testing"

	. "github.com/panyam/protokit/rt"
	"google.golang.org/protobuf/encoding/protowire"
)

var varints = []uint64{
	0, 1, 127, 128, 255, 300, 16383, 16384, 1<<21 - 1, 1 << 21, 1<<28 - 1, 1 << 28,
	1<<35 - 1, 1 << 35, 1<<42 - 1, 1 << 42, 1<<49 - 1, 1 << 49, 1<<56 - 1, 1 << 56,
	1<<63 - 1, 1 << 63, math.MaxUint64,
	uint64(math.MaxUint32), negOne64, negOne32, minInt64,
}

// Negative int32 and int64 values encode as their 64-bit two's complement, so they take 10 bytes.
var (
	negOne64 = func() uint64 { v := int64(-1); return uint64(v) }()
	negOne32 = func() uint64 { v := int32(-1); return uint64(int64(v)) }()
	minInt64 = func() uint64 { v := int64(math.MinInt64); return uint64(v) }()
)

func TestVarintMatchesProtowire(t *testing.T) {
	for _, v := range varints {
		got, want := AppendVarint(nil, v), protowire.AppendVarint(nil, v)
		if !bytes.Equal(got, want) {
			t.Errorf("AppendVarint(%d) = %x, protowire %x", v, got, want)
		}
		if SizeVarint(v) != protowire.SizeVarint(v) {
			t.Errorf("SizeVarint(%d) = %d, protowire %d", v, SizeVarint(v), protowire.SizeVarint(v))
		}
		gv, gn := ConsumeVarint(want)
		if gv != v || gn != len(want) {
			t.Errorf("ConsumeVarint(%x) = %d, %d, want %d, %d", want, gv, gn, v, len(want))
		}
	}
}

func TestMalformedMatchesProtowire(t *testing.T) {
	inputs := [][]byte{
		nil,
		{0x80},
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},       // 9 bytes, still continuing
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}, // max uint64
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}, // overflow
		{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00},
		{0x00},                   // tag with field number 0
		{0x0a, 0x05, 'a', 'b'},   // field 1, bytes, length 5 but 2 present
		{0x0d, 0x01, 0x02},       // field 1, fixed32, truncated
		{0x09, 0x01},             // field 1, fixed64, truncated
		{0x0b, 0x08, 0x01, 0x0c}, // group 1 holding field 1 varint, then end group 1
		{0x0b, 0x08, 0x01, 0x14}, // group 1 ended by end group 2
		{0x0c},                   // a bare end group
		{0x0e},                   // wire type 6, reserved
		{0xf8, 0xff, 0xff, 0xff, 0xff, 0x01, 0x00}, // field number above int32
	}
	for _, in := range inputs {
		gv, gn := ConsumeVarint(in)
		wv, wn := protowire.ConsumeVarint(in)
		if gv != wv || gn != wn {
			t.Errorf("ConsumeVarint(%x) = %d, %d, protowire %d, %d", in, gv, gn, wv, wn)
		}
		gnum, gtyp, gtn := ConsumeTag(in)
		wnum, wtyp, wtn := protowire.ConsumeTag(in)
		if int32(gnum) != int32(wnum) || int8(gtyp) != int8(wtyp) || gtn != wtn {
			t.Errorf("ConsumeTag(%x) = %d, %d, %d, protowire %d, %d, %d", in, gnum, gtyp, gtn, wnum, wtyp, wtn)
		}
		if gtn > 0 {
			g := ConsumeFieldValue(gnum, gtyp, in[gtn:])
			w := protowire.ConsumeFieldValue(wnum, wtyp, in[wtn:])
			if g != w {
				t.Errorf("ConsumeFieldValue(%x) = %d, protowire %d", in, g, w)
			}
			ge, we := ParseError(g), protowire.ParseError(w)
			if (ge == nil) != (we == nil) || (ge != nil && !strings.HasSuffix(we.Error(), ge.Error())) {
				t.Errorf("ParseError(%d) = %v, protowire %v", g, ge, we)
			}
		}
	}
}

func TestTagsMatchProtowire(t *testing.T) {
	nums := []Number{1, 2, 15, 16, 2047, 2048, FirstReservedNumber, MaxValidNumber}
	types := []Type{VarintType, Fixed64Type, BytesType, StartGroupType, EndGroupType, Fixed32Type}
	for _, num := range nums {
		for _, typ := range types {
			got := AppendTag(nil, num, typ)
			want := protowire.AppendTag(nil, protowire.Number(num), protowire.Type(typ))
			if !bytes.Equal(got, want) {
				t.Errorf("AppendTag(%d, %d) = %x, protowire %x", num, typ, got, want)
			}
			n, ty, l := ConsumeTag(want)
			if n != num || ty != typ || l != len(want) {
				t.Errorf("ConsumeTag(%x) = %d, %d, %d", want, n, ty, l)
			}
		}
		if SizeTag(num) != protowire.SizeTag(protowire.Number(num)) {
			t.Errorf("SizeTag(%d) = %d, protowire %d", num, SizeTag(num), protowire.SizeTag(protowire.Number(num)))
		}
	}
}

func TestFixedMatchProtowire(t *testing.T) {
	for _, v := range varints {
		if g, w := AppendFixed64(nil, v), protowire.AppendFixed64(nil, v); !bytes.Equal(g, w) {
			t.Errorf("AppendFixed64(%d) = %x, protowire %x", v, g, w)
		}
		if gv, gn := ConsumeFixed64(protowire.AppendFixed64(nil, v)); gv != v || gn != 8 {
			t.Errorf("ConsumeFixed64 of %d = %d, %d", v, gv, gn)
		}
		v32 := uint32(v)
		if g, w := AppendFixed32(nil, v32), protowire.AppendFixed32(nil, v32); !bytes.Equal(g, w) {
			t.Errorf("AppendFixed32(%d) = %x, protowire %x", v32, g, w)
		}
		if gv, gn := ConsumeFixed32(protowire.AppendFixed32(nil, v32)); gv != v32 || gn != 4 {
			t.Errorf("ConsumeFixed32 of %d = %d, %d", v32, gv, gn)
		}
	}
	f := math.Float64bits(-1.5)
	if g, w := AppendFixed64(nil, f), protowire.AppendFixed64(nil, f); !bytes.Equal(g, w) {
		t.Errorf("AppendFixed64(float64 -1.5) = %x, protowire %x", g, w)
	}
}

func TestBytesAndStringsMatchProtowire(t *testing.T) {
	for _, s := range []string{"", "a", "hello", string(make([]byte, 200)), string(make([]byte, 20000))} {
		b := []byte(s)
		if g, w := AppendBytes(nil, b), protowire.AppendBytes(nil, b); !bytes.Equal(g, w) {
			t.Errorf("AppendBytes(len %d) differs from protowire", len(b))
		}
		if g, w := AppendString(nil, s), protowire.AppendString(nil, s); !bytes.Equal(g, w) {
			t.Errorf("AppendString(len %d) differs from protowire", len(s))
		}
		if SizeBytes(len(b)) != protowire.SizeBytes(len(b)) {
			t.Errorf("SizeBytes(%d) = %d, protowire %d", len(b), SizeBytes(len(b)), protowire.SizeBytes(len(b)))
		}
		enc := protowire.AppendString(nil, s)
		if gs, gn := ConsumeString(enc); gs != s || gn != len(enc) {
			t.Errorf("ConsumeString(len %d) = len %d, %d", len(s), len(gs), gn)
		}
	}
}

func TestZigZagAndBoolMatchProtowire(t *testing.T) {
	for _, v := range []int64{0, -1, 1, -2, 2, math.MaxInt32, math.MinInt32, math.MaxInt64, math.MinInt64} {
		if EncodeZigZag(v) != protowire.EncodeZigZag(v) {
			t.Errorf("EncodeZigZag(%d) = %d, protowire %d", v, EncodeZigZag(v), protowire.EncodeZigZag(v))
		}
		if DecodeZigZag(EncodeZigZag(v)) != v {
			t.Errorf("DecodeZigZag(EncodeZigZag(%d)) = %d", v, DecodeZigZag(EncodeZigZag(v)))
		}
	}
	for _, v := range []uint64{0, 1, 2, math.MaxUint64} {
		if DecodeBool(v) != protowire.DecodeBool(v) {
			t.Errorf("DecodeBool(%d) differs", v)
		}
	}
	if EncodeBool(true) != 1 || EncodeBool(false) != 0 {
		t.Error("EncodeBool")
	}
}

func TestParseErrorTruncatedIsUnexpectedEOF(t *testing.T) {
	_, n := ConsumeBytes([]byte{0x05, 'a'})
	if err := ParseError(n); !errors.Is(err, protowire.ParseError(-1)) {
		t.Errorf("ParseError for truncated bytes = %v, want io.ErrUnexpectedEOF", err)
	}
	if ParseError(3) != nil {
		t.Error("ParseError(3) != nil")
	}
}

func FuzzConsumeMatchesProtowire(f *testing.F) {
	f.Add([]byte{0x08, 0x96, 0x01})
	f.Add([]byte{0x0a, 0x03, 'a', 'b', 'c'})
	f.Add([]byte{0x0b, 0x08, 0x01, 0x0c})
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02})
	f.Fuzz(func(t *testing.T, b []byte) {
		gv, gn := ConsumeVarint(b)
		wv, wn := protowire.ConsumeVarint(b)
		if gv != wv || gn != wn {
			t.Fatalf("ConsumeVarint(%x) = %d, %d, protowire %d, %d", b, gv, gn, wv, wn)
		}
		gnum, gtyp, gtn := ConsumeTag(b)
		wnum, wtyp, wtn := protowire.ConsumeTag(b)
		if int32(gnum) != int32(wnum) || int8(gtyp) != int8(wtyp) || gtn != wtn {
			t.Fatalf("ConsumeTag(%x) differs", b)
		}
		if gtn > 0 {
			if g, w := ConsumeFieldValue(gnum, gtyp, b[gtn:]), protowire.ConsumeFieldValue(wnum, wtyp, b[wtn:]); g != w {
				t.Fatalf("ConsumeFieldValue(%x) = %d, protowire %d", b, g, w)
			}
		}
		gb, gbn := ConsumeBytes(b)
		wb, wbn := protowire.ConsumeBytes(b)
		if !bytes.Equal(gb, wb) || gbn != wbn {
			t.Fatalf("ConsumeBytes(%x) differs", b)
		}
	})
}
