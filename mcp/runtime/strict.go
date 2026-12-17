package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Profile says how StrictSchemas rewrites a tool's input schema for one model provider's
// strict mode. OpenAI, Anthropic and Gemini are the profiles. Each follows that provider's
// documented schema rules.
type Profile struct {
	// Name goes in each rewritten tool's _meta, under [ProfileMetaKey].
	Name string

	keepRefs      bool            // keep $ref and $defs; otherwise expand them
	maxDepth      int             // when expanding, deeper recursion becomes a JSON string
	closeObjects  bool            // every object gets additionalProperties: false
	dropAdditProp bool            // remove additionalProperties altogether
	allRequired   bool            // list every property in required, optional ones nullable
	openAPINull   bool            // write optional as nullable: true, not a type array
	drop          map[string]bool // keywords the provider rejects
	maxMinItems   float64         // largest minItems the provider accepts; 0 accepts any
	formats       map[string]bool // formats the provider accepts; nil accepts any
}

// ProfileMetaKey is the _meta key that names the profile a tool's schema follows.
const ProfileMetaKey = "io.protokit/schemaProfile"

func set(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// The profiles. Each one's rules come from the provider's documentation, as cited in
// mcp/README.md.
var (
	// OpenAI follows structured outputs' strict mode: every object closed, every property
	// required, optional ones nullable. It keeps $ref and recursion.
	OpenAI = Profile{
		Name:         "openai-strict",
		keepRefs:     true,
		closeObjects: true,
		allRequired:  true,
		drop:         set("uniqueItems", "minProperties", "maxProperties", "const", "propertyNames", "contentEncoding"),
		formats:      set("date-time", "time", "date", "duration", "email", "hostname", "ipv4", "ipv6", "uuid"),
	}
	// Anthropic follows strict tool use: objects closed, no recursion, and no numeric bounds,
	// length limits or item counts past minItems 0 or 1.
	Anthropic = Profile{
		Name:         "anthropic-strict",
		maxDepth:     3,
		closeObjects: true,
		drop: set("minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf",
			"minLength", "maxLength", "maxItems", "uniqueItems", "minProperties", "maxProperties",
			"propertyNames", "contentEncoding"),
		maxMinItems: 1,
		formats:     set("date-time", "time", "date", "duration", "email", "hostname", "uri", "ipv4", "ipv6", "uuid"),
	}
	// Gemini follows the Gemini API's Schema object, a subset of OpenAPI 3.0: no $ref, no
	// additionalProperties, nullable in place of type arrays.
	Gemini = Profile{
		Name:          "gemini",
		maxDepth:      3,
		dropAdditProp: true,
		openAPINull:   true,
		drop:          set("const", "exclusiveMinimum", "exclusiveMaximum", "uniqueItems", "propertyNames", "contentEncoding"),
	}
)

// StrictSchemas rewrites each generated tool's input schema to profile, tags the tool's _meta
// with the profile's name, and reads arguments in either shape on each call. Tools without an
// Input descriptor, such as hand-written ones, are left alone. Output schemas don't change:
// strict modes constrain what the model sends, not what a tool returns.
func StrictSchemas(profile Profile) Option {
	return func(o *options) { o.profile = &profile }
}

// strictTool returns t with its input schema rewritten to p and its handler wrapped to accept
// strict arguments.
func strictTool(t Tool, p *Profile) (Tool, error) {
	if t.Input == nil || len(t.InputSchema) == 0 {
		return t, nil
	}
	var schema map[string]any
	if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
		return t, fmt.Errorf("strict schema for %s: %w", t.Name, err)
	}
	out, err := json.Marshal(p.rewrite(schema, t.Input))
	if err != nil {
		return t, fmt.Errorf("strict schema for %s: %w", t.Name, err)
	}
	t.InputSchema = out
	meta := map[string]any{}
	for k, v := range t.Meta {
		meta[k] = v
	}
	meta[ProfileMetaKey] = p.Name
	t.Meta = meta
	handler, md := t.Handler, t.Input
	t.Handler = func(ctx context.Context, args json.RawMessage) (ToolResult, error) {
		normal, err := NormalizeArgs(args, md)
		if err != nil {
			return ErrorResult(err.Error()), nil
		}
		return handler(ctx, normal)
	}
	return t, nil
}

// rewriter walks one schema with its message descriptor.
type rewriter struct {
	p    *Profile
	root map[string]any // the original schema, for "#"
	defs map[string]any // the original $defs
}

func (p *Profile) rewrite(schema map[string]any, md protoreflect.MessageDescriptor) map[string]any {
	r := &rewriter{p: p, root: schema}
	r.defs, _ = schema["$defs"].(map[string]any)
	out := r.message(schema, md, 0)
	if p.keepRefs && r.defs != nil {
		defs := map[string]any{}
		for name, d := range r.defs {
			dm, _ := d.(map[string]any)
			defs[name] = r.message(dm, r.lookup(md, name), 0)
		}
		out["$defs"] = defs
	} else {
		delete(out, "$defs")
	}
	return out
}

// lookup finds the descriptor of a $defs entry, named by full name, below md.
func (r *rewriter) lookup(md protoreflect.MessageDescriptor, name string) protoreflect.MessageDescriptor {
	seen := map[protoreflect.FullName]bool{}
	var walk func(protoreflect.MessageDescriptor) protoreflect.MessageDescriptor
	walk = func(m protoreflect.MessageDescriptor) protoreflect.MessageDescriptor {
		if string(m.FullName()) == name {
			return m
		}
		if seen[m.FullName()] {
			return nil
		}
		seen[m.FullName()] = true
		for i := 0; i < m.Fields().Len(); i++ {
			f := m.Fields().Get(i)
			if f.IsMap() {
				f = f.MapValue()
			}
			if f.Message() != nil {
				if found := walk(f.Message()); found != nil {
					return found
				}
			}
		}
		return nil
	}
	return walk(md)
}

// message rewrites an object schema for md. depth counts expanded $ref levels.
func (r *rewriter) message(schema map[string]any, md protoreflect.MessageDescriptor, depth int) map[string]any {
	out := r.keywords(schema)
	props, _ := schema["properties"].(map[string]any)
	required := map[string]bool{}
	if req, ok := schema["required"].([]any); ok {
		for _, n := range req {
			if s, ok := n.(string); ok {
				required[s] = true
			}
		}
	}
	newProps := map[string]any{}
	var names []string
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		name := string(fd.Name())
		ps, ok := props[name].(map[string]any)
		if !ok {
			continue
		}
		prop := r.field(ps, fd, depth)
		if r.p.allRequired && !required[name] {
			prop = r.nullable(prop)
		} else if r.p.openAPINull && !required[name] {
			prop["nullable"] = true
		}
		newProps[name] = prop
		names = append(names, name)
	}
	out["type"] = "object"
	out["properties"] = newProps
	if r.p.allRequired {
		if len(names) > 0 {
			out["required"] = names
		}
	} else if len(required) > 0 {
		var req []string
		for _, n := range names {
			if required[n] {
				req = append(req, n)
			}
		}
		out["required"] = req
	}
	r.closeObject(out)
	return out
}

func (r *rewriter) closeObject(out map[string]any) {
	switch {
	case r.p.dropAdditProp:
		delete(out, "additionalProperties")
	case r.p.closeObjects:
		out["additionalProperties"] = false
	}
}

// field rewrites one property's schema.
func (r *rewriter) field(schema map[string]any, fd protoreflect.FieldDescriptor, depth int) map[string]any {
	switch {
	case fd.IsMap():
		value, _ := schema["additionalProperties"].(map[string]any)
		entry := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"key":   map[string]any{"type": "string"},
				"value": r.value(value, fd.MapValue(), depth),
			},
			"required": []string{"key", "value"},
		}
		r.closeObject(entry)
		out := r.keywords(schema)
		delete(out, "additionalProperties")
		delete(out, "propertyNames")
		out["type"] = "array"
		out["items"] = entry
		addNote(out, "Entries of a map, as {key, value} objects.")
		return out
	case fd.IsList():
		out := r.keywords(schema)
		items, _ := schema["items"].(map[string]any)
		out["items"] = r.value(items, fd, depth)
		return out
	default:
		return r.value(schema, fd, depth)
	}
}

// value rewrites the schema of one value of fd: a scalar, enum or message.
func (r *rewriter) value(schema map[string]any, fd protoreflect.FieldDescriptor, depth int) map[string]any {
	if schema == nil {
		schema = map[string]any{}
	}
	if fd.Kind() != protoreflect.MessageKind && fd.Kind() != protoreflect.GroupKind {
		return r.keywords(schema)
	}
	md := fd.Message()
	switch md.FullName() {
	case "google.protobuf.Struct", "google.protobuf.Value", "google.protobuf.ListValue":
		out := map[string]any{"type": "string"}
		if d, ok := schema["description"].(string); ok {
			out["description"] = d
		}
		addNote(out, fmt.Sprintf("A JSON-encoded %s.", jsonKind(md.FullName())))
		return out
	}
	if ref, ok := schema["$ref"].(string); ok {
		if r.p.keepRefs {
			out := map[string]any{"$ref": ref}
			if d, ok := schema["description"].(string); ok {
				out["description"] = d
			}
			return out
		}
		if depth >= r.p.maxDepth {
			out := map[string]any{"type": "string"}
			if d, ok := schema["description"].(string); ok {
				out["description"] = d
			}
			addNote(out, fmt.Sprintf("A JSON-encoded %s object; nesting stops here.", md.Name()))
			return out
		}
		target := r.root
		if ref != "#" {
			target, _ = r.defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
		}
		out := r.message(target, md, depth+1)
		if d, ok := schema["description"].(string); ok {
			out["description"] = d
		}
		return out
	}
	if _, isObject := schema["properties"]; isObject {
		return r.message(schema, md, depth)
	}
	return r.keywords(schema) // a well-known type written as a scalar
}

// keywords copies schema's own keywords, without the ones the profile rejects. It restates
// each dropped constraint in the description, so the model still sees it.
func (r *rewriter) keywords(schema map[string]any) map[string]any {
	out := map[string]any{}
	var notes []string
	for k, v := range schema {
		switch k {
		case "properties", "items", "$defs", "required":
			continue
		case "format":
			if f, _ := v.(string); r.p.formats != nil && !r.p.formats[f] {
				continue
			}
		case "minItems":
			if n, ok := v.(float64); ok && r.p.maxMinItems > 0 && n > r.p.maxMinItems {
				notes = append(notes, fmt.Sprintf("minItems %v", v))
				continue
			}
		}
		if r.p.drop[k] {
			notes = append(notes, fmt.Sprintf("%s %v", k, v))
			continue
		}
		out[k] = v
	}
	if t, ok := out["type"].([]any); ok && r.p.openAPINull {
		// Gemini takes one type: a nullable wrapper's ["string","null"] becomes nullable.
		for _, x := range t {
			if s, _ := x.(string); s != "null" {
				out["type"] = s
			} else {
				out["nullable"] = true
			}
		}
	}
	if len(notes) > 0 {
		sort.Strings(notes)
		addNote(out, "Constraints: "+strings.Join(notes, ", ")+".")
	}
	return out
}

// nullable lets prop also be null, for a property strict mode forces into required.
func (r *rewriter) nullable(prop map[string]any) map[string]any {
	switch t := prop["type"].(type) {
	case string:
		prop["type"] = []any{t, "null"}
		if e, ok := prop["enum"].([]any); ok {
			prop["enum"] = append(e, nil)
		}
		return prop
	case []any:
		for _, x := range t {
			if x == "null" {
				return prop
			}
		}
		prop["type"] = append(t, "null")
		return prop
	}
	out := map[string]any{"anyOf": []any{prop, map[string]any{"type": "null"}}}
	if d, ok := prop["description"]; ok {
		out["description"] = d
	}
	return out
}

// addNote appends a sentence to schema's description, ending the existing text with a full
// stop first.
func addNote(schema map[string]any, note string) {
	d, _ := schema["description"].(string)
	d = strings.TrimSpace(d)
	switch {
	case d == "":
		schema["description"] = note
	case strings.HasSuffix(d, ".") || strings.HasSuffix(d, "!") || strings.HasSuffix(d, "?"):
		schema["description"] = d + " " + note
	default:
		schema["description"] = d + ". " + note
	}
}

func jsonKind(n protoreflect.FullName) string {
	switch n {
	case "google.protobuf.Struct":
		return "JSON object"
	case "google.protobuf.ListValue":
		return "JSON array"
	}
	return "JSON value"
}
