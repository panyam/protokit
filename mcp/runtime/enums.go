package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// checkEnums returns an error for the first enum value in data that msg's enum doesn't
// declare: a name with no value, or a number with no name. protojson drops unknown names
// when it discards unknown fields, and keeps unknown numbers, so a model's typo would reach
// the handler as the default (panyam/protokit#55). Unknown fields stay ignored.
//
// It runs after protojson accepts data, so a syntax or type error keeps protojson's message.
func checkEnums(data []byte, md protoreflect.MessageDescriptor) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	return checkMessage(v, md, "")
}

// ownJSON lists the well-known types with a JSON form of their own. Their contents are not
// field names, so the check stops at them. Any's payload is left to protojson too.
var ownJSON = map[protoreflect.FullName]bool{
	"google.protobuf.Any":       true,
	"google.protobuf.Struct":    true,
	"google.protobuf.Value":     true,
	"google.protobuf.ListValue": true,
	"google.protobuf.Timestamp": true,
	"google.protobuf.Duration":  true,
	"google.protobuf.FieldMask": true,
}

func checkMessage(v any, md protoreflect.MessageDescriptor, prefix string) error {
	obj, ok := v.(map[string]any)
	if !ok || ownJSON[md.FullName()] {
		return nil
	}
	fields := md.Fields()
	for key, val := range obj {
		fd := fields.ByJSONName(key)
		if fd == nil {
			fd = fields.ByName(protoreflect.Name(key))
		}
		if fd == nil {
			continue
		}
		path := prefix + string(fd.Name())
		var err error
		switch {
		case fd.IsMap():
			entries, _ := val.(map[string]any)
			for k, e := range entries {
				if err = checkValue(fd.MapValue(), e, path+"["+k+"]"); err != nil {
					break
				}
			}
		case fd.IsList():
			items, _ := val.([]any)
			for i, e := range items {
				if err = checkValue(fd, e, path+"["+strconv.Itoa(i)+"]"); err != nil {
					break
				}
			}
		default:
			err = checkValue(fd, val, path)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func checkValue(fd protoreflect.FieldDescriptor, v any, path string) error {
	if v == nil {
		return nil
	}
	if md := fd.Message(); md != nil {
		return checkMessage(v, md, path+".")
	}
	ed := fd.Enum()
	if ed == nil || ed.FullName() == "google.protobuf.NullValue" {
		return nil
	}
	values := ed.Values()
	switch x := v.(type) {
	case string:
		if values.ByName(protoreflect.Name(x)) == nil {
			return fmt.Errorf("invalid value %q for enum field %s: want one of %s", x, path, enumNames(values))
		}
	case json.Number:
		n, err := strconv.ParseInt(string(x), 10, 32)
		if err == nil && values.ByNumber(protoreflect.EnumNumber(n)) == nil {
			return fmt.Errorf("invalid value %s for enum field %s: want one of %s", x, path, enumNames(values))
		}
	}
	return nil
}

// enumNames lists an enum's names for an error message, up to 20 of them.
func enumNames(values protoreflect.EnumValueDescriptors) string {
	const limit = 20
	names := make([]string, 0, min(values.Len(), limit))
	for i := 0; i < values.Len() && i < limit; i++ {
		names = append(names, string(values.Get(i).Name()))
	}
	if values.Len() > limit {
		names = append(names, "...")
	}
	return strings.Join(names, ", ")
}
