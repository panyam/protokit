package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// NormalizeArgs turns tool arguments sent in any strict profile's shape into the JSON protojson
// reads, guided by the request descriptor md:
//
//   - a map sent as [{"key": k, "value": v}] becomes {k: v};
//   - a Struct, Value or ListValue sent as a JSON string becomes the value it encodes;
//   - a message sent as a JSON string, past a profile's nesting limit, becomes that object.
//
// Arguments already in protojson's shape pass through, so a client may send either form. For
// a message with no map, Struct, Value, ListValue or recursion below it, NormalizeArgs returns
// args untouched without decoding them.
func NormalizeArgs(args json.RawMessage, md protoreflect.MessageDescriptor) (json.RawMessage, error) {
	if len(args) == 0 || md == nil || !needsNormalizing(md) {
		return args, nil
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("arguments: %w", err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return args, nil
	}
	normalizeMessage(obj, md)
	return json.Marshal(obj)
}

func normalizeMessage(obj map[string]any, md protoreflect.MessageDescriptor) {
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		for _, key := range []string{string(fd.Name()), fd.JSONName()} {
			v, ok := obj[key]
			if !ok || v == nil {
				continue
			}
			obj[key] = normalizeField(v, fd)
		}
	}
}

func normalizeField(v any, fd protoreflect.FieldDescriptor) any {
	switch {
	case fd.IsMap():
		if entries, ok := v.([]any); ok {
			m := map[string]any{}
			for _, e := range entries {
				if pair, ok := e.(map[string]any); ok {
					m[fmt.Sprint(pair["key"])] = pair["value"]
				}
			}
			v = m
		}
		if m, ok := v.(map[string]any); ok {
			for k, x := range m {
				if x != nil {
					m[k] = normalizeValue(x, fd.MapValue())
				}
			}
		}
		return v
	case fd.IsList():
		if s, ok := v.(string); ok && fd.Message() != nil && !isScalarWKT(fd.Message().FullName()) {
			v = decodeOr(s, v) // a whole list sent as one JSON string
		}
		if list, ok := v.([]any); ok {
			for i, x := range list {
				if x != nil {
					list[i] = normalizeValue(x, fd)
				}
			}
		}
		return v
	}
	return normalizeValue(v, fd)
}

func normalizeValue(v any, fd protoreflect.FieldDescriptor) any {
	if fd.Kind() != protoreflect.MessageKind && fd.Kind() != protoreflect.GroupKind {
		return v
	}
	md := fd.Message()
	s, isString := v.(string)
	switch md.FullName() {
	case "google.protobuf.Struct", "google.protobuf.ListValue":
		if isString {
			return decodeOr(s, v)
		}
		return v
	case "google.protobuf.Value":
		// A Value may really be a string. Only text that parses as JSON was encoded.
		if isString {
			return decodeOr(s, v)
		}
		return v
	}
	if isString {
		if isScalarWKT(md.FullName()) {
			return v
		}
		v = decodeOr(s, v)
	}
	if obj, ok := v.(map[string]any); ok {
		normalizeMessage(obj, md)
	}
	return v
}

func decodeOr(s string, fallback any) any {
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil || dec.More() {
		return fallback
	}
	return out
}

// isScalarWKT reports the well-known types protojson writes as a JSON string or number.
func isScalarWKT(n protoreflect.FullName) bool {
	switch n {
	case "google.protobuf.Timestamp", "google.protobuf.Duration", "google.protobuf.FieldMask",
		"google.protobuf.StringValue", "google.protobuf.BytesValue", "google.protobuf.Int64Value",
		"google.protobuf.UInt64Value", "google.protobuf.Int32Value", "google.protobuf.UInt32Value",
		"google.protobuf.DoubleValue", "google.protobuf.FloatValue", "google.protobuf.BoolValue",
		"google.protobuf.Empty", "google.protobuf.Any":
		return true
	}
	return false
}

var needsCache sync.Map // protoreflect.FullName -> bool

// needsNormalizing reports whether a strict profile can change the shape of md's arguments:
// md has a map, a Struct, Value or ListValue, or a recursive message below it. The answer is
// cached per message.
func needsNormalizing(md protoreflect.MessageDescriptor) bool {
	if v, ok := needsCache.Load(md.FullName()); ok {
		return v.(bool)
	}
	need := scanNeeds(md, map[protoreflect.FullName]bool{})
	needsCache.Store(md.FullName(), need)
	return need
}

func scanNeeds(md protoreflect.MessageDescriptor, stack map[protoreflect.FullName]bool) bool {
	if stack[md.FullName()] {
		return true // recursion: a profile may cut it to a string
	}
	stack[md.FullName()] = true
	defer delete(stack, md.FullName())
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		if fd.IsMap() {
			return true
		}
		if fd.Message() == nil {
			continue
		}
		switch fd.Message().FullName() {
		case "google.protobuf.Struct", "google.protobuf.Value", "google.protobuf.ListValue":
			return true
		}
		if !isScalarWKT(fd.Message().FullName()) && scanNeeds(fd.Message(), stack) {
			return true
		}
	}
	return false
}
