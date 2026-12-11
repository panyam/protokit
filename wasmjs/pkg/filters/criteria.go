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

package filters

import (
	"github.com/panyam/protokit/filter"
	"github.com/panyam/protokit/wasmjs/pkg/core"
)

// annotationPackage is wasmjs's own annotation package. Its files declare options, not code to
// generate, so criteria built here skip it.
const annotationPackage = "protokit.wasmjs.v1"

// NewCriteria returns filter.NewCriteria's defaults, with wasmjs's annotation package excluded.
func NewCriteria() *filter.Criteria {
	c := filter.NewCriteria()
	c.ExcludePackages = append(c.ExcludePackages, annotationPackage)
	return c
}

// ParseFromConfig builds criteria from the plugin's service and method options, with wasmjs's
// annotation package excluded.
func ParseFromConfig(servicesStr, methodIncludeStr, methodExcludeStr, methodRenameStr string) (*filter.Criteria, error) {
	c, err := filter.Parse(filter.Flags{
		Services:      servicesStr,
		MethodInclude: methodIncludeStr,
		MethodExclude: methodExcludeStr,
		MethodRename:  methodRenameStr,
	})
	if err != nil {
		return nil, err
	}
	c.ExcludePackages = append(c.ExcludePackages, annotationPackage)
	return c, nil
}

// ServiceFilterResult is filter.Service's decision plus what wasmjs reads from the service's
// annotations. The extra fields are set only when the service is included.
type ServiceFilterResult struct {
	filter.Result
	IsBrowserProvided bool   // The browser implements this service
	CustomName        string // JavaScript name from the annotation, if any
}

// MethodFilterResult is filter.Method's decision plus what wasmjs reads from the method. The
// extra fields are set only when the method is included.
type MethodFilterResult struct {
	filter.Result
	CustomJSName      string               // JavaScript name from the annotation, if any
	InvocationStyle   core.InvocationStyle // Sync, promise or callback
	IsServerStreaming bool                 // The method streams responses
}
