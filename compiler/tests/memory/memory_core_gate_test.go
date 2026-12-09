package memory_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMemoryRuntimeV2GateRejectsMissingOrSubstitutedOwnerFixture(t *testing.T) {
	t.Parallel()
	repoRoot := memoryCoreV2GateRepoRoot(t)
	gateBytes, err := os.ReadFile(filepath.Join(
		repoRoot,
		"scripts",
		"release",
		"memory",
		"memory-core-v2-gate.sh",
	))
	if err != nil {
		t.Fatalf("read Memory Core v2 gate: %v", err)
	}

	for _, test := range []struct {
		name       string
		fixture    string
		diagnostic string
	}{
		{
			name:       "missing exact fixture",
			fixture:    "compiler/tests/fixtures/memory_owner_return_v1.tetra",
			diagnostic: "memory_core_v2_gate: fixture does not exist: compiler/tests/fixtures/memory_owner_return_v1.tetra",
		},
		{
			name:       "substituted fixture",
			fixture:    "compiler/tests/fixtures/substitute.tetra",
			diagnostic: "memory_core_v2_gate: --fixture must equal compiler/tests/fixtures/memory_owner_return_v1.tetra",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			gatePath := filepath.Join(root, "scripts", "release", "memory", "memory-core-v2-gate.sh")
			if err := os.MkdirAll(filepath.Dir(gatePath), 0o755); err != nil {
				t.Fatalf("create gate directory: %v", err)
			}
			if err := os.WriteFile(gatePath, gateBytes, 0o755); err != nil {
				t.Fatalf("write gate copy: %v", err)
			}

			cmd := exec.Command(
				"bash",
				"scripts/release/memory/memory-core-v2-gate.sh",
				"--report-dir",
				filepath.Join(root, "report"),
				"--fixture",
				test.fixture,
			)
			cmd.Dir = root
			output, err := cmd.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
				t.Fatalf("gate exit = %v, want exit 2\n%s", err, output)
			}
			text := string(output)
			if strings.Contains(text, "unknown option --fixture") {
				t.Fatalf("gate ignored its frozen fixture interface:\n%s", text)
			}
			if !strings.Contains(text, test.diagnostic) {
				t.Fatalf("gate output lacks %q:\n%s", test.diagnostic, text)
			}
		})
	}
}

func memoryCoreV2GateRepoRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not resolve the Memory Core v2 gate test path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
}
