package runtime

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/panyam/protokit/fields"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Default protojson options used by generated code.
var (
	unmarshalOpts = protojson.UnmarshalOptions{DiscardUnknown: true}
	marshalOpts   = protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true}
)

// TextResult returns a tool result with one text item.
func TextResult(text string) ToolResult {
	return ToolResult{Content: []Content{{Type: "text", Text: text}}}
}

// ErrorResult returns a tool result with one text item, marked as an error.
func ErrorResult(text string) ToolResult {
	return ToolResult{Content: []Content{{Type: "text", Text: text}}, IsError: true}
}

// BindProto unmarshals tool arguments into msg with protojson. Empty or null arguments leave
// msg at its zero value. Unknown fields are dropped. An enum name or number msg's enum doesn't
// declare is an error, so a model's typo doesn't reach the handler as the default.
func BindProto(args json.RawMessage, msg proto.Message) error {
	if len(args) == 0 || string(args) == "null" {
		return nil
	}
	return bindJSON(args, msg)
}

// bindJSON unmarshals data into msg with protojson, then checks its enum values.
func bindJSON(data []byte, msg proto.Message) error {
	if err := unmarshalOpts.Unmarshal(data, msg); err != nil {
		return err
	}
	return checkEnums(data, msg.ProtoReflect().Descriptor())
}

// ProtoTextResult returns msg as protojson in one text item. A marshal failure becomes an
// error result rather than an error.
func ProtoTextResult(msg proto.Message) (ToolResult, error) {
	data, err := marshalOpts.Marshal(msg)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to marshal response: %v", err)), nil
	}
	return TextResult(string(data)), nil
}

// ProtoStructuredResult returns msg as structured content, with the same JSON as text.
func ProtoStructuredResult(msg proto.Message) (ToolResult, error) {
	data, err := marshalOpts.Marshal(msg)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to marshal response: %v", err)), nil
	}
	var structured any
	if err := json.Unmarshal(data, &structured); err != nil {
		return ErrorResult(fmt.Sprintf("failed to parse response: %v", err)), nil
	}
	return ToolResult{Content: []Content{{Type: "text", Text: string(data)}}, StructuredContent: structured}, nil
}

// ProtoSummaryStructuredResult returns msg as structured content, with summaryTemplate
// rendered as the text. Each {field_name} in the template becomes that top-level field's
// value. A placeholder with no matching field stays as written.
func ProtoSummaryStructuredResult(msg proto.Message, summaryTemplate string) (ToolResult, error) {
	data, err := marshalOpts.Marshal(msg)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to marshal response: %v", err)), nil
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		return ErrorResult(fmt.Sprintf("failed to parse response: %v", err)), nil
	}
	summary := renderSummary(summaryTemplate, fields)
	return ToolResult{Content: []Content{{Type: "text", Text: summary}}, StructuredContent: fields}, nil
}

func renderSummary(tmpl string, fields map[string]any) string {
	result := tmpl
	for key, val := range fields {
		result = strings.ReplaceAll(result, "{"+key+"}", fmt.Sprintf("%v", val))
	}
	return result
}

// ProtoResourceResult returns msg as the one item of a resources/read result.
//
// An application/json resource gets msg as protojson. Any other MIME type gets the raw string
// when msg has exactly one populated field and it is a non-empty string, so an HTML resource
// returns the HTML rather than {"content":"..."}. Otherwise it falls back to protojson.
func ProtoResourceResult(msg proto.Message, uri, mimeType string) (ResourceResult, error) {
	var text string
	if mimeType != "application/json" {
		if raw, ok := extractSingleStringField(msg); ok {
			text = raw
		}
	}
	if text == "" {
		data, err := marshalOpts.Marshal(msg)
		if err != nil {
			return ResourceResult{}, fmt.Errorf("failed to marshal resource: %w", err)
		}
		text = string(data)
	}
	return ResourceResult{Contents: []ResourceContent{{URI: uri, MimeType: mimeType, Text: text}}}, nil
}

func extractSingleStringField(msg proto.Message) (string, bool) {
	var result string
	var total int
	var isString bool
	msg.ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		total++
		if fd.Kind() == protoreflect.StringKind {
			result = v.String()
			isString = true
		}
		return true
	})
	if total == 1 && isString && result != "" {
		return result, true
	}
	return "", false
}

// ProtoPromptResult returns msg as protojson in one assistant text message.
func ProtoPromptResult(msg proto.Message) (PromptResult, error) {
	data, err := marshalOpts.Marshal(msg)
	if err != nil {
		return PromptResult{}, fmt.Errorf("failed to marshal prompt response: %w", err)
	}
	return PromptResult{Messages: []PromptMessage{{Role: "assistant", Content: Content{Type: "text", Text: string(data)}}}}, nil
}

// BindPromptArgs unmarshals prompt arguments into msg as BindProto does: unknown fields are
// dropped, and unknown enum values are an error.
func BindPromptArgs(args map[string]any, msg proto.Message) error {
	if len(args) == 0 {
		return nil
	}
	data, err := json.Marshal(args)
	if err != nil {
		return fmt.Errorf("marshal prompt args: %w", err)
	}
	return bindJSON(data, msg)
}

// BindParams sets msg's fields from URI template parameters. A key is a field path, dotted for
// nested fields ("pos.q"), and each value is converted to the field's type.
func BindParams(params map[string]string, msg proto.Message) error {
	return fields.PopulateFromMap(msg, params)
}

// BindElicitResult unmarshals an accepted elicitation's content into a new T as BindProto
// does. Empty content returns a zero T.
func BindElicitResult[T any, PT interface {
	*T
	proto.Message
}](content map[string]any) (PT, error) {
	msg := PT(new(T))
	if len(content) == 0 {
		return msg, nil
	}
	data, err := json.Marshal(content)
	if err != nil {
		return nil, fmt.Errorf("marshal elicit content: %w", err)
	}
	if err := bindJSON(data, msg); err != nil {
		return nil, err
	}
	return msg, nil
}
