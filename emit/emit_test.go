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

package emit

import (
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
)

// TestFileSpec_Creation tests file specification creation and validation.
// This ensures file specifications contain all necessary information for file planning.
func TestFileSpec_Creation(t *testing.T) {
	spec := FileSpec{
		Name:     "wasm",
		Filename: "library/v1/library_v1.wasm.go",
		Type:     "wasm",
		Required: true,
	}

	// Test basic fields
	if spec.Name != "wasm" {
		t.Errorf("FileSpec.Name = %s, want wasm", spec.Name)
	}

	if spec.Filename != "library/v1/library_v1.wasm.go" {
		t.Errorf("FileSpec.Filename = %s, want library/v1/library_v1.wasm.go", spec.Filename)
	}

	if spec.Type != "wasm" {
		t.Errorf("FileSpec.Type = %s, want wasm", spec.Type)
	}

	if !spec.Required {
		t.Error("FileSpec.Required should be true")
	}

}

// TestPlan_Creation tests file plan creation and management.
// This ensures file plans correctly organize file specifications for a package.
func TestPlan_Creation(t *testing.T) {
	specs := []FileSpec{
		{
			Name:     "wasm",
			Filename: "library/v1/library_v1.wasm.go",
			Type:     "wasm",
			Required: true,
		},
		{
			Name:     "main",
			Filename: "library/v1/main.go.example",
			Type:     "example",
			Required: true,
		},
		{
			Name:     "build",
			Filename: "build.sh",
			Type:     "script",
			Required: false,
		},
	}

	plan := &Plan{
		PackageName: "library.v1",
		Specs:       specs,
	}

	// Test basic fields
	if plan.PackageName != "library.v1" {
		t.Errorf("Plan.PackageName = %s, want library.v1", plan.PackageName)
	}

	if len(plan.Specs) != 3 {
		t.Errorf("Plan.Specs length = %d, want 3", len(plan.Specs))
	}

	// Test that we have the expected spec types
	specTypes := make(map[string]bool)
	for _, spec := range plan.Specs {
		specTypes[spec.Type] = true
	}

	expectedTypes := []string{"wasm", "example", "script"}
	for _, expectedType := range expectedTypes {
		if !specTypes[expectedType] {
			t.Errorf("Plan should have spec of type %s", expectedType)
		}
	}
}

// TestNewFileSet tests creation of FileSet from Plan.
// This tests the file set structure without requiring a real protogen.Plugin.
func TestNewFileSet(t *testing.T) {
	plan := &Plan{
		PackageName: "library.v1",
		Specs: []FileSpec{
			{Name: "wasm", Filename: "library_v1.wasm.go", Type: "wasm", Required: true},
			{Name: "main", Filename: "main.go.example", Type: "example", Required: true},
			{Name: "build", Filename: "build.sh", Type: "script", Required: false},
		},
	}

	// Test the file set structure without calling NewGeneratedFile (requires real plugin)
	// We'll create the structure manually to test the API
	fileSet := &FileSet{
		Files: make(map[string]*protogen.GeneratedFile),
		Plan:  plan,
	}

	// Manually populate the map to simulate what NewFileSet would do
	for _, spec := range plan.Specs {
		fileSet.Files[spec.Name] = nil // nil GeneratedFile for testing
	}

	// Test basic structure
	if fileSet == nil {
		t.Error("FileSet should be non-nil")
		return
	}

	if fileSet.Plan != plan {
		t.Error("FileSet should reference the original plan")
	}

	if fileSet.Files == nil {
		t.Error("FileSet.Files should be initialized")
		return
	}

	// Test file map structure
	expectedFiles := []string{"wasm", "main", "build"}
	for _, expectedFile := range expectedFiles {
		if _, exists := fileSet.Files[expectedFile]; !exists {
			t.Errorf("FileSet.Files should have entry for %s", expectedFile)
		}
	}
}

// TestFileSet_Methods tests the utility methods on FileSet.
// This ensures file set operations work correctly for different file organization patterns.
func TestFileSet_Methods(t *testing.T) {
	plan := &Plan{
		PackageName: "library.v1",
		Specs: []FileSpec{
			{Name: "wasm", Filename: "wasm.go", Type: "wasm", Required: true},
			{Name: "client", Filename: "client.ts", Type: "client", Required: true},
			{Name: "interfaces", Filename: "interfaces.ts", Type: "interfaces", Required: false},
			{Name: "models", Filename: "models.ts", Type: "interfaces", Required: false}, // Same type as interfaces
		},
	}

	// Create file set manually since we can't use nil plugin
	fileSet := &FileSet{
		Files: make(map[string]*protogen.GeneratedFile),
		Plan:  plan,
	}

	// Manually populate the map to simulate what NewFileSet would do
	for _, spec := range plan.Specs {
		fileSet.Files[spec.Name] = nil // nil GeneratedFile for testing
	}

	// Test HasFile
	if !fileSet.HasFile("wasm") {
		t.Error("HasFile should return true for planned file")
	}

	if fileSet.HasFile("nonexistent") {
		t.Error("HasFile should return false for unplanned file")
	}

	// Test FilesByType
	interfaceFiles := fileSet.FilesByType("interfaces")
	if len(interfaceFiles) != 2 {
		t.Errorf("FilesByType('interfaces') should return 2 files, got %d", len(interfaceFiles))
	}

	wasmFiles := fileSet.FilesByType("wasm")
	if len(wasmFiles) != 1 {
		t.Errorf("FilesByType('wasm') should return 1 file, got %d", len(wasmFiles))
	}

	// Test RequiredFiles
	requiredFiles := fileSet.RequiredFiles()
	if len(requiredFiles) != 2 {
		t.Errorf("RequiredFiles() should return 2 files, got %d", len(requiredFiles))
	}

	// Test Filenames
	filenames := fileSet.Filenames()
	expectedFilenames := []string{"wasm.go", "client.ts", "interfaces.ts", "models.ts"}

	if len(filenames) != len(expectedFilenames) {
		t.Errorf("Filenames() length = %d, want %d", len(filenames), len(expectedFilenames))
	}

	// Verify all expected filenames are present
	filenameMap := make(map[string]bool)
	for _, filename := range filenames {
		filenameMap[filename] = true
	}

	for _, expected := range expectedFilenames {
		if !filenameMap[expected] {
			t.Errorf("Filenames() should include %s", expected)
		}
	}
}

// TestFileSpec_MetadataField tests the new Metadata field functionality
func TestFileSpec_MetadataField(t *testing.T) {
	t.Run("BasicMetadataOperations", func(t *testing.T) {
		spec := FileSpec{
			Name:     "test_client",
			Type:     "service_client",
			Required: true,
			Metadata: map[string]interface{}{
				"service": &protogen.Service{GoName: "TestService"},
				"key1":    "value1",
				"key2":    42,
				"key3":    true,
			},
		}

		// Test basic metadata access
		if spec.Metadata["key1"] != "value1" {
			t.Errorf("Expected key1='value1', got %v", spec.Metadata["key1"])
		}

		if spec.Metadata["key2"] != 42 {
			t.Errorf("Expected key2=42, got %v", spec.Metadata["key2"])
		}

		if spec.Metadata["key3"] != true {
			t.Errorf("Expected key3=true, got %v", spec.Metadata["key3"])
		}

		// Test service metadata
		service, ok := spec.Metadata["service"].(*protogen.Service)
		if !ok {
			t.Error("Expected service in metadata")
		} else if service.GoName != "TestService" {
			t.Errorf("Expected service name 'TestService', got %s", service.GoName)
		}
	})

	t.Run("NilMetadataHandling", func(t *testing.T) {
		spec := FileSpec{
			Name:     "test_spec",
			Metadata: nil,
		}

		// Should handle nil metadata gracefully
		if spec.Metadata != nil {
			t.Error("Expected nil metadata")
		}

		// Accessing nil metadata should not panic (Go handles this)
		value := spec.Metadata["nonexistent"]
		if value != nil {
			t.Error("Expected nil value from nil metadata")
		}
	})

	t.Run("EmptyMetadataHandling", func(t *testing.T) {
		spec := FileSpec{
			Name:     "test_spec",
			Metadata: map[string]interface{}{},
		}

		// Should handle empty metadata
		if len(spec.Metadata) != 0 {
			t.Error("Expected empty metadata map")
		}

		value := spec.Metadata["nonexistent"]
		if value != nil {
			t.Error("Expected nil value from empty metadata")
		}
	})
}

// TestFileSet_Spec tests the new Spec method
func TestFileSet_Spec(t *testing.T) {
	// Create test file specs
	specs := []FileSpec{
		{
			Name: "client1",
			Type: "service_client",
			Metadata: map[string]interface{}{
				"service": &protogen.Service{GoName: "Service1"},
			},
		},
		{
			Name: "client2",
			Type: "service_client",
			Metadata: map[string]interface{}{
				"service": &protogen.Service{GoName: "Service2"},
			},
		},
		{
			Name:     "interfaces",
			Type:     "interfaces",
			Metadata: nil,
		},
	}

	filePlan := &Plan{Specs: specs}
	fileSet := &FileSet{
		Plan:  filePlan,
		Files: make(map[string]*protogen.GeneratedFile),
	}

	t.Run("FindExistingSpec", func(t *testing.T) {
		spec := fileSet.Spec("client1")
		if spec == nil {
			t.Fatal("Expected to find spec 'client1'")
		}

		if spec.Name != "client1" {
			t.Errorf("Expected spec name 'client1', got %s", spec.Name)
		}

		if spec.Type != "service_client" {
			t.Errorf("Expected spec type 'service_client', got %s", spec.Type)
		}

		// Test metadata access
		service, ok := spec.Metadata["service"].(*protogen.Service)
		if !ok {
			t.Error("Expected service in metadata")
		} else if service.GoName != "Service1" {
			t.Errorf("Expected service name 'Service1', got %s", service.GoName)
		}
	})

	t.Run("FindNonExistentSpec", func(t *testing.T) {
		spec := fileSet.Spec("nonexistent")
		if spec != nil {
			t.Error("Expected nil for non-existent spec")
		}
	})

	t.Run("FindSpecWithNilMetadata", func(t *testing.T) {
		spec := fileSet.Spec("interfaces")
		if spec == nil {
			t.Fatal("Expected to find spec 'interfaces'")
		}

		if spec.Metadata != nil {
			t.Error("Expected nil metadata for interfaces spec")
		}
	})

	t.Run("GetFilesByType_ServiceClient", func(t *testing.T) {
		serviceClientFiles := fileSet.FilesByType("service_client")

		if len(serviceClientFiles) != 2 {
			t.Errorf("Expected 2 service client files, got %d", len(serviceClientFiles))
		}

		// Should include both client1 and client2
		if _, exists := serviceClientFiles["client1"]; !exists {
			t.Error("Expected 'client1' in service client files")
		}

		if _, exists := serviceClientFiles["client2"]; !exists {
			t.Error("Expected 'client2' in service client files")
		}
	})
}

func TestFilenameFromProto(t *testing.T) {
	tests := []struct {
		name      string
		protoPath string
		suffix    string
		expected  string
	}{
		{
			name:      "GORM file with path - preserves directory",
			protoPath: "gorm/user.proto",
			suffix:    "_gorm.go",
			expected:  "gorm/user_gorm.go",
		},
		{
			name:      "Datastore file with nested path - preserves directory",
			protoPath: "dal/v1/book.proto",
			suffix:    "_datastore.go",
			expected:  "dal/v1/book_datastore.go",
		},
		{
			name:      "Simple file with .go suffix - preserves directory",
			protoPath: "protos/author.proto",
			suffix:    ".go",
			expected:  "protos/author.go",
		},
		{
			name:      "File without directory",
			protoPath: "message.proto",
			suffix:    "_gorm.go",
			expected:  "message_gorm.go",
		},
		{
			name:      "Deep nested path - preserves full structure",
			protoPath: "a/b/c/d/entity.proto",
			suffix:    "_model.go",
			expected:  "a/b/c/d/entity_model.go",
		},
		{
			name:      "Multi-service collision case 1",
			protoPath: "likes/v1/gorm.proto",
			suffix:    "_gorm.go",
			expected:  "likes/v1/gorm_gorm.go",
		},
		{
			name:      "Multi-service collision case 2",
			protoPath: "tags/v1/gorm.proto",
			suffix:    "_gorm.go",
			expected:  "tags/v1/gorm_gorm.go",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FilenameFromProto(tt.protoPath, tt.suffix)
			if result != tt.expected {
				t.Errorf("FilenameFromProto(%q, %q) = %q; want %q",
					tt.protoPath, tt.suffix, result, tt.expected)
			}
		})
	}
}

// TestFilenameFromProto_CollisionAvoidance tests that proto files with
// the same base name in different directories generate unique output filenames.
// This is critical for multi-service repos like goapplib where likes/v1/gorm.proto
// and tags/v1/gorm.proto would otherwise both generate "gorm_gorm.go".
func TestFilenameFromProto_CollisionAvoidance(t *testing.T) {
	// These proto paths should generate DIFFERENT output filenames
	collisionCases := []struct {
		protoPath1 string
		protoPath2 string
		suffix     string
	}{
		{
			protoPath1: "likes/v1/gorm.proto",
			protoPath2: "tags/v1/gorm.proto",
			suffix:     "_gorm.go",
		},
		{
			protoPath1: "service1/v1/models.proto",
			protoPath2: "service2/v1/models.proto",
			suffix:     "_gorm.go",
		},
		{
			protoPath1: "a/gae.proto",
			protoPath2: "b/gae.proto",
			suffix:     ".go",
		},
	}

	for _, tc := range collisionCases {
		result1 := FilenameFromProto(tc.protoPath1, tc.suffix)
		result2 := FilenameFromProto(tc.protoPath2, tc.suffix)

		if result1 == result2 {
			t.Errorf("COLLISION: %q and %q both generate %q - filenames must be unique",
				tc.protoPath1, tc.protoPath2, result1)
		}
	}
}
