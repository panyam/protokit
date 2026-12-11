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

// Package catalog lists the messages and enums a set of proto files declares, nested ones
// included, with each one's name, package, file and leading comment.
package catalog

// Options says which declarations the listing functions leave out.
type Options struct {
	ExcludeMapEntries     bool // Leave out the synthetic entry messages protoc makes for map fields
	ExcludeNestedMessages bool // List top-level messages only
	ExcludeNestedEnums    bool // List enums declared at file level only
}

// CollectionResult holds the items a listing function kept, with counts of what it saw.
type CollectionResult[T any] struct {
	Items         []T    // Items kept after Options were applied
	TotalFound    int    // Items seen before Options were applied
	FilesScanned  int    // Files examined
	SkippedReason string // Why items were left out, if the caller sets one
}

// NewCollectionResult builds a CollectionResult.
func NewCollectionResult[T any](items []T, totalFound, filesScanned int) CollectionResult[T] {
	return CollectionResult[T]{
		Items:        items,
		TotalFound:   totalFound,
		FilesScanned: filesScanned,
	}
}
