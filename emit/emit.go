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

// Package emit plans the files a generator writes and creates them on the protogen plugin.
// A Plan lists one FileSpec per output file. A FileSet creates each planned file once, and lets
// the generator find files by logical name or type to render into.
package emit

import (
	"fmt"
	"log"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
)

// FileSpec describes one output file: the logical name a generator finds it by, its path, a
// type for grouping, whether Validate requires it, and data for whoever renders it.
type FileSpec struct {
	// Logical name for this file (used for getting templates and data)
	Name string // e.g., "wasm", "client", "interfaces", "factory"

	// Actual output filename (decided by generator)
	Filename string // e.g., "library/v1/library_v1.wasm.go", "LibraryClient.ts"

	// File type for template selection and data building
	Type string // e.g., "wasm", "client", "interfaces", "models", "factory"

	// Whether this file is required or optional
	Required bool // If true, generation fails if template/data unavailable

	// Additional metadata for template data building
	Metadata map[string]any // Optional metadata for complex generation scenarios
}

// Plan represents the complete plan for files to be generated for a package.
// This is created by generators during the planning phase.
type Plan struct {
	PackageName string     // Package this plan is for
	Specs       []FileSpec // All files to be generated
}

// FileSet represents a collection of protogen GeneratedFile objects
// that correspond to a Plan. This is created by generators and passed to renderers.
type FileSet struct {
	Files map[string]*protogen.GeneratedFile // Maps FileSpec.Name to GeneratedFile
	Plan  *Plan                              // Original plan this set was created from
}

// NewFileSet creates a new file set from a plan without creating protogen files yet.
// Call CreateFiles() after all artifact mapping decisions are made.
func NewFileSet(plan *Plan) *FileSet {
	files := make(map[string]*protogen.GeneratedFile)

	// Initialize map with nil values - files will be created later
	for _, spec := range plan.Specs {
		files[spec.Name] = nil
	}

	return &FileSet{
		Files: files,
		Plan:  plan,
	}
}

// CreateFiles creates the actual protogen.GeneratedFile objects using the plugin.
// This should be called after all artifact mapping decisions are finalized.
func (gfs *FileSet) CreateFiles(plugin *protogen.Plugin) error {
	for _, spec := range gfs.Plan.Specs {
		if gfs.Files[spec.Name] == nil {
			file := plugin.NewGeneratedFile(spec.Filename, "")
			log.Printf("Created GeneratedFile: %s -> %p", spec.Filename, file)
			gfs.Files[spec.Name] = file
		}
	}
	return nil
}

// File returns the GeneratedFile for a given logical file name.
// Returns nil if the file wasn't planned.
func (gfs *FileSet) File(name string) *protogen.GeneratedFile {
	return gfs.Files[name]
}

// HasFile checks if a file with the given logical name exists in the set.
func (gfs *FileSet) HasFile(name string) bool {
	_, exists := gfs.Files[name]
	return exists
}

// FilesByType returns all files of a specific type.
// This is useful for batch operations on similar files.
func (gfs *FileSet) FilesByType(fileType string) map[string]*protogen.GeneratedFile {
	result := make(map[string]*protogen.GeneratedFile)

	for _, spec := range gfs.Plan.Specs {
		if spec.Type == fileType {
			// Include files that were planned for this type, even if GeneratedFile is nil (for testing)
			result[spec.Name] = gfs.Files[spec.Name]
		}
	}

	return result
}

// Spec returns the FileSpec for a given file name.
// This is useful for accessing metadata and other file specification details.
func (gfs *FileSet) Spec(name string) *FileSpec {
	for _, spec := range gfs.Plan.Specs {
		if spec.Name == name {
			return &spec
		}
	}
	return nil
}

// RequiredFiles returns only the files marked as required.
// This helps ensure critical files are always generated.
func (gfs *FileSet) RequiredFiles() map[string]*protogen.GeneratedFile {
	result := make(map[string]*protogen.GeneratedFile)

	for _, spec := range gfs.Plan.Specs {
		if spec.Required {
			// Include required files that were planned, even if GeneratedFile is nil (for testing)
			result[spec.Name] = gfs.Files[spec.Name]
		}
	}

	return result
}

// Validate ensures all required files were created and are ready for rendering.
func (gfs *FileSet) Validate() error {
	for _, spec := range gfs.Plan.Specs {
		if spec.Required {
			if file := gfs.Files[spec.Name]; file == nil {
				return fmt.Errorf("required file '%s' (%s) was not created", spec.Name, spec.Filename)
			}
		}
	}

	return nil
}

// Filenames returns all filenames from the file set.
// This is useful for logging and debugging.
func (gfs *FileSet) Filenames() []string {
	var filenames []string
	for _, spec := range gfs.Plan.Specs {
		filenames = append(filenames, spec.Filename)
	}
	return filenames
}

// FilenameFromProto replaces protoPath's .proto extension with suffix:
// FilenameFromProto("library/v1/book.proto", "_gorm.go") is "library/v1/book_gorm.go". A path
// without .proto keeps all of it.
func FilenameFromProto(protoPath, suffix string) string {
	if idx := strings.LastIndex(protoPath, ".proto"); idx != -1 {
		protoPath = protoPath[:idx]
	}
	return protoPath + suffix
}
