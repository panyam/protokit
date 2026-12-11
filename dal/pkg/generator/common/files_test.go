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

func TestGenerateConverterFilename(t *testing.T) {
	tests := []struct {
		name      string
		protoPath string
		expected  string
	}{
		{
			name:      "GORM converter - preserves directory",
			protoPath: "gorm/user.proto",
			expected:  "gorm/user_converters.go",
		},
		{
			name:      "Datastore converter - preserves directory",
			protoPath: "dal/v1/book.proto",
			expected:  "dal/v1/book_converters.go",
		},
		{
			name:      "Simple converter - no directory",
			protoPath: "message.proto",
			expected:  "message_converters.go",
		},
		{
			name:      "Multi-service converter 1",
			protoPath: "likes/v1/gorm.proto",
			expected:  "likes/v1/gorm_converters.go",
		},
		{
			name:      "Multi-service converter 2",
			protoPath: "tags/v1/gorm.proto",
			expected:  "tags/v1/gorm_converters.go",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GenerateConverterFilename(tt.protoPath)
			if result != tt.expected {
				t.Errorf("GenerateConverterFilename(%q) = %q; want %q",
					tt.protoPath, result, tt.expected)
			}
		})
	}
}

// Note: GroupMessagesByFile testing requires actual proto descriptors
// which is complex to mock. This function is tested indirectly via
// integration tests in the GORM and Datastore generators.
