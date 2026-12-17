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
	"testing"
)

func TestGetWellKnownTypeMapping(t *testing.T) {
	tests := []struct {
		name           string
		protoFullName  string
		expectExists   bool
		expectedGoType string
	}{
		{
			name:           "Timestamp",
			protoFullName:  "google.protobuf.Timestamp",
			expectExists:   true,
			expectedGoType: "time.Time",
		},
		{
			name:           "Any",
			protoFullName:  "google.protobuf.Any",
			expectExists:   true,
			expectedGoType: "[]byte",
		},
		{
			name:          "Unknown",
			protoFullName: "google.protobuf.Unknown",
			expectExists:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Check if mapping exists in registry
			mapping, exists := WellKnownTypes.Get(tt.protoFullName)
			if exists != tt.expectExists {
				t.Errorf("Expected exists=%v for %q, got %v",
					tt.expectExists, tt.protoFullName, exists)
				return
			}

			if exists && mapping.TargetType != tt.expectedGoType {
				t.Errorf("Expected GoType=%q for %q, got %q",
					tt.expectedGoType, tt.protoFullName, mapping.TargetType)
			}
		})
	}
}

func TestRegisterWellKnownType(t *testing.T) {
	original := WellKnownTypes
	WellKnownTypes = newWellKnownTypes()
	defer func() { WellKnownTypes = original }()

	// Register a custom type
	WellKnownTypes.Register("test.CustomType", "CustomGoType", "example.com/custom", false)

	// Verify it was registered
	mapping, exists := WellKnownTypes.Get("test.CustomType")
	if !exists {
		t.Error("Expected custom type to be registered")
		return
	}

	if mapping.TargetType != "CustomGoType" {
		t.Errorf("Expected TargetType=CustomGoType, got %q", mapping.TargetType)
	}

	if mapping.ImportPath != "example.com/custom" {
		t.Errorf("Expected ImportPath=example.com/custom, got %q", mapping.ImportPath)
	}
}

// Note: ProtoFieldToGoType testing requires actual protogen.Field structures
// which depend on complex proto descriptors that are difficult to mock.
// This function is tested indirectly via integration tests in the GORM
// and Datastore generators, which use real proto files.
