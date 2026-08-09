package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWorkspaceModules(t *testing.T) {
	if os.Getenv("TETRA_WORKSPACE_MODULES_SUBPROCESS") == "1" {
		t.Skip("skip recursive workspace module check in subprocess")
	}

	root := repoRoot(t)
	modules := []string{"compiler", "cli", "tools"}

	for _, module := range modules {
		module := module
		t.Run(module, func(t *testing.T) {
			stableTmpRoot, err := os.UserCacheDir()
			if err != nil || stableTmpRoot == "" {
				t.Fatalf("resolve persistent user cache: %v", err)
			}
			stableTmpDir := filepath.Join(
				stableTmpRoot,
				"tetra-language",
				"tmp-workspace-modules-"+module,
			)
			if err := os.RemoveAll(stableTmpDir); err != nil {
				t.Fatalf("clean stable module tmp %s: %v", stableTmpDir, err)
			}
			if err := os.MkdirAll(stableTmpDir, 0o755); err != nil {
				t.Fatalf("create stable module tmp %s: %v", stableTmpDir, err)
			}
			t.Cleanup(func() {
				if err := os.RemoveAll(stableTmpDir); err != nil {
					t.Logf("clean stable module tmp %s: %v", stableTmpDir, err)
				}
			})
			// The canonical CI script already executes every module's full test
			// suite. Keep this check focused on workspace/module compilation so
			// tools tests do not recursively run the compiler and CLI suites.
			cmd := exec.Command(
				"go", "test", "./...", "-run", "^$", "-count=1", "-timeout=10m",
			)
			cmd.Dir = filepath.Join(root, module)
			cmd.Env = append(os.Environ(),
				"TETRA_WORKSPACE_MODULES_SUBPROCESS=1",
				"GOTMPDIR="+stableTmpDir,
				"TMPDIR="+stableTmpDir,
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("module %s tests failed:\n%s", module, out)
			}
		})
	}
}
