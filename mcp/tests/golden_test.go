package tests

import (
	"bytes"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	"github.com/panyam/protokit/mcp/tests/internal/request"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

// goldenSets pairs each captured request with the folder its output is compared against.
// The other tests compile gen/go. googleapis' output is generated with package_suffix=mcp, so
// gen/googleapis holds packages that import genproto's types, and go vet compiles them.
var goldenSets = []struct{ request, dir string }{
	{"testdata/requests/fixtures.json", "gen/go"},
	{"testdata/requests/googleapis.json", "gen/googleapis"},
}

// TestGeneratedGoldens replays each request buf captured into a fresh protoc-gen-mcp and
// compares every .pb.mcp.go it writes with the committed copy. A template change that nobody
// regenerated fails here. Run with -update to accept the new output (#47).
func TestGeneratedGoldens(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "protoc-gen-mcp")
	build := exec.Command("go", "build", "-o", bin, "github.com/panyam/protokit/mcp/cmd/protoc-gen-mcp")
	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))

	for _, set := range goldenSets {
		t.Run(filepath.Base(set.request), func(t *testing.T) {
			got := runPlugin(t, bin, set.request)
			if *update {
				writeGoldens(t, set.dir, got)
			}
			want := readGoldens(t, set.dir)
			assert.Equal(t, sortedKeys(want), sortedKeys(got), "generated files")
			for name, src := range got {
				if w, ok := want[name]; ok && w != src {
					t.Errorf("%s/%s differs from the generator's output; run go test -run TestGeneratedGoldens -update to accept it", set.dir, name)
				}
				// Projects run gofmt over the code they generate, so the output has to pass it.
				formatted, err := format.Source([]byte(src))
				require.NoError(t, err, name)
				if string(formatted) != src {
					t.Errorf("%s isn't gofmt-clean", name)
				}
			}
		})
	}
}

// runPlugin feeds a captured request to bin and returns the files it writes, by name.
func runPlugin(t *testing.T, bin, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	req, err := request.Decode(data)
	require.NoError(t, err)
	in, err := proto.Marshal(req)
	require.NoError(t, err)

	cmd := exec.Command(bin)
	cmd.Stdin = bytes.NewReader(in)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	require.NoError(t, cmd.Run(), stderr.String())

	resp := &pluginpb.CodeGeneratorResponse{}
	require.NoError(t, proto.Unmarshal(stdout.Bytes(), resp))
	require.Equal(t, "", resp.GetError())
	files := map[string]string{}
	for _, f := range resp.File {
		files[f.GetName()] = f.GetContent()
	}
	require.True(t, len(files) > 0, "no files generated")
	return files
}

// readGoldens returns every .pb.mcp.go under dir, keyed by its path relative to dir.
func readGoldens(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return files
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".pb.mcp.go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	require.NoError(t, err)
	return files
}

// writeGoldens replaces the .pb.mcp.go files under dir with files.
func writeGoldens(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name := range readGoldens(t, dir) {
		require.NoError(t, os.Remove(filepath.Join(dir, name)))
	}
	for name, src := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(src), 0o644))
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
