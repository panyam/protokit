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

import "fmt"

// Result represents the outcome of a filtering operation.
// This provides rich information about why something was included or excluded,
// enabling better debugging and validation of filtering behavior.
type Result struct {
	Include bool   // Whether the item should be included
	Reason  string // Human-readable reason for the decision
}

// Included creates a Result for items that should be included.
func Included(reason string) Result {
	return Result{Include: true, Reason: reason}
}

// Excluded creates a Result for items that should be excluded.
func Excluded(reason string) Result {
	return Result{Include: false, Reason: reason}
}

// PackageResult contains the result of package filtering.
// This helps understand why certain packages are included or excluded from generation.
type PackageResult struct {
	Result
	HasServices bool // Whether package contains services
	HasMessages bool // Whether package contains messages
	HasEnums    bool // Whether package contains enums
}

// Stats provides statistics about filtering operations.
// This is useful for debugging filtering behavior and understanding generation scope.
type Stats struct {
	// Service filtering stats
	ServicesTotal    int // Total services found
	ServicesIncluded int // Services included after filtering
	ServicesExcluded int // Services excluded by filters

	// Method filtering stats
	MethodsTotal    int // Total methods found
	MethodsIncluded int // Methods included after filtering
	MethodsExcluded int // Methods excluded by filters

	// Content collection stats
	MessagesTotal int // Total messages found
	EnumsTotal    int // Total enums found
	PackagesTotal int // Total packages processed
}

// NewStats creates an empty Stats instance.
func NewStats() *Stats {
	return &Stats{}
}

// AddService updates statistics with a service filtering result.
func (fs *Stats) AddService(result Result) {
	fs.ServicesTotal++
	if result.Include {
		fs.ServicesIncluded++
	} else {
		fs.ServicesExcluded++
	}
}

// AddMethod updates statistics with a method filtering result.
func (fs *Stats) AddMethod(result Result) {
	fs.MethodsTotal++
	if result.Include {
		fs.MethodsIncluded++
	} else {
		fs.MethodsExcluded++
	}
}

// AddCollectionStats updates statistics with collection results.
func (fs *Stats) AddCollectionStats(messagesFound, enumsFound, packagesScanned int) {
	fs.MessagesTotal += messagesFound
	fs.EnumsTotal += enumsFound
	fs.PackagesTotal += packagesScanned
}

// Summary returns a human-readable summary of filtering statistics.
// This is useful for debugging and understanding what was generated.
func (fs *Stats) Summary() string {
	return fmt.Sprintf(
		"Filtering Summary: %d/%d services, %d/%d methods, %d messages, %d enums from %d packages",
		fs.ServicesIncluded, fs.ServicesTotal,
		fs.MethodsIncluded, fs.MethodsTotal,
		fs.MessagesTotal, fs.EnumsTotal, fs.PackagesTotal,
	)
}
