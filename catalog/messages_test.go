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

package catalog

import (
	"reflect"
	"testing"

	"github.com/panyam/protokit/testutil"
	"google.golang.org/protobuf/compiler/protogen"
)

// TestNewCollectionResult tests collection result creation.
// This tests the generic result structure used by all collectors.
func TestNewCollectionResult(t *testing.T) {
	items := []string{"item1", "item2", "item3"}
	totalFound := 5
	filesScanned := 3

	result := NewCollectionResult(items, totalFound, filesScanned)

	if len(result.Items) != len(items) {
		t.Errorf("Items length = %d, want %d", len(result.Items), len(items))
	}

	for i, expected := range items {
		if result.Items[i] != expected {
			t.Errorf("Items[%d] = %s, want %s", i, result.Items[i], expected)
		}
	}

	if result.TotalFound != totalFound {
		t.Errorf("TotalFound = %d, want %d", result.TotalFound, totalFound)
	}

	if result.FilesScanned != filesScanned {
		t.Errorf("FilesScanned = %d, want %d", result.FilesScanned, filesScanned)
	}
}

// TestMessageNames tests name extraction from collection results.
// This is a pure function that extracts just the names for template usage.
func TestMessageNames(t *testing.T) {

	// Create test message info
	messages := []MessageInfo{
		{Name: "Book", FullyQualifiedName: "library.v1.Book"},
		{Name: "User", FullyQualifiedName: "library.v1.User"},
		{Name: "Checkout", FullyQualifiedName: "library.v1.Checkout"},
	}

	result := NewCollectionResult(messages, len(messages), 1)
	names := MessageNames(result)

	expectedNames := []string{"Book", "User", "Checkout"}

	if len(names) != len(expectedNames) {
		t.Errorf("GetMessageNames() length = %d, want %d", len(names), len(expectedNames))
		return
	}

	for i, expected := range expectedNames {
		if names[i] != expected {
			t.Errorf("GetMessageNames()[%d] = %s, want %s", i, names[i], expected)
		}
	}
}

// TestMessagesByFile tests grouping messages by source file.
// This is important for generating accurate TypeScript imports that reference the correct files.
func TestMessagesByFile(t *testing.T) {

	// Create test messages from different files
	messages := []MessageInfo{
		{Name: "Book", ProtoFile: "proto/library/v1/book.proto"},
		{Name: "User", ProtoFile: "proto/library/v1/user.proto"},
		{Name: "Checkout", ProtoFile: "proto/library/v1/book.proto"}, // Same file as Book
	}

	result := NewCollectionResult(messages, len(messages), 2)
	messagesByFile := MessagesByFile(result)

	// Should have 2 files
	if len(messagesByFile) != 2 {
		t.Errorf("GetMessagesByFile() returned %d files, want 2", len(messagesByFile))
		return
	}

	// Check book.proto file should have 2 messages
	bookMessages := messagesByFile["proto/library/v1/book.proto"]
	if len(bookMessages) != 2 {
		t.Errorf("book.proto should have 2 messages, got %d", len(bookMessages))
	}

	// Check user.proto file should have 1 message
	userMessages := messagesByFile["proto/library/v1/user.proto"]
	if len(userMessages) != 1 {
		t.Errorf("user.proto should have 1 message, got %d", len(userMessages))
	}

	// Verify specific messages are in correct files
	found := false
	for _, msg := range bookMessages {
		if msg.Name == "Book" || msg.Name == "Checkout" {
			found = true
		}
	}
	if !found {
		t.Error("book.proto should contain Book and Checkout messages")
	}

	if userMessages[0].Name != "User" {
		t.Errorf("user.proto should contain User message, got %s", userMessages[0].Name)
	}
}

// shelf builds lib.proto with Book, Shelf and a top-level Status enum. Shelf has a map field, so
// protoc nests a LabelsEntry message in it. testutil builds no other nested declarations.
func shelf(t *testing.T) []*protogen.File {
	t.Helper()
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name:  "lib.proto",
		Pkg:   "lib",
		Enums: []testutil.TestEnum{{Name: "Status", Values: []testutil.TestEnumValue{{Name: "STATUS_UNKNOWN", Number: 0}}}},
		Messages: []testutil.TestMessage{
			{Name: "Book", Fields: []testutil.TestField{{Name: "title", Number: 1, TypeName: "string"}}},
			{Name: "Shelf", Fields: []testutil.TestField{
				{Name: "labels", Number: 1, TypeName: "string", IsMap: true, MapKeyType: "string"},
			}},
		},
	}}})
	return plugin.Files
}

func TestMessages(t *testing.T) {
	files := shelf(t)

	all := Messages(files, Options{})
	if got := MessageNames(all); !reflect.DeepEqual(got, []string{"Book", "Shelf", "LabelsEntry"}) {
		t.Errorf("Messages with no options = %v, want Book, Shelf and the map entry", got)
	}
	if all.TotalFound != 3 || all.FilesScanned != 1 {
		t.Errorf("TotalFound, FilesScanned = %d, %d, want 3, 1", all.TotalFound, all.FilesScanned)
	}
	if entry := all.Items[2]; !entry.IsNested || !entry.IsMapEntry || entry.FullyQualifiedName != "lib.Shelf.LabelsEntry" {
		t.Errorf("map entry info = %+v", entry)
	}

	noEntries := Messages(files, Options{ExcludeMapEntries: true})
	if got := MessageNames(noEntries); !reflect.DeepEqual(got, []string{"Book", "Shelf"}) {
		t.Errorf("Messages excluding map entries = %v, want Book, Shelf", got)
	}
	if noEntries.TotalFound != 3 {
		t.Errorf("TotalFound counts skipped entries too: got %d, want 3", noEntries.TotalFound)
	}

	top := Messages(files, Options{ExcludeNestedMessages: true})
	if got := MessageNames(top); !reflect.DeepEqual(got, []string{"Book", "Shelf"}) {
		t.Errorf("Messages excluding nested = %v, want Book, Shelf", got)
	}
	if got := MessageNames(TopLevelMessages(files, Options{})); !reflect.DeepEqual(got, []string{"Book", "Shelf"}) {
		t.Errorf("TopLevelMessages = %v, want Book, Shelf", got)
	}
}

func TestHasMessagesAndByPackage(t *testing.T) {
	files := shelf(t)
	if !HasMessages(files, Options{}) {
		t.Error("HasMessages = false for a file with messages")
	}
	if HasMessages(nil, Options{}) {
		t.Error("HasMessages(nil) = true")
	}
	byPkg := MessagesByPackage(files, Options{ExcludeMapEntries: true})
	if len(byPkg) != 1 || len(byPkg["lib"].Items) != 2 {
		t.Errorf("MessagesByPackage = %v, want lib with 2 messages", byPkg)
	}
}

func TestEnums(t *testing.T) {
	files := shelf(t)
	all := Enums(files, Options{})
	if got := EnumNames(all); !reflect.DeepEqual(got, []string{"Status"}) {
		t.Errorf("Enums = %v, want Status", got)
	}
	if v := EnumValues(all)["Status"]; len(v) != 1 || v[0].Name != "STATUS_UNKNOWN" || v[0].Number != 0 {
		t.Errorf("EnumValues[Status] = %+v", v)
	}
	if e := all.Items[0]; e.FullyQualifiedName != "lib.Status" || e.IsNested || e.ProtoFile != "lib.proto" {
		t.Errorf("enum info = %+v", e)
	}
	if !HasEnums(files, Options{}) || HasEnums(nil, Options{}) {
		t.Error("HasEnums: want true for lib.proto and false for no files")
	}
	if got := EnumsByFile(all); len(got["lib.proto"]) != 1 {
		t.Errorf("EnumsByFile = %v", got)
	}
	if got := EnumsByPackage(files, Options{}); len(got["lib"].Items) != 1 {
		t.Errorf("EnumsByPackage = %v", got)
	}
	if got := TopLevelEnums(files, Options{}); len(got.Items) != 1 {
		t.Errorf("TopLevelEnums = %v", got)
	}
}
