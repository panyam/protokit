// Copyright 2026 Sri Panyam
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package generators

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/types/pluginpb"

	"github.com/panyam/protokit/dal/pkg/builders"
	"github.com/panyam/protokit/filter"
	"github.com/panyam/protokit/testutil"
)

// generate runs the DAL generator for postgres on one file and returns the response.
func generate(t *testing.T, msg testutil.TestMessage) *pluginpb.CodeGeneratorResponse {
	t.Helper()
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{
		Files: []testutil.TestFile{{
			Name:     "addr/v1/addr.proto",
			Pkg:      "addr.v1",
			Messages: []testutil.TestMessage{msg},
		}},
	})
	criteria, err := filter.Parse(filter.Flags{})
	if err != nil {
		t.Fatal(err)
	}
	config := &builders.GenerationConfig{DALExportPath: ".", Datastores: "postgres", PackageName: "dal"}
	if err := NewDALGenerator(plugin).Generate(config, criteria); err != nil {
		t.Fatal(err)
	}
	resp := plugin.Response()
	if resp.GetError() != "" {
		t.Fatal(resp.GetError())
	}
	if len(resp.File) != 1 {
		t.Fatalf("got %d files, want 1", len(resp.File))
	}
	return resp
}

// TestSQLConverterColumnsMatchGORM checks the column list of a ToRow converter. Each default
// column follows GORM's naming of the Go field, so a table AutoMigrate made has these columns.
func TestSQLConverterColumnsMatchGORM(t *testing.T) {
	resp := generate(t, testutil.TestMessage{
		Name: "Address",
		Fields: []testutil.TestField{
			{Name: "id", Number: 1, TypeName: "string"},
			{Name: "line2_name", Number: 2, TypeName: "string"},
			{Name: "md5sum", Number: 3, TypeName: "string"},
		},
	})
	src := resp.File[0].GetContent()
	for _, col := range []string{`"id",`, `"line2_name",`, `"md5_sum",`} {
		if !strings.Contains(src, col) {
			t.Errorf("generated columns lack %s:\n%s", col, src)
		}
	}
}

// TestOutputPathIsClean checks the generated file's name against protoc's rule: relative, with
// no "." or ".." element. The default dal_export_path is ".".
func TestOutputPathIsClean(t *testing.T) {
	resp := generate(t, testutil.TestMessage{
		Name:   "Address",
		Fields: []testutil.TestField{{Name: "id", Number: 1, TypeName: "string"}},
	})
	if got, want := resp.File[0].GetName(), "github.com/test/gen/go/addr/v1/addr_postgres.go"; got != want {
		t.Errorf("file name = %q, want %q", got, want)
	}
}
