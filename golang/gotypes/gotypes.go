// Package gotypes maps proto fields to the Go types a generator writes for them.
//
// It covers scalars, enums, messages, repeated fields and maps. The caller decides how a
// message-typed field is named, through Options.MessageType, and which well-known messages
// become Go types such as time.Time, through Options.WellKnown.
package gotypes

import (
	"fmt"

	"github.com/panyam/protokit/wellknown"
	"google.golang.org/protobuf/compiler/protogen"
)

// Options says how FieldType names the types it doesn't decide on its own.
type Options struct {
	// EnumPackage qualifies enum type names: "api" turns Status into api.Status. Empty leaves
	// them unqualified. EnumType replaces it when set.
	EnumPackage string

	// EnumType names the Go type of an enum field, a map value included. A generator whose
	// enums come from more than one package sets it to qualify each one. Nil uses EnumPackage.
	EnumType func(*protogen.Enum) string

	// MessageType names the Go type of a message-typed field. FieldType calls it for a map's
	// message value too, and for any other message field that WellKnown doesn't map.
	MessageType func(*protogen.Message) string

	// WellKnown maps messages such as google.protobuf.Timestamp to a Go type, its TargetType.
	// Nil maps none.
	WellKnown *wellknown.Registry
}

// ScalarType returns the Go type for a proto scalar kind, as protoc-gen-go chooses it: "int32"
// for int32, sint32 and sfixed32, "uint64" for uint64 and fixed64, "[]byte" for bytes, and so on.
// Kinds that aren't scalars, such as "message" or "enum", give "interface{}".
func ScalarType(kind string) string {
	switch kind {
	case "string":
		return "string"
	case "int32", "sint32", "sfixed32":
		return "int32"
	case "int64", "sint64", "sfixed64":
		return "int64"
	case "uint32", "fixed32":
		return "uint32"
	case "uint64", "fixed64":
		return "uint64"
	case "bool":
		return "bool"
	case "float":
		return "float32"
	case "double":
		return "float64"
	case "bytes":
		return "[]byte"
	default:
		return "interface{}"
	}
}

// FieldType returns the Go type of field. A map gives map[K]V. Its message value comes from
// MessageType without the WellKnown lookup, so a map of Timestamp stays a map of the
// MessageType name. A repeated field gives []T. A message field gives its
// WellKnown TargetType when it has one, and MessageType's answer otherwise. An enum gives its
// Go name, qualified by EnumPackage.
func FieldType(field *protogen.Field, opts Options) string {
	kind := field.Desc.Kind().String()
	repeated := field.Desc.Cardinality().String() == "repeated"

	if field.Desc.IsMap() {
		key := field.Message.Fields[0]
		value := field.Message.Fields[1]
		var valueType string
		switch value.Desc.Kind().String() {
		case "message":
			valueType = opts.MessageType(value.Message)
		case "enum":
			if value.Enum != nil {
				valueType = enumType(value.Enum, opts)
			} else {
				valueType = ScalarType("enum")
			}
		default:
			valueType = ScalarType(value.Desc.Kind().String())
		}
		return fmt.Sprintf("map[%s]%s", ScalarType(key.Desc.Kind().String()), valueType)
	}

	var elem string
	switch {
	case kind == "enum" && field.Enum != nil:
		elem = enumType(field.Enum, opts)
	case kind == "message":
		if mapping, ok := wellKnown(field.Message, opts); ok {
			elem = mapping.TargetType
		} else {
			elem = opts.MessageType(field.Message)
		}
	default:
		elem = ScalarType(kind)
	}
	if repeated {
		return "[]" + elem
	}
	return elem
}

func enumType(e *protogen.Enum, opts Options) string {
	if opts.EnumType != nil {
		return opts.EnumType(e)
	}
	name := string(e.GoIdent.GoName)
	if opts.EnumPackage != "" {
		return opts.EnumPackage + "." + name
	}
	return name
}

func wellKnown(msg *protogen.Message, opts Options) (wellknown.TypeMapping, bool) {
	if opts.WellKnown == nil || msg == nil {
		return wellknown.TypeMapping{}, false
	}
	return opts.WellKnown.GetByMessage(msg)
}
