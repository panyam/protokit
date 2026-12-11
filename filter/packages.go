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
	"strings"

	"google.golang.org/protobuf/compiler/protogen"

	"github.com/panyam/protokit/catalog"
)

// Package determines if a package should be processed for generation.
// This applies filtering logic to determine if a package is worth generating code for.
// Returns PackageResult with detailed reasoning about the decision.
func Package(packageName string, files []*protogen.File, criteria *Criteria) PackageResult {
	// Check for annotation package exclusion (wasmjs.v1, etc.)
	if isExcludedPackage(packageName, criteria.ExcludePackages) {
		return PackageResult{
			Result: Excluded("package is in the excluded packages list"),
		}
	}

	// Analyze package content
	hasServices := hasAnyServices(files)
	hasMessages := catalog.HasMessages(files, criteria.Options)
	hasEnums := catalog.HasEnums(files, criteria.Options)

	// Check for empty package exclusion
	if criteria.ExcludeEmptyPackages && !hasServices && !hasMessages && !hasEnums {
		return PackageResult{
			Result:      Excluded("package has no services, messages, or enums"),
			HasServices: hasServices,
			HasMessages: hasMessages,
			HasEnums:    hasEnums,
		}
	}

	// Include packages that have content
	reason := "package has content: "
	var reasons []string
	if hasServices {
		reasons = append(reasons, "services")
	}
	if hasMessages {
		reasons = append(reasons, "messages")
	}
	if hasEnums {
		reasons = append(reasons, "enums")
	}

	if len(reasons) > 0 {
		reason += strings.Join(reasons, ", ")
	} else {
		reason = "package included despite no content (empty package exclusion disabled)"
	}

	return PackageResult{
		Result:      Included(reason),
		HasServices: hasServices,
		HasMessages: hasMessages,
		HasEnums:    hasEnums,
	}
}

// isExcludedPackage reports whether packageName is one of excluded.
func isExcludedPackage(packageName string, excluded []string) bool {
	for _, p := range excluded {
		if packageName == p {
			return true
		}
	}
	return false
}

// hasAnyServices checks if any of the files contain gRPC services.
func hasAnyServices(files []*protogen.File) bool {
	for _, file := range files {
		if len(file.Services) > 0 {
			return true
		}
	}
	return false
}

// Packages filters a collection of packages (represented as file groups).
// This applies package-level filtering to determine which packages should be processed.
// Returns a map of package names to their files, containing only packages that should be processed.
func Packages(allFiles []*protogen.File, criteria *Criteria) (map[string][]*protogen.File, *Stats) {
	packageFiles := make(map[string][]*protogen.File)
	stats := NewStats()

	// Group files by package first
	allPackageFiles := make(map[string][]*protogen.File)
	for _, file := range allFiles {
		if !file.Generate {
			continue // Skip files not marked for generation
		}

		packageName := string(file.Desc.Package())
		allPackageFiles[packageName] = append(allPackageFiles[packageName], file)
	}

	// Apply package filtering
	for packageName, files := range allPackageFiles {
		result := Package(packageName, files, criteria)
		stats.PackagesTotal++

		if result.Include {
			packageFiles[packageName] = files

			// Update content statistics
			if result.HasServices {
				// Count actual services (will be refined by service filtering)
				for _, file := range files {
					stats.ServicesTotal += len(file.Services)
				}
			}
		}
	}

	return packageFiles, stats
}

// PackageNames extracts package names from filtered packages.
// This is useful for template generation and reporting.
func PackageNames(packageFiles map[string][]*protogen.File) []string {
	var packageNames []string
	for packageName := range packageFiles {
		packageNames = append(packageNames, packageName)
	}
	return packageNames
}

// PackageContentSummary analyzes what types of content each package contains.
// This provides insight into the structure of filtered packages.
func PackageContentSummary(packageFiles map[string][]*protogen.File, criteria *Criteria) map[string]PackageResult {
	summary := make(map[string]PackageResult)

	for packageName, files := range packageFiles {
		result := Package(packageName, files, criteria)
		summary[packageName] = result
	}

	return summary
}
