// Package graph relates the messages a generator reads to the messages it generates from them.
//
// A generator such as dal reads a source message (library.v1.Book) and a target message that
// describes what to generate for it (library.v1.BookGorm). Index records those pairs, so the
// generator can find the target for a nested source message, name the struct it generates,
// check whether a converter between two types exists, and find referenced messages that have
// no target.
package graph

import (
	"sort"

	"google.golang.org/protobuf/compiler/protogen"
)

// Pair links a source message to the target message generated from it.
// Source is nil for a target that stands alone.
type Pair struct {
	Source *protogen.Message
	Target *protogen.Message
}

// StructNameFunc names the Go struct generated for a target message.
type StructNameFunc func(*protogen.Message) string

// Index answers lookups over a set of pairs. Build it with NewIndex. It doesn't change after that.
type Index struct {
	pairs       []Pair
	targets     map[string]*protogen.Message
	structNames map[*protogen.Message]string
	converters  map[converterKey]bool
}

type converterKey struct {
	source string
	target string
}

// NewIndex indexes pairs. structName names each target's struct. Pairs with a nil Source take
// part in MissingTypes only. When two pairs share a source, the later one wins.
func NewIndex(pairs []Pair, structName StructNameFunc) *Index {
	x := &Index{
		pairs:       pairs,
		targets:     make(map[string]*protogen.Message),
		structNames: make(map[*protogen.Message]string),
		converters:  make(map[converterKey]bool),
	}
	for _, p := range pairs {
		if p.Source == nil {
			continue
		}
		name := structName(p.Target)
		x.targets[string(p.Source.Desc.FullName())] = p.Target
		x.structNames[p.Target] = name
		x.converters[converterKey{string(p.Source.Desc.Name()), name}] = true
	}
	return x
}

// LookupTarget returns the target paired with source, or nil when source has none.
func (x *Index) LookupTarget(source *protogen.Message) *protogen.Message {
	if source == nil {
		return nil
	}
	return x.targets[string(source.Desc.FullName())]
}

// StructName returns the struct name of a paired target, or "" for any other message.
func (x *Index) StructName(target *protogen.Message) string {
	if target == nil {
		return ""
	}
	return x.structNames[target]
}

// IsTarget reports whether msg is the target of a pair with a source.
func (x *Index) IsTarget(msg *protogen.Message) bool {
	_, ok := x.structNames[msg]
	return ok
}

// HasConverter reports whether a pair converts the source message with this short name
// (Book, not library.v1.Book) into the target struct with this name.
func (x *Index) HasConverter(sourceName, targetStruct string) bool {
	return x.converters[converterKey{sourceName, targetStruct}]
}

// ConverterCount returns the number of distinct source-to-struct converters.
func (x *Index) ConverterCount() int {
	return len(x.converters)
}

// MissingTypes returns, sorted by full name, the messages that some pair's fields reference
// but that no pair covers. fieldsOf gives the fields a pair generates from, and its error
// stops the scan. A referenced message is covered when it is a source or a target in the
// index, or when isKnown accepts it (a well-known type, say). For a map field, the value
// message counts as referenced.
func (x *Index) MissingTypes(fieldsOf func(Pair) ([]*protogen.Field, error), isKnown func(*protogen.Message) bool) ([]string, error) {
	referenced := make(map[string]*protogen.Message)
	for _, p := range x.pairs {
		fields, err := fieldsOf(p)
		if err != nil {
			return nil, err
		}
		for _, f := range fields {
			if msg := referencedMessage(f); msg != nil {
				referenced[string(msg.Desc.FullName())] = msg
			}
		}
	}

	var missing []string
	for name, msg := range referenced {
		if x.LookupTarget(msg) != nil || x.IsTarget(msg) || (isKnown != nil && isKnown(msg)) {
			continue
		}
		missing = append(missing, name)
	}
	sort.Strings(missing)
	return missing, nil
}

func referencedMessage(f *protogen.Field) *protogen.Message {
	if f.Message == nil {
		return nil
	}
	if f.Desc.IsMap() {
		return f.Message.Fields[1].Message
	}
	return f.Message
}
