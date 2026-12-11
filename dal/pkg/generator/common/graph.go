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

package common

import (
	"fmt"
	"log"

	"github.com/panyam/protokit/dal/pkg/collector"
	"github.com/panyam/protokit/graph"
	"google.golang.org/protobuf/compiler/protogen"
)

// Pairs turns collected messages into graph pairs: each message's source and target.
func Pairs(messages []*collector.MessageInfo) []graph.Pair {
	pairs := make([]graph.Pair, len(messages))
	for i, msg := range messages {
		pairs[i] = graph.Pair{Source: msg.SourceMessage, Target: msg.TargetMessage}
	}
	return pairs
}

// ValidateMissingTypes fails when a collected message references a source message that has no
// target definition. Users define every message type they want generated: dal doesn't make
// one up. It reads the fields MergeSourceFields gives each pair, and treats well-known types as
// defined. It logs each missing type with the annotation that would define it.
func ValidateMissingTypes(index *graph.Index) error {
	fieldsOf := func(p graph.Pair) ([]*protogen.Field, error) {
		fields, err := MergeSourceFields(p.Source, p.Target)
		if err != nil {
			return nil, fmt.Errorf("failed to merge fields for %s: %w", p.Target.Desc.Name(), err)
		}
		return fields, nil
	}
	isKnown := func(msg *protogen.Message) bool {
		_, ok := GetWellKnownTypeMapping(msg)
		return ok
	}
	missing, err := index.MissingTypes(fieldsOf, isKnown)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		log.Printf("ERROR: The following message types are referenced but not defined:")
		for _, name := range missing {
			log.Printf("  - %s (define a message with 'source: \"%s\"')", name, name)
		}
		return fmt.Errorf("missing target definitions for %d message type(s): %v", len(missing), missing)
	}
	return nil
}
