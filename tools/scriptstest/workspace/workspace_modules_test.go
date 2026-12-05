package workspace

import (
	"encoding/json"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceModules(t *testing.T) {
	root := repoRoot(t)
	want := map[string]string{
		"tetra_language":          root,
		"tetra_language/compiler": filepath.Join(root, "compiler"),
		"tetra_language/cli":      filepath.Join(root, "cli"),
		"tetra_language/tools":    filepath.Join(root, "tools"),
	}
	modules := exec.Command("go", "list", "-mod=readonly", "-m", "-json")
	modules.Dir = root
	raw, err := modules.CombinedOutput()
	if err != nil {
		t.Fatalf("resolve Go workspace: %v\n%s", err, raw)
	}
	seen := make(map[string]bool, len(want))
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	for {
		var module struct {
			Path, Dir, GoMod string
			Main             bool
		}
		if err := decoder.Decode(&module); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatal(err)
		}
		dir, exists := want[module.Path]
		if !exists || seen[module.Path] || !module.Main || dir != module.Dir ||
			module.GoMod != filepath.Join(dir, "go.mod") {
			t.Fatalf("unexpected workspace module: %+v", module)
		}
		seen[module.Path] = true
	}
	for _, path := range []string{
		"tetra_language", "tetra_language/compiler", "tetra_language/cli", "tetra_language/tools",
	} {
		if !seen[path] {
			t.Fatalf("workspace omits %s", path)
		}
		t.Run(path, func(t *testing.T) {
			// The canonical gate builds and runs these packages. This test checks
			// that Go can resolve the package and test imports from each module.
			cmd := exec.Command("go", "list", "-mod=readonly", "-test", "./...")
			cmd.Dir = want[path]
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.HasPrefix(string(out), path) {
				t.Fatalf("resolve packages for %s: %v\n%s", path, err, out)
			}
		})
	}
}
