// Copyright 2025 Sri Panyam
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package rt is the wire runtime for code protokit generators write. It encodes and decodes the
// protobuf wire format with the standard library only, so generated code that imports it links
// no google.golang.org/protobuf.
//
// It follows protowire's contract, and its tests check that byte for byte. Append functions
// append to a slice and return it. Consume functions return a value and the number of bytes
// read, or a negative number on malformed input, which ParseError turns into an error. Size
// functions return encoded lengths, so a message can size its buffer before encoding.
package rt

import (
	"errors"
	"io"
	"math"
	"math/bits"
)

// Number is a field number.
type Number int32

// Valid field numbers run from MinValidNumber to MaxValidNumber. Protobuf reserves
// FirstReservedNumber to LastReservedNumber for its own use.
const (
	MinValidNumber      Number = 1
	FirstReservedNumber Number = 19000
	LastReservedNumber  Number = 19999
	MaxValidNumber      Number = 1<<29 - 1
)

// MaxGroupDepth bounds how deeply ConsumeFieldValue follows nested groups.
const MaxGroupDepth = 10000

// Type is a wire type.
type Type int8

// The protobuf wire types.
const (
	VarintType     Type = 0
	Fixed64Type    Type = 1
	BytesType      Type = 2
	StartGroupType Type = 3
	EndGroupType   Type = 4
	Fixed32Type    Type = 5
)

const (
	errCodeTruncated = -1 - iota
	errCodeFieldNumber
	errCodeOverflow
	errCodeReserved
	errCodeEndGroup
	errCodeRecursionDepth
)

var (
	errFieldNumber = errors.New("invalid field number")
	errOverflow    = errors.New("variable length integer overflow")
	errReserved    = errors.New("cannot parse reserved wire type")
	errEndGroup    = errors.New("mismatching end group marker")
	errParse       = errors.New("parse error")
)

// ParseError turns a negative length from a Consume function into an error, and returns nil for
// n >= 0. Truncated input gives io.ErrUnexpectedEOF.
func ParseError(n int) error {
	switch {
	case n >= 0:
		return nil
	case n == errCodeTruncated:
		return io.ErrUnexpectedEOF
	case n == errCodeFieldNumber:
		return errFieldNumber
	case n == errCodeOverflow:
		return errOverflow
	case n == errCodeReserved:
		return errReserved
	case n == errCodeEndGroup:
		return errEndGroup
	default:
		return errParse
	}
}

// AppendVarint appends v as a base-128 varint.
func AppendVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// ConsumeVarint reads a varint of at most 10 bytes. A tenth byte above 1 overflows 64 bits.
func ConsumeVarint(b []byte) (uint64, int) {
	var v uint64
	for i := 0; i < 10; i++ {
		if i >= len(b) {
			return 0, errCodeTruncated
		}
		c := b[i]
		if i == 9 {
			if c < 2 {
				return v | uint64(c)<<63, 10
			}
			return 0, errCodeOverflow
		}
		v |= uint64(c&0x7f) << (7 * i)
		if c < 0x80 {
			return v, i + 1
		}
	}
	return 0, errCodeOverflow
}

// SizeVarint returns the encoded length of v, from 1 to 10.
func SizeVarint(v uint64) int {
	return 1 + (bits.Len64(v|1)-1)/7
}

// EncodeTag combines a field number and wire type into a tag value.
func EncodeTag(num Number, typ Type) uint64 {
	return uint64(num)<<3 | uint64(typ&7)
}

// DecodeTag splits a tag value. The number is -1 when it overflows int32. It doesn't check
// that the number is valid otherwise.
func DecodeTag(x uint64) (Number, Type) {
	if x>>3 > uint64(math.MaxInt32) {
		return -1, 0
	}
	return Number(x >> 3), Type(x & 7)
}

// AppendTag appends a field's tag.
func AppendTag(b []byte, num Number, typ Type) []byte {
	return AppendVarint(b, EncodeTag(num, typ))
}

// ConsumeTag reads a tag. A field number below MinValidNumber is an error.
func ConsumeTag(b []byte) (Number, Type, int) {
	v, n := ConsumeVarint(b)
	if n < 0 {
		return 0, 0, n
	}
	num, typ := DecodeTag(v)
	if num < MinValidNumber {
		return 0, 0, errCodeFieldNumber
	}
	return num, typ, n
}

// SizeTag returns the encoded length of a tag for num. The wire type doesn't change it.
func SizeTag(num Number) int {
	return SizeVarint(EncodeTag(num, 0))
}

// AppendFixed32 appends v as 4 little-endian bytes.
func AppendFixed32(b []byte, v uint32) []byte {
	return append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}

// ConsumeFixed32 reads 4 little-endian bytes.
func ConsumeFixed32(b []byte) (uint32, int) {
	if len(b) < 4 {
		return 0, errCodeTruncated
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24, 4
}

// AppendFixed64 appends v as 8 little-endian bytes.
func AppendFixed64(b []byte, v uint64) []byte {
	return append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24),
		byte(v>>32), byte(v>>40), byte(v>>48), byte(v>>56))
}

// ConsumeFixed64 reads 8 little-endian bytes.
func ConsumeFixed64(b []byte) (uint64, int) {
	if len(b) < 8 {
		return 0, errCodeTruncated
	}
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56, 8
}

// AppendBytes appends v with a varint length prefix.
func AppendBytes(b []byte, v []byte) []byte {
	return append(AppendVarint(b, uint64(len(v))), v...)
}

// ConsumeBytes reads a length-prefixed value. The returned slice aliases b, so a caller that
// keeps it past b's lifetime copies it.
func ConsumeBytes(b []byte) ([]byte, int) {
	m, n := ConsumeVarint(b)
	if n < 0 {
		return nil, n
	}
	if m > uint64(len(b)-n) {
		return nil, errCodeTruncated
	}
	return b[n : n+int(m)], n + int(m)
}

// SizeBytes returns the encoded length of a length-prefixed value of n bytes.
func SizeBytes(n int) int {
	return SizeVarint(uint64(n)) + n
}

// AppendString appends v with a varint length prefix.
func AppendString(b []byte, v string) []byte {
	return append(AppendVarint(b, uint64(len(v))), v...)
}

// ConsumeString reads a length-prefixed value as a string, which copies it.
func ConsumeString(b []byte) (string, int) {
	v, n := ConsumeBytes(b)
	return string(v), n
}

// ConsumeFieldValue returns the length of the value of a field whose tag has been read, so a
// decoder can skip a field it doesn't know. For a group it includes the end marker, and checks
// that the marker's number matches num.
func ConsumeFieldValue(num Number, typ Type, b []byte) int {
	return consumeFieldValue(num, typ, b, MaxGroupDepth)
}

func consumeFieldValue(num Number, typ Type, b []byte, depth int) int {
	switch typ {
	case VarintType:
		_, n := ConsumeVarint(b)
		return n
	case Fixed32Type:
		_, n := ConsumeFixed32(b)
		return n
	case Fixed64Type:
		_, n := ConsumeFixed64(b)
		return n
	case BytesType:
		_, n := ConsumeBytes(b)
		return n
	case StartGroupType:
		if depth < 0 {
			return errCodeRecursionDepth
		}
		total := len(b)
		for {
			num2, typ2, n := ConsumeTag(b)
			if n < 0 {
				return n
			}
			b = b[n:]
			if typ2 == EndGroupType {
				if num2 != num {
					return errCodeEndGroup
				}
				return total - len(b)
			}
			n = consumeFieldValue(num2, typ2, b, depth-1)
			if n < 0 {
				return n
			}
			b = b[n:]
		}
	case EndGroupType:
		return errCodeEndGroup
	default:
		return errCodeReserved
	}
}

// EncodeZigZag maps signed to unsigned so small magnitudes stay small: 0, -1, 1, -2 become
// 0, 1, 2, 3. sint32 and sint64 fields use it.
func EncodeZigZag(v int64) uint64 {
	return uint64(v<<1) ^ uint64(v>>63)
}

// DecodeZigZag undoes EncodeZigZag.
func DecodeZigZag(v uint64) int64 {
	return int64(v>>1) ^ int64(v)<<63>>63
}

// EncodeInt64 returns v's two's-complement bits, which int64 and sfixed64 fields carry.
func EncodeInt64(v int64) uint64 {
	return uint64(v) // #nosec G115 -- the wire carries the bits, and DecodeInt64 restores them
}

// DecodeInt64 undoes EncodeInt64.
func DecodeInt64(v uint64) int64 {
	return int64(v) // #nosec G115 -- reinterprets the bits EncodeInt64 wrote
}

// EncodeInt32 sign-extends v to 64 bits, as int32 and enum fields carry it, so a negative value
// takes ten bytes, as protobuf writes it.
func EncodeInt32(v int32) uint64 {
	return uint64(int64(v)) // #nosec G115 -- sign extension, which DecodeInt32 undoes
}

// DecodeInt32 keeps v's low 32 bits as an int32, as protobuf reads an int32 or an enum.
func DecodeInt32(v uint64) int32 {
	return int32(v) // #nosec G115 -- protobuf truncates to the low 32 bits
}

// DecodeUint32 keeps v's low 32 bits, as protobuf reads a uint32.
func DecodeUint32(v uint64) uint32 {
	return uint32(v) // #nosec G115 -- protobuf truncates to the low 32 bits
}

// EncodeSfixed32 returns v's two's-complement bits, which an sfixed32 field carries.
func EncodeSfixed32(v int32) uint32 {
	return uint32(v) // #nosec G115 -- the wire carries the bits, and DecodeSfixed32 restores them
}

// DecodeSfixed32 undoes EncodeSfixed32.
func DecodeSfixed32(v uint32) int32 {
	return int32(v) // #nosec G115 -- reinterprets the bits EncodeSfixed32 wrote
}

// DecodeZigZag32 undoes EncodeZigZag for an sint32 field, from the value's low 32 bits.
func DecodeZigZag32(v uint64) int32 {
	return int32(DecodeZigZag(v & math.MaxUint32)) // #nosec G115 -- a zigzag of 32 bits decodes into 32 bits
}

// AppendLength appends n, the length of a message, string or packed run, as a varint.
func AppendLength(b []byte, n int) []byte {
	return AppendVarint(b, uint64(n)) // #nosec G115 -- a length is never negative
}

// EncodeBool returns 1 for true and 0 for false.
func EncodeBool(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}

// DecodeBool returns whether v is non-zero.
func DecodeBool(v uint64) bool {
	return v != 0
}
