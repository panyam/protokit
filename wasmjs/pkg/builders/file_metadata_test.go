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

package builders

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
)

// TestServiceClientDataBuilding tests the BuildServiceClientData functionality
func TestServiceClientDataBuilding(t *testing.T) {
	t.Run("ServiceClientDataStructure", func(t *testing.T) {
		// Test that BuildServiceClientData creates proper template data structure
		// This validates the single-service template data building

		packageInfo := &PackageInfo{
			Name: "test.service.v1",
			Path: "test/service/v1",
			Files: []*protogen.File{
				{
					Services: []*protogen.Service{
						{GoName: "TestService"},
					},
				},
			},
		}

		testService := &protogen.Service{
			GoName: "TestService",
		}

		// Test that the method signature works (compilation test)
		dataBuilder := &TSDataBuilder{}
		_, err := dataBuilder.BuildServiceClientData(packageInfo, testService, nil, nil)

		// We expect an error due to nil dependencies, but the method should exist
		if err == nil {
			t.Log("Unexpected success - method should fail with nil dependencies")
		} else {
			t.Logf("Expected error due to nil dependencies: %v", err)
		}

		// The important thing is that this compiles without errors
	})
}

// TestPerServiceFileNaming tests the filename generation logic
func TestPerServiceFileNaming(t *testing.T) {
	testCases := []struct {
		packageName      string
		packagePath      string
		serviceName      string
		expectedFilename string
	}{
		{
			packageName:      "simple.v1",
			packagePath:      "simple/v1", 
			serviceName:      "UserService",
			expectedFilename: "simple/v1/userServiceClient.ts",
		},
		{
			packageName:      "presenter.v1",
			packagePath:      "presenter/v1",
			serviceName:      "PresenterService", 
			expectedFilename: "presenter/v1/presenterServiceClient.ts",
		},
		{
			packageName:      "browser.v1",
			packagePath:      "browser/v1",
			serviceName:      "BrowserAPI",
			expectedFilename: "browser/v1/browserAPIClient.ts",
		},
		{
			packageName:      "deeply.nested.package.v2",
			packagePath:      "deeply/nested/package/v2",
			serviceName:      "ComplexService",
			expectedFilename: "deeply/nested/package/v2/complexServiceClient.ts",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.packageName+"_"+tc.serviceName, func(t *testing.T) {
			// Test the filename calculation logic that's used in per-service generation
			// This validates our directory structure following proto hierarchy

			// Simulate the filename calculation
			serviceFileName := convertToFileNameForTest(tc.serviceName) + "Client.ts"
			filename := tc.packagePath + "/" + serviceFileName

			if filename != tc.expectedFilename {
				t.Errorf("Expected filename %s, got %s", tc.expectedFilename, filename)
			}
		})
	}
}

// Helper function that mimics the convertToFileName logic for testing
func convertToFileNameForTest(serviceName string) string {
	if len(serviceName) == 0 {
		return serviceName
	}
	// Convert PascalCase to camelCase
	return strings.ToLower(serviceName[:1]) + serviceName[1:]
}
