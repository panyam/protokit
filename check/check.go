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


// Package check finds schema shapes a generator can't turn into code.
package check

import (
	"sort"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
)

// Cycle is a loop of fields, each holding the next field's message by value. Path[0] is a field
// of the cycle's alphabetically first message, and the last field's message is that message
// again.
type Cycle struct {
	Path []*protogen.Field
}

// String writes the cycle as "a.A.b -> a.B.a -> a.A".
func (c Cycle) String() string {
	if len(c.Path) == 0 {
		return ""
	}
	parts := make([]string, 0, len(c.Path)+1)
	for _, f := range c.Path {
		parts = append(parts, string(f.Desc.FullName()))
	}
	parts = append(parts, string(c.Path[0].Parent.Desc.FullName()))
	return strings.Join(parts, " -> ")
}

// ValueCycles finds loops among the messages files declare, nested ones included, where embeds
// says which fields hold their message by value. In Go such a loop gives a struct of infinite
// size. core.EmbedsValue is the usual embeds. It counts only singular fields, since a slice or
// map breaks the loop.
//
// It reports at least one cycle for every group of messages that loop, which is enough to fail
// a build and name the fields. It doesn't list every distinct cycle through the same messages.
// The result has no duplicates and is sorted by String. No loops gives nil.
func ValueCycles(files []*protogen.File, embeds func(*protogen.Field) bool) []Cycle {
	var msgs []*protogen.Message
	var collect func([]*protogen.Message)
	collect = func(ms []*protogen.Message) {
		for _, m := range ms {
			msgs = append(msgs, m)
			collect(m.Messages)
		}
	}
	for _, f := range files {
		collect(f.Messages)
	}

	const (
		unseen = iota
		onStack
		done
	)
	state := map[*protogen.Message]int{}
	var stack []*protogen.Field
	seen := map[string]bool{}
	var cycles []Cycle

	var visit func(m *protogen.Message)
	visit = func(m *protogen.Message) {
		state[m] = onStack
		for _, f := range m.Fields {
			if f.Message == nil || !embeds(f) {
				continue
			}
			next := f.Message
			stack = append(stack, f)
			switch state[next] {
			case onStack:
				start := len(stack) - 1
				for start > 0 && stack[start].Parent != next {
					start--
				}
				c := canonical(stack[start:])
				if key := c.String(); !seen[key] {
					seen[key] = true
					cycles = append(cycles, c)
				}
			case unseen:
				visit(next)
			}
			stack = stack[:len(stack)-1]
		}
		state[m] = done
	}
	for _, m := range msgs {
		if state[m] == unseen {
			visit(m)
		}
	}
	sort.Slice(cycles, func(i, j int) bool { return cycles[i].String() < cycles[j].String() })
	return cycles
}

// canonical rotates path so it starts at the field of its alphabetically first message.
func canonical(path []*protogen.Field) Cycle {
	best := 0
	for i, f := range path {
		if f.Parent.Desc.FullName() < path[best].Parent.Desc.FullName() {
			best = i
		}
	}
	out := make([]*protogen.Field, 0, len(path))
	out = append(out, path[best:]...)
	out = append(out, path[:best]...)
	return Cycle{Path: out}
}
