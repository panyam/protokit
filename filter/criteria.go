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

// Package filter decides which packages, services, methods and messages a generator emits
// code for: include and exclude rules, glob patterns and method renames. A generator adds
// rules from its own annotations through Hooks.
package filter

import (
	"fmt"
	"strings"

	"github.com/panyam/protokit/catalog"
)

// Criteria defines the configuration and criteria used for filtering
// services, methods, messages, and enums during code generation.
// This centralizes all filtering logic in a single, testable structure.
type Criteria struct {
	// Service filtering
	ServicesSet map[string]bool // Specific services to include (empty = all)

	// Method filtering with glob patterns
	MethodIncludes []string // Glob patterns for methods to include
	MethodExcludes []string // Glob patterns for methods to exclude

	// Method name transformations
	MethodRenames map[string]string // Original name -> Custom name mappings

	// Package filtering
	ExcludePackages      []string // Proto packages to skip, such as annotation packages
	ExcludeEmptyPackages bool     // Skip packages with no services/messages/enums

	// Message filtering by name: a set, then glob patterns
	MessagesSet     map[string]bool // Specific messages to include (empty = all)
	MessageIncludes []string        // Glob patterns for messages to include
	MessageExcludes []string        // Glob patterns for messages to exclude

	// Message and enum listing: map entries and nested declarations
	catalog.Options
}

// NewCriteria creates Criteria with sensible defaults for typical usage.
// These defaults match the current generator behavior to ensure backward compatibility.
func NewCriteria() *Criteria {
	return &Criteria{
		ServicesSet:          make(map[string]bool),
		MethodIncludes:       []string{},
		MethodExcludes:       []string{},
		MethodRenames:        make(map[string]string),
		MessagesSet:          make(map[string]bool),
		ExcludePackages:      []string{"google.protobuf"},
		ExcludeEmptyPackages: true, // Skip packages with no content
		Options:              catalog.Options{ExcludeMapEntries: true},
	}
}

// ServiceCriteria creates criteria specifically for service filtering.
// This is used when you only need to filter services and don't care about messages/enums.
func ServiceCriteria(servicesSet map[string]bool) *Criteria {
	criteria := NewCriteria()
	criteria.ServicesSet = servicesSet
	return criteria
}

// MethodCriteria creates criteria specifically for method filtering.
// This is used when you need fine-grained control over which methods are generated.
func MethodCriteria(includes, excludes []string, renames map[string]string) *Criteria {
	criteria := NewCriteria()
	criteria.MethodIncludes = includes
	criteria.MethodExcludes = excludes
	criteria.MethodRenames = renames
	return criteria
}

// HasServiceFilter returns true if specific services are configured for filtering.
// When false, all services should be included (subject to other filters).
func (fc *Criteria) HasServiceFilter() bool {
	return len(fc.ServicesSet) > 0
}

// HasMethodIncludes returns true if specific method include patterns are configured.
// When true, only methods matching include patterns should be generated.
func (fc *Criteria) HasMethodIncludes() bool {
	return len(fc.MethodIncludes) > 0
}

// HasMethodExcludes returns true if method exclude patterns are configured.
// When true, methods matching exclude patterns should be skipped.
func (fc *Criteria) HasMethodExcludes() bool {
	return len(fc.MethodExcludes) > 0
}

// HasMethodRenames returns true if method name transformations are configured.
// When true, method names should be checked for custom renames.
func (fc *Criteria) HasMethodRenames() bool {
	return len(fc.MethodRenames) > 0
}

// MethodRename returns the custom name for a method if configured.
// Returns the original name if no rename is configured.
func (fc *Criteria) MethodRename(originalName string) string {
	if renamed, exists := fc.MethodRenames[originalName]; exists {
		return renamed
	}
	return originalName
}

// Flags holds the comma-separated option strings a plugin receives. Empty strings add no rules.
type Flags struct {
	Services       string // Services to include: "LibraryService,UserService"
	MethodInclude  string // Method globs to include: "Get*,Find*"
	MethodExclude  string // Method globs to exclude: "*Internal"
	MethodRename   string // Method renames: "OldName:NewName,Other:Renamed"
	Messages       string // Messages to include: "Book,Author"
	MessageInclude string // Message globs to include
	MessageExclude string // Message globs to exclude
}

// Parse builds Criteria from flags, starting from NewCriteria's defaults. It fails on a
// malformed rename.
func Parse(f Flags) (*Criteria, error) {
	criteria := NewCriteria()

	for _, service := range parseCommaSeparated(f.Services) {
		criteria.ServicesSet[service] = true
	}
	criteria.MethodIncludes = parseCommaSeparated(f.MethodInclude)
	criteria.MethodExcludes = parseCommaSeparated(f.MethodExclude)
	if f.MethodRename != "" {
		renames, err := parseMethodRenames(f.MethodRename)
		if err != nil {
			return nil, err
		}
		criteria.MethodRenames = renames
	}

	for _, msg := range parseCommaSeparated(f.Messages) {
		criteria.MessagesSet[msg] = true
	}
	criteria.MessageIncludes = parseCommaSeparated(f.MessageInclude)
	criteria.MessageExcludes = parseCommaSeparated(f.MessageExclude)
	return criteria, nil
}

// parseCommaSeparated splits a comma-separated string and trims whitespace.
// Returns empty slice for empty input.
func parseCommaSeparated(str string) []string {
	if str == "" {
		return []string{}
	}

	var result []string
	for _, item := range strings.Split(str, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}
	return result
}

// parseMethodRenames parses method rename specifications.
// Format: "OldName1:NewName1,OldName2:NewName2"
// Returns error for invalid format.
func parseMethodRenames(renameStr string) (map[string]string, error) {
	renames := make(map[string]string)

	for _, rename := range parseCommaSeparated(renameStr) {
		parts := strings.SplitN(rename, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid method rename format: %s (expected OldName:NewName)", rename)
		}

		oldName := strings.TrimSpace(parts[0])
		newName := strings.TrimSpace(parts[1])

		if oldName == "" || newName == "" {
			return nil, fmt.Errorf("invalid method rename: empty old or new name in %s", rename)
		}

		// Check for additional colons in the new name (invalid format)
		if strings.Contains(newName, ":") {
			return nil, fmt.Errorf("invalid method rename format: %s (too many colons)", rename)
		}

		renames[oldName] = newName
	}

	return renames, nil
}
