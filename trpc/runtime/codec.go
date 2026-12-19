package runtime

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/panyam/protokit/trpc/annotations"
)

// MaxSafeInteger is the largest integer a JavaScript number holds exactly, 2^53-1.
// [Marshal] refuses a 64-bit integer field whose value lies past ±MaxSafeInteger.
const MaxSafeInteger = 1<<53 - 1

// Marshal encodes m as the JSON a tRPC client reads. It follows protojson's mapping with these
// differences:
//   - Every field without presence goes out, zero values included, so a JavaScript client
//     never reads undefined for a 0, "" or false. A proto3 optional field and a message field
//     go out only when set.
//   - 64-bit integers go out as JSON numbers, not strings. A value past ±[MaxSafeInteger]
//     fails, and the error names the field, because a JavaScript client would round it.
//   - A oneof with (protokit.trpc.v1.flatten) goes out as a discriminated union. The set
//     member's fields sit at the parent's top level, next to the discriminator field, whose
//     value is the member's (protokit.trpc.v1.variant). An unset oneof writes neither.
//
// Field names come from json_name. google.protobuf.Struct, Value and ListValue go out as plain
// JSON, and the other well-known types as protojson writes them.
func Marshal(m proto.Message) (json.RawMessage, error) {
	var e encoder
	if err := e.message(m.ProtoReflect(), ""); err != nil {
		return nil, err
	}
	return e.buf.Bytes(), nil
}

// Unmarshal decodes JSON from a tRPC client into m, the reverse of [Marshal]. It accepts what
// protojson accepts too: proto field names as well as json_name, and 64-bit integers as
// strings. It ignores fields m doesn't have, as a tRPC server's input validator strips them by
// default. Empty input and null leave m empty.
//
// Any failure comes back as an [*Error] with BAD_REQUEST, naming the field at fault.
func Unmarshal(data []byte, m proto.Message) error {
	proto.Reset(m)
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil
	}
	if err := decodeMessage(trimmed, m.ProtoReflect(), ""); err != nil {
		return Errorf(BadRequest, "invalid input: %v", err)
	}
	return nil
}

// MarshalField encodes field of m as the whole JSON value, for a procedure with
// output_body: a repeated field as a bare array and a map as a bare object. An empty field
// gives [] or {}. Values encode as in [Marshal]. field is the proto field name, and naming a
// field m doesn't have, or one that is neither repeated nor a map, is an error.
func MarshalField(m proto.Message, field string) (json.RawMessage, error) {
	r := m.ProtoReflect()
	fd, err := bodyField(r.Descriptor(), field)
	if err != nil {
		return nil, err
	}
	var e encoder
	if err := e.value(fd, r.Get(fd), ""); err != nil {
		return nil, err
	}
	return e.buf.Bytes(), nil
}

// UnmarshalField decodes a bare array or object into field of m, the reverse of
// [MarshalField], for a procedure with input_body. Empty input and null leave m empty.
// A decoding failure comes back as an [*Error] with BAD_REQUEST, as in [Unmarshal].
func UnmarshalField(data []byte, m proto.Message, field string) error {
	proto.Reset(m)
	r := m.ProtoReflect()
	fd, err := bodyField(r.Descriptor(), field)
	if err != nil {
		return err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil
	}
	if err := decodeField(trimmed, r, fd, ""); err != nil {
		return Errorf(BadRequest, "invalid input: %v", err)
	}
	return nil
}

func bodyField(md protoreflect.MessageDescriptor, field string) (protoreflect.FieldDescriptor, error) {
	fd := md.Fields().ByName(protoreflect.Name(field))
	if fd == nil {
		return nil, fmt.Errorf("trpc: %s has no field %q", md.FullName(), field)
	}
	if !fd.IsList() && !fd.IsMap() {
		return nil, fmt.Errorf("trpc: %s.%s is neither repeated nor a map, so it can't be the whole value", md.FullName(), field)
	}
	return fd, nil
}

// --- shared ---

// oneofInfo says how a oneof encodes. A flattened oneof has a discriminator, and its members'
// variant values in field order.
type oneofInfo struct {
	flat          bool
	discriminator string
	variants      map[protoreflect.FieldNumber]string
	byVariant     map[string]protoreflect.FieldDescriptor
}

var oneofCache sync.Map // protoreflect.OneofDescriptor -> *oneofInfo

func infoFor(o protoreflect.OneofDescriptor) *oneofInfo {
	if v, ok := oneofCache.Load(o); ok {
		return v.(*oneofInfo)
	}
	info := &oneofInfo{}
	if d, ok := annotations.Flatten(o); ok && !o.IsSynthetic() {
		info.flat = true
		info.discriminator = d
		info.variants = map[protoreflect.FieldNumber]string{}
		info.byVariant = map[string]protoreflect.FieldDescriptor{}
		for i := 0; i < o.Fields().Len(); i++ {
			fd := o.Fields().Get(i)
			v := annotations.Variant(fd)
			info.variants[fd.Number()] = v
			info.byVariant[v] = fd
		}
	}
	v, _ := oneofCache.LoadOrStore(o, info)
	return v.(*oneofInfo)
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

const wktPrefix = "google.protobuf."

// protojsonWKTs are the well-known types whose JSON protojson writes and reads.
var protojsonWKTs = map[protoreflect.FullName]bool{
	"google.protobuf.Any":       true,
	"google.protobuf.Timestamp": true,
	"google.protobuf.Duration":  true,
	"google.protobuf.FieldMask": true,
	"google.protobuf.Empty":     true,
	"google.protobuf.Struct":    true,
	"google.protobuf.Value":     true,
	"google.protobuf.ListValue": true,
}

// isWrapper reports whether md is one of the wrapper types, such as google.protobuf.Int64Value,
// which encode as their value field alone.
func isWrapper(md protoreflect.MessageDescriptor) bool {
	n := string(md.FullName())
	return strings.HasPrefix(n, wktPrefix) && strings.HasSuffix(n, "Value") &&
		n != "google.protobuf.Value" && md.Fields().Len() == 1 && md.Fields().Get(0).Name() == "value"
}

// --- encoding ---

type encoder struct {
	buf bytes.Buffer
}

func (e *encoder) message(m protoreflect.Message, path string) error {
	md := m.Descriptor()
	if protojsonWKTs[md.FullName()] {
		data, err := protojson.Marshal(m.Interface())
		if err != nil {
			return fmt.Errorf("%s: %w", orRoot(path), err)
		}
		// protojson adds random spaces so callers don't depend on its bytes. Compact keeps the
		// output stable.
		return json.Compact(&e.buf, data)
	}
	if isWrapper(md) {
		fd := md.Fields().Get(0)
		return e.scalar(fd, m.Get(fd), path)
	}
	e.buf.WriteByte('{')
	first := true
	if err := e.fields(m, path, &first); err != nil {
		return err
	}
	e.buf.WriteByte('}')
	return nil
}

// fields writes m's fields as members of the object already open in e. first is true until a
// member has gone out. A flattened oneof's member message writes its own fields into the same
// object.
func (e *encoder) fields(m protoreflect.Message, path string, first *bool) error {
	fds := m.Descriptor().Fields()
	for i := 0; i < fds.Len(); i++ {
		fd := fds.Get(i)
		if o := fd.ContainingOneof(); o != nil && !o.IsSynthetic() {
			if o.Fields().Get(0) != fd {
				continue // the oneof goes out at its first member
			}
			set := m.WhichOneof(o)
			if set == nil {
				continue
			}
			info := infoFor(o)
			if !info.flat {
				if err := e.member(set, m.Get(set), path, first); err != nil {
					return err
				}
				continue
			}
			e.key(info.discriminator, first)
			e.string(info.variants[set.Number()])
			if err := e.fields(m.Get(set).Message(), joinPath(path, set.JSONName()), first); err != nil {
				return err
			}
			continue
		}
		if fd.HasPresence() && !m.Has(fd) {
			continue
		}
		if err := e.member(fd, m.Get(fd), path, first); err != nil {
			return err
		}
	}
	return nil
}

func (e *encoder) member(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string, first *bool) error {
	e.key(fd.JSONName(), first)
	return e.value(fd, v, joinPath(path, fd.JSONName()))
}

func (e *encoder) key(name string, first *bool) {
	if !*first {
		e.buf.WriteByte(',')
	}
	*first = false
	e.string(name)
	e.buf.WriteByte(':')
}

func (e *encoder) value(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string) error {
	switch {
	case fd.IsMap():
		return e.mapValue(fd, v.Map(), path)
	case fd.IsList():
		list := v.List()
		e.buf.WriteByte('[')
		for i := 0; i < list.Len(); i++ {
			if i > 0 {
				e.buf.WriteByte(',')
			}
			if err := e.single(fd, list.Get(i), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		e.buf.WriteByte(']')
		return nil
	}
	return e.single(fd, v, path)
}

func (e *encoder) single(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string) error {
	if fd.Kind() == protoreflect.MessageKind || fd.Kind() == protoreflect.GroupKind {
		return e.message(v.Message(), path)
	}
	return e.scalar(fd, v, path)
}

func (e *encoder) mapValue(fd protoreflect.FieldDescriptor, m protoreflect.Map, path string) error {
	type entry struct {
		key string
		v   protoreflect.Value
	}
	entries := make([]entry, 0, m.Len())
	m.Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		entries = append(entries, entry{k.String(), v})
		return true
	})
	sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	e.buf.WriteByte('{')
	first := true
	for _, en := range entries {
		e.key(en.key, &first)
		if err := e.single(fd.MapValue(), en.v, path+"["+strconv.Quote(en.key)+"]"); err != nil {
			return err
		}
	}
	e.buf.WriteByte('}')
	return nil
}

func (e *encoder) scalar(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string) error {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		e.buf.WriteString(strconv.FormatBool(v.Bool()))
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		e.buf.WriteString(strconv.FormatInt(v.Int(), 10))
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		e.buf.WriteString(strconv.FormatUint(v.Uint(), 10))
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		n := v.Int()
		if n > MaxSafeInteger || n < -MaxSafeInteger {
			return fmt.Errorf("%s: %d is past ±2^53-1, so a JavaScript number can't hold it exactly", orRoot(path), n)
		}
		e.buf.WriteString(strconv.FormatInt(n, 10))
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n := v.Uint()
		if n > MaxSafeInteger {
			return fmt.Errorf("%s: %d is past 2^53-1, so a JavaScript number can't hold it exactly", orRoot(path), n)
		}
		e.buf.WriteString(strconv.FormatUint(n, 10))
	case protoreflect.FloatKind:
		e.float(v.Float(), 32)
	case protoreflect.DoubleKind:
		e.float(v.Float(), 64)
	case protoreflect.StringKind:
		if !utf8.ValidString(v.String()) {
			return fmt.Errorf("%s: invalid UTF-8", orRoot(path))
		}
		e.string(v.String())
	case protoreflect.BytesKind:
		e.string(base64.StdEncoding.EncodeToString(v.Bytes()))
	case protoreflect.EnumKind:
		if fd.Enum().FullName() == "google.protobuf.NullValue" {
			e.buf.WriteString("null")
			break
		}
		if ev := fd.Enum().Values().ByNumber(v.Enum()); ev != nil {
			e.string(string(ev.Name()))
		} else {
			e.buf.WriteString(strconv.FormatInt(int64(v.Enum()), 10))
		}
	default:
		return fmt.Errorf("%s: unsupported kind %v", orRoot(path), fd.Kind())
	}
	return nil
}

// float writes f as protojson does: NaN and the infinities as strings, anything else as a
// number with the fewest digits that read back as the same value.
func (e *encoder) float(f float64, bits int) {
	switch {
	case math.IsNaN(f):
		e.buf.WriteString(`"NaN"`)
	case math.IsInf(f, 1):
		e.buf.WriteString(`"Infinity"`)
	case math.IsInf(f, -1):
		e.buf.WriteString(`"-Infinity"`)
	default:
		e.buf.WriteString(strconv.FormatFloat(f, 'g', -1, bits))
	}
}

// string writes s as a JSON string. Unlike encoding/json, it leaves <, > and & alone.
func (e *encoder) string(s string) {
	const hex = "0123456789abcdef"
	e.buf.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			e.buf.WriteByte('\\')
			e.buf.WriteByte(c)
		case c == '\n':
			e.buf.WriteString(`\n`)
		case c == '\r':
			e.buf.WriteString(`\r`)
		case c == '\t':
			e.buf.WriteString(`\t`)
		case c < 0x20:
			e.buf.WriteString(`\u00`)
			e.buf.WriteByte(hex[c>>4])
			e.buf.WriteByte(hex[c&0xf])
		default:
			e.buf.WriteByte(c)
		}
	}
	e.buf.WriteByte('"')
}

func orRoot(path string) string {
	if path == "" {
		return "input"
	}
	return path
}

// --- decoding ---

func decodeMessage(raw json.RawMessage, m protoreflect.Message, path string) error {
	md := m.Descriptor()
	if protojsonWKTs[md.FullName()] {
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, m.Interface()); err != nil {
			return fmt.Errorf("%s: %w", orRoot(path), err)
		}
		return nil
	}
	if isWrapper(md) {
		fd := md.Fields().Get(0)
		v, err := decodeScalar(raw, fd, path)
		if err != nil {
			return err
		}
		m.Set(fd, v)
		return nil
	}
	obj, err := object(raw, path)
	if err != nil {
		return err
	}
	return decodeFields(obj, m, path)
}

func object(raw json.RawMessage, path string) (map[string]json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, fmt.Errorf("%s: want an object, got %s", orRoot(path), brief(raw))
	}
	return obj, nil
}

// decodeFields reads m's fields from obj. A flattened oneof's member reads its fields from the
// same obj.
func decodeFields(obj map[string]json.RawMessage, m protoreflect.Message, path string) error {
	fds := m.Descriptor().Fields()
	for i := 0; i < fds.Len(); i++ {
		fd := fds.Get(i)
		o := fd.ContainingOneof()
		if o != nil && !o.IsSynthetic() {
			info := infoFor(o)
			if info.flat {
				if o.Fields().Get(0) == fd {
					if err := decodeFlat(obj, m, info, path); err != nil {
						return err
					}
				}
				continue
			}
		}
		raw, ok := lookup(obj, fd)
		if !ok || (isNull(raw) && !acceptsNull(fd)) {
			continue
		}
		fpath := joinPath(path, fd.JSONName())
		if o != nil && !o.IsSynthetic() {
			if set := m.WhichOneof(o); set != nil {
				return fmt.Errorf("%s: oneof %s already has %s set", fpath, o.Name(), set.JSONName())
			}
		}
		if err := decodeField(raw, m, fd, fpath); err != nil {
			return err
		}
	}
	return nil
}

func decodeFlat(obj map[string]json.RawMessage, m protoreflect.Message, info *oneofInfo, path string) error {
	raw, ok := obj[info.discriminator]
	if !ok || isNull(raw) {
		return nil
	}
	dpath := joinPath(path, info.discriminator)
	var variant string
	if err := json.Unmarshal(raw, &variant); err != nil {
		return fmt.Errorf("%s: want a string, got %s", dpath, brief(raw))
	}
	fd, ok := info.byVariant[variant]
	if !ok {
		names := make([]string, 0, len(info.byVariant))
		for v := range info.byVariant {
			names = append(names, strconv.Quote(v))
		}
		sort.Strings(names)
		return fmt.Errorf("%s: unknown variant %q, want one of %s", dpath, variant, strings.Join(names, ", "))
	}
	return decodeFields(obj, m.Mutable(fd).Message(), joinPath(path, fd.JSONName()))
}

func lookup(obj map[string]json.RawMessage, fd protoreflect.FieldDescriptor) (json.RawMessage, bool) {
	if raw, ok := obj[fd.JSONName()]; ok {
		return raw, true
	}
	raw, ok := obj[string(fd.Name())]
	return raw, ok
}

func isNull(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "null" }

// acceptsNull reports whether null is a value for fd rather than its absence, as for a
// google.protobuf.Value field.
func acceptsNull(fd protoreflect.FieldDescriptor) bool {
	if fd.IsList() || fd.IsMap() {
		return false
	}
	return fd.Message() != nil && fd.Message().FullName() == "google.protobuf.Value" ||
		fd.Enum() != nil && fd.Enum().FullName() == "google.protobuf.NullValue"
}

func decodeField(raw json.RawMessage, m protoreflect.Message, fd protoreflect.FieldDescriptor, path string) error {
	switch {
	case fd.IsMap():
		obj, err := object(raw, path)
		if err != nil {
			return err
		}
		mp := m.Mutable(fd).Map()
		for k, vraw := range obj {
			kpath := path + "[" + strconv.Quote(k) + "]"
			key, err := mapKey(k, fd.MapKey(), kpath)
			if err != nil {
				return err
			}
			if fd.MapValue().Message() != nil {
				v := mp.NewValue()
				if err := decodeMessage(vraw, v.Message(), kpath); err != nil {
					return err
				}
				mp.Set(key, v)
				continue
			}
			v, err := decodeScalar(vraw, fd.MapValue(), kpath)
			if err != nil {
				return err
			}
			mp.Set(key, v)
		}
	case fd.IsList():
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return fmt.Errorf("%s: want an array, got %s", orRoot(path), brief(raw))
		}
		list := m.Mutable(fd).List()
		for i, item := range items {
			ipath := fmt.Sprintf("%s[%d]", path, i)
			if fd.Message() != nil {
				v := list.NewElement()
				if err := decodeMessage(item, v.Message(), ipath); err != nil {
					return err
				}
				list.Append(v)
				continue
			}
			v, err := decodeScalar(item, fd, ipath)
			if err != nil {
				return err
			}
			list.Append(v)
		}
	case fd.Message() != nil:
		return decodeMessage(raw, m.Mutable(fd).Message(), path)
	default:
		v, err := decodeScalar(raw, fd, path)
		if err != nil {
			return err
		}
		m.Set(fd, v)
	}
	return nil
}

func mapKey(k string, fd protoreflect.FieldDescriptor, path string) (protoreflect.MapKey, error) {
	if fd.Kind() == protoreflect.StringKind {
		return protoreflect.ValueOfString(k).MapKey(), nil
	}
	quoted, _ := json.Marshal(k)
	v, err := decodeScalar(quoted, fd, path)
	if err != nil {
		return protoreflect.MapKey{}, err
	}
	return v.MapKey(), nil
}

func decodeScalar(raw json.RawMessage, fd protoreflect.FieldDescriptor, path string) (protoreflect.Value, error) {
	bad := func(want string) (protoreflect.Value, error) {
		return protoreflect.Value{}, fmt.Errorf("%s: want %s, got %s", path, want, brief(raw))
	}
	switch fd.Kind() {
	case protoreflect.BoolKind:
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			// A map key arrives as a string.
			var s string
			if json.Unmarshal(raw, &s) == nil && (s == "true" || s == "false") {
				return protoreflect.ValueOfBool(s == "true"), nil
			}
			return bad("a boolean")
		}
		return protoreflect.ValueOfBool(b), nil
	case protoreflect.StringKind:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return bad("a string")
		}
		return protoreflect.ValueOfString(s), nil
	case protoreflect.BytesKind:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return bad("a base64 string")
		}
		b, err := decodeBase64(s)
		if err != nil {
			return bad("a base64 string")
		}
		return protoreflect.ValueOfBytes(b), nil
	case protoreflect.EnumKind:
		if fd.Enum().FullName() == "google.protobuf.NullValue" {
			return protoreflect.ValueOfEnum(0), nil
		}
		var name string
		if json.Unmarshal(raw, &name) == nil {
			if ev := fd.Enum().Values().ByName(protoreflect.Name(name)); ev != nil {
				return protoreflect.ValueOfEnum(ev.Number()), nil
			}
			return bad("a value of " + string(fd.Enum().FullName()))
		}
		n, ok := integer(raw, 32)
		if !ok {
			return bad("a value of " + string(fd.Enum().FullName()))
		}
		return protoreflect.ValueOfEnum(protoreflect.EnumNumber(n)), nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		n, ok := integer(raw, 32)
		if !ok {
			return bad("a 32-bit integer")
		}
		return protoreflect.ValueOfInt32(int32(n)), nil
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		n, ok := integer(raw, 64)
		if !ok {
			return bad("a 64-bit integer")
		}
		return protoreflect.ValueOfInt64(n), nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		n, ok := unsigned(raw, 32)
		if !ok {
			return bad("an unsigned 32-bit integer")
		}
		return protoreflect.ValueOfUint32(uint32(n)), nil
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n, ok := unsigned(raw, 64)
		if !ok {
			return bad("an unsigned 64-bit integer")
		}
		return protoreflect.ValueOfUint64(n), nil
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		bits := 64
		if fd.Kind() == protoreflect.FloatKind {
			bits = 32
		}
		f, ok := float(raw, bits)
		if !ok {
			return bad("a number")
		}
		if bits == 32 {
			return protoreflect.ValueOfFloat32(float32(f)), nil
		}
		return protoreflect.ValueOfFloat64(f), nil
	}
	return protoreflect.Value{}, fmt.Errorf("%s: unsupported kind %v", path, fd.Kind())
}

// numberText returns the text of a JSON number, or of a JSON string holding one, as protojson
// accepts both.
func numberText(raw json.RawMessage) (string, bool) {
	t := string(bytes.TrimSpace(raw))
	if strings.HasPrefix(t, `"`) {
		var s string
		if json.Unmarshal(raw, &s) != nil || s != strings.TrimSpace(s) || s == "" {
			return "", false
		}
		return s, true
	}
	if t == "" || !json.Valid(raw) || t[0] != '-' && (t[0] < '0' || t[0] > '9') {
		return "", false
	}
	return t, true
}

func integer(raw json.RawMessage, bits int) (int64, bool) {
	t, ok := numberText(raw)
	if !ok {
		return 0, false
	}
	if n, err := strconv.ParseInt(t, 10, bits); err == nil {
		return n, true
	}
	// 1e3 and 5.0 are integers too.
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || f != math.Trunc(f) {
		return 0, false
	}
	lim := math.Ldexp(1, bits-1)
	if f < -lim || f >= lim {
		return 0, false
	}
	return int64(f), true
}

func unsigned(raw json.RawMessage, bits int) (uint64, bool) {
	t, ok := numberText(raw)
	if !ok {
		return 0, false
	}
	if n, err := strconv.ParseUint(t, 10, bits); err == nil {
		return n, true
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || f != math.Trunc(f) || f < 0 || f >= math.Ldexp(1, bits) {
		return 0, false
	}
	return uint64(f), true
}

func float(raw json.RawMessage, bits int) (float64, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		switch s {
		case "NaN":
			return math.NaN(), true
		case "Infinity":
			return math.Inf(1), true
		case "-Infinity":
			return math.Inf(-1), true
		}
	}
	t, ok := numberText(raw)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(t, bits)
	if err != nil {
		return 0, false
	}
	return f, true
}

func decodeBase64(s string) ([]byte, error) {
	enc := base64.StdEncoding
	if strings.ContainsAny(s, "-_") {
		enc = base64.URLEncoding
	}
	if len(s)%4 != 0 {
		enc = enc.WithPadding(base64.NoPadding)
	}
	return enc.DecodeString(s)
}

// brief returns raw for an error message, cut to 40 bytes.
func brief(raw json.RawMessage) string {
	t := strings.TrimSpace(string(raw))
	if len(t) > 40 {
		return t[:40] + "..."
	}
	return t
}
