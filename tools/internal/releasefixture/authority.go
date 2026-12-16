package releasefixture

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/internal/strictjson"
)

func File(t testing.TB, archive, path string) []byte {
	t.Helper()
	data, err := fs.ReadFile(Archive(t, archive), path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Authority reconstructs the document set from the registry rather than
// registering the historical line exceptions against today's source tree.
func Authority(t *testing.T, repo string) string {
	t.Helper()
	root := Root(t, "authority")
	type row struct {
		Path string `json:"path"`
	}
	for _, name := range []string{
		"v1-authority-block-registry.v1.json",
		"v1-security-authority-graph.v1.json",
		"v1-authority-line-length-bindings.v1.json",
	} {
		var inputs struct {
			Documents []row `json:"documents"`
			Nodes     []row `json:"nodes"`
		}
		raw, err := os.ReadFile(filepath.Join(root, "docs/contracts/release", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := strictjson.DecodeExtensible(raw, &inputs, strictjson.DefaultLimits()); err != nil {
			t.Fatal(err)
		}
		for _, entry := range append(inputs.Documents, inputs.Nodes...) {
			Copy(t, repo, root, entry.Path)
		}
	}
	Copy(t, repo, root, "tools/go.mod", "tools/go.sum",
		"docs/architecture/broker_worker_stack_geometry_v1.md")
	EnsureLock(t, root)
	return root
}
