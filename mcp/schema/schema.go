// Package schema converts protobuf message descriptors into JSON Schema (2020-12)
// representations suitable for MCP tool InputSchema and OutputSchema fields.
//
// A model sees only the schema, never the proto, so the schema carries what the proto says
// about each field:
//
//   - A field's leading comment becomes its description, when the descriptor has source info.
//     protoc passes it to plugins. Descriptors compiled into Go binaries drop it.
//   - buf.validate rules become JSON Schema keywords: minLength, pattern, format, minimum,
//     enum and the rest (see rules.go).
//   - A field is required only when buf.validate says required or google.api.field_behavior
//     says REQUIRED. A proto3 scalar is optional otherwise, since it has a zero value.
//   - A oneof's fields stay flat properties, as protojson reads them. Each says which others
//     it excludes. protojson rejects two members of one oneof.
//   - A recursive message is described once in $defs and referenced with $ref. A reference
//     to the root message is "#".
package schema

import (
	"fmt"
	"sort"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// FromMessage converts a protobuf message descriptor into a JSON Schema map.
// The returned map is suitable for use as InputSchema or OutputSchema in MCP tool definitions.
func FromMessage(md protoreflect.MessageDescriptor) map[string]any {
	b := &builder{
		root:  md.FullName(),
		stack: map[protoreflect.FullName]bool{},
		defs:  map[protoreflect.FullName]map[string]any{},
		descs: map[protoreflect.FullName]protoreflect.MessageDescriptor{},
	}
	out := b.message(md, 0)
	// Building one def can register another, so loop until every def is built.
	for i := 0; i < len(b.order); i++ {
		name := b.order[i]
		b.defs[name] = b.message(b.descs[name], 0)
	}
	if len(b.defs) > 0 {
		defs := map[string]any{}
		for name, d := range b.defs {
			defs[string(name)] = d
		}
		out["$defs"] = defs
	}
	return out
}

// builder holds the state of one FromMessage call.
type builder struct {
	root  protoreflect.FullName
	stack map[protoreflect.FullName]bool // messages being built, outermost first
	defs  map[protoreflect.FullName]map[string]any
	descs map[protoreflect.FullName]protoreflect.MessageDescriptor
	order []protoreflect.FullName // defs in the order they were found
}

// message returns md's schema, or a $ref when md is already being built. depth is 0 for a
// message built at the top: the root, or a def.
func (b *builder) message(md protoreflect.MessageDescriptor, depth int) map[string]any {
	name := md.FullName()
	if depth > 0 && name == b.root {
		return map[string]any{"$ref": "#"}
	}
	if _, isDef := b.defs[name]; isDef && depth > 0 {
		return map[string]any{"$ref": "#/$defs/" + string(name)}
	}
	if b.stack[name] {
		b.defs[name] = nil
		b.descs[name] = md
		b.order = append(b.order, name)
		return map[string]any{"$ref": "#/$defs/" + string(name)}
	}
	b.stack[name] = true
	defer delete(b.stack, name)

	properties := map[string]any{}
	var required []string
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		name := string(fd.Name())
		prop := b.field(fd, depth+1)
		if oneof := fd.ContainingOneof(); oneof != nil && !oneof.IsSynthetic() {
			addDescription(prop, oneofNote(oneof, fd))
		}
		properties[name] = prop
		if isRequired(fd) {
			required = append(required, name)
		}
	}

	result := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		result["required"] = required
	}
	return result
}

// oneofNote tells a model which fields a oneof member excludes. The schema can't say it
// without a combinator, and some providers reject combinators.
func oneofNote(oneof protoreflect.OneofDescriptor, fd protoreflect.FieldDescriptor) string {
	var others []string
	for i := 0; i < oneof.Fields().Len(); i++ {
		if f := oneof.Fields().Get(i); f != fd {
			others = append(others, string(f.Name()))
		}
	}
	sort.Strings(others)
	if oneofRequired(oneof) {
		return fmt.Sprintf("One of %s: set exactly one of %s and %s.", oneof.Name(), fd.Name(), strings.Join(others, ", "))
	}
	return fmt.Sprintf("One of %s: set at most one of %s and %s.", oneof.Name(), fd.Name(), strings.Join(others, ", "))
}

// addDescription appends text to schema's description.
func addDescription(schema map[string]any, text string) {
	if text == "" {
		return
	}
	if d, ok := schema["description"].(string); ok && d != "" {
		schema["description"] = d + " " + text
		return
	}
	schema["description"] = text
}

// comment returns d's leading comment, or its trailing one, cleaned. It is empty when the
// descriptor has no source info.
func comment(d protoreflect.Descriptor) string {
	loc := d.ParentFile().SourceLocations().ByDescriptor(d)
	text := loc.LeadingComments
	if strings.TrimSpace(text) == "" {
		text = loc.TrailingComments
	}
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "buf:lint:") || strings.HasPrefix(line, "@ignore") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, " ")
}

// field returns the JSON Schema for one field: its type, then its comment and buf.validate
// rules.
func (b *builder) field(fd protoreflect.FieldDescriptor, depth int) map[string]any {
	var schema map[string]any
	switch {
	case fd.IsMap():
		schema = b.mapSchema(fd, depth)
	case fd.IsList():
		schema = map[string]any{"type": "array", "items": b.value(fd, depth)}
	default:
		schema = b.value(fd, depth)
	}
	addDescription(schema, comment(fd))
	applyRules(schema, fd)
	return schema
}

// mapSchema handles proto map<K,V> fields.
func (b *builder) mapSchema(fd protoreflect.FieldDescriptor, depth int) map[string]any {
	keyFd := fd.MapKey()
	valFd := fd.MapValue()

	result := map[string]any{
		"type":                 "object",
		"additionalProperties": b.value(valFd, depth),
	}

	// Add key type constraints for non-string keys.
	if keyConstraints := keyTypeConstraints(keyFd); keyConstraints != nil {
		result["propertyNames"] = keyConstraints
	}
	return result
}

// keyTypeConstraints returns JSON Schema constraints for map key types.
// Proto maps only allow integral types, strings, and bools as keys.
func keyTypeConstraints(fd protoreflect.FieldDescriptor) map[string]any {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return map[string]any{
			"type": "string",
			"enum": []string{"true", "false"},
		}
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return map[string]any{
			"type":    "string",
			"pattern": `^-?(0|[1-9]\d*)$`,
		}
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return map[string]any{
			"type":    "string",
			"pattern": `^(0|[1-9]\d*)$`,
		}
	default:
		return nil // string keys need no extra constraints
	}
}

// value returns the JSON Schema for a field's value type, without list or map wrappers.
func (b *builder) value(fd protoreflect.FieldDescriptor, depth int) map[string]any {
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return b.messageKind(fd, depth)
	case protoreflect.EnumKind:
		return enumSchema(fd)
	default:
		return scalarSchema(fd.Kind())
	}
}

// scalarSchema maps proto scalar kinds to JSON Schema types.
func scalarSchema(kind protoreflect.Kind) map[string]any {
	switch kind {
	case protoreflect.BoolKind:
		return map[string]any{"type": "boolean"}
	case protoreflect.StringKind:
		return map[string]any{"type": "string"}
	case protoreflect.BytesKind:
		return map[string]any{"type": "string", "contentEncoding": "base64"}
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return map[string]any{"type": "integer"}
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		// 64-bit integers are encoded as strings in JSON to avoid precision loss.
		return map[string]any{"type": "string", "format": "int64"}
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return map[string]any{"type": "number"}
	default:
		return map[string]any{"type": "string"}
	}
}

// enumSchema converts a proto enum to a JSON Schema string with enum values.
func enumSchema(fd protoreflect.FieldDescriptor) map[string]any {
	var values []string
	enumDesc := fd.Enum()
	for i := 0; i < enumDesc.Values().Len(); i++ {
		values = append(values, string(enumDesc.Values().Get(i).Name()))
	}
	return map[string]any{
		"type": "string",
		"enum": values,
	}
}

// messageKind handles proto message types, with special cases for well-known types.
func (b *builder) messageKind(fd protoreflect.FieldDescriptor, depth int) map[string]any {
	fullName := string(fd.Message().FullName())

	switch fullName {
	// Temporal types
	case "google.protobuf.Timestamp":
		return map[string]any{"type": "string", "format": "date-time"}
	case "google.protobuf.Duration":
		return map[string]any{"type": "string", "pattern": `^-?[0-9]+(\.[0-9]+)?s$`}

	// Dynamic types
	case "google.protobuf.Struct":
		return map[string]any{"type": "object", "additionalProperties": true}
	case "google.protobuf.Value":
		return map[string]any{"description": "Any JSON value"}
	case "google.protobuf.ListValue":
		return map[string]any{"type": "array", "items": map[string]any{}}
	case "google.protobuf.Any":
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"@type": map[string]any{"type": "string"},
			},
			"required": []string{"@type"},
		}
	case "google.protobuf.FieldMask":
		return map[string]any{"type": "string"}

	// Wrapper types — nullable scalars
	case "google.protobuf.DoubleValue", "google.protobuf.FloatValue":
		return map[string]any{"type": []string{"number", "null"}}
	case "google.protobuf.Int32Value", "google.protobuf.UInt32Value":
		return map[string]any{"type": []string{"integer", "null"}}
	case "google.protobuf.Int64Value", "google.protobuf.UInt64Value":
		return map[string]any{"type": []string{"string", "null"}, "format": "int64"}
	case "google.protobuf.StringValue":
		return map[string]any{"type": []string{"string", "null"}}
	case "google.protobuf.BoolValue":
		return map[string]any{"type": []string{"boolean", "null"}}
	case "google.protobuf.BytesValue":
		return map[string]any{"type": []string{"string", "null"}, "contentEncoding": "base64"}

	// Regular nested message — recurse.
	default:
		return b.message(fd.Message(), depth)
	}
}

// isRequired reports whether the proto marks fd required: buf.validate's required, or
// google.api.field_behavior REQUIRED. A proto3 field has a zero value, so nothing else makes
// it required.
func isRequired(fd protoreflect.FieldDescriptor) bool {
	return validateRequired(fd) || fieldBehaviorRequired(fd)
}
