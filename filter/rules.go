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

package filter

import (
	"fmt"
	"path/filepath"

	"google.golang.org/protobuf/compiler/protogen"
)

// Hooks lets a generator exclude services and methods by its own rules, such as an annotation
// or an RPC shape it can't serve. Each returns the reason to exclude, or "" to leave the
// decision to Criteria. A nil hook excludes nothing.
type Hooks struct {
	ExcludeService func(*protogen.Service) string
	ExcludeMethod  func(*protogen.Method) string
}

// Service decides whether to generate code for service. Hooks.ExcludeService goes first. Then,
// when Criteria names services, only those are included.
func Service(service *protogen.Service, criteria *Criteria, hooks Hooks) Result {
	if hooks.ExcludeService != nil {
		if reason := hooks.ExcludeService(service); reason != "" {
			return Excluded(reason)
		}
	}
	if criteria.HasServiceFilter() {
		if criteria.ServicesSet[string(service.Desc.Name())] {
			return Included("service explicitly included in services list")
		}
		return Excluded("service not in configured services list")
	}
	return Included("service included by default (no exclusion rules matched)")
}

// Services returns the services in files that Service includes, in file order.
func Services(files []*protogen.File, criteria *Criteria, hooks Hooks) []*protogen.Service {
	var services []*protogen.Service
	for _, file := range files {
		for _, service := range file.Services {
			if Service(service, criteria, hooks).Include {
				services = append(services, service)
			}
		}
	}
	return services
}

// Method decides whether to generate code for method. Hooks.ExcludeMethod goes first, then the
// exclude globs, then the include globs: with any include globs, a method must match one.
// Globs match the method's short name, as filepath.Match does.
func Method(method *protogen.Method, criteria *Criteria, hooks Hooks) Result {
	if hooks.ExcludeMethod != nil {
		if reason := hooks.ExcludeMethod(method); reason != "" {
			return Excluded(reason)
		}
	}
	name := string(method.Desc.Name())
	for _, pattern := range criteria.MethodExcludes {
		if matched, _ := filepath.Match(pattern, name); matched {
			return Excluded("method matches exclude pattern: " + pattern)
		}
	}
	if criteria.HasMethodIncludes() {
		for _, pattern := range criteria.MethodIncludes {
			if matched, _ := filepath.Match(pattern, name); matched {
				return Included("method matches include pattern: " + pattern)
			}
		}
		return Excluded("method doesn't match any include patterns")
	}
	return Included("method included by default (no exclusion rules matched)")
}

// Methods returns the methods of service that Method includes, in declaration order.
func Methods(service *protogen.Service, criteria *Criteria, hooks Hooks) []*protogen.Method {
	var methods []*protogen.Method
	for _, method := range service.Methods {
		if Method(method, criteria, hooks).Include {
			methods = append(methods, method)
		}
	}
	return methods
}

// IncludeMessage reports whether criteria keeps the message with this short name. With
// MessagesSet non-empty, the name must be in it. An exclude glob match drops it. With any include
// globs, it must match one.
func (fc *Criteria) IncludeMessage(name string) bool {
	if len(fc.MessagesSet) > 0 && !fc.MessagesSet[name] {
		return false
	}
	for _, pattern := range fc.MessageExcludes {
		if matched, _ := filepath.Match(pattern, name); matched {
			return false
		}
	}
	if len(fc.MessageIncludes) > 0 {
		for _, pattern := range fc.MessageIncludes {
			if matched, _ := filepath.Match(pattern, name); matched {
				return true
			}
		}
		return false
	}
	return true
}

// ValidatePatterns reports the first method or message glob that filepath.Match rejects.
func (fc *Criteria) ValidatePatterns() error {
	check := func(kind string, patterns []string) error {
		for _, pattern := range patterns {
			if _, err := filepath.Match(pattern, "test"); err != nil {
				return fmt.Errorf("invalid %s pattern '%s': %w", kind, pattern, err)
			}
		}
		return nil
	}
	for _, c := range []struct {
		kind     string
		patterns []string
	}{
		{"method include", fc.MethodIncludes},
		{"method exclude", fc.MethodExcludes},
		{"message include", fc.MessageIncludes},
		{"message exclude", fc.MessageExcludes},
	} {
		if err := check(c.kind, c.patterns); err != nil {
			return err
		}
	}
	return nil
}
