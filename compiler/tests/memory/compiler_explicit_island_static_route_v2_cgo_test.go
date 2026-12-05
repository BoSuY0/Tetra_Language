//go:build linux && amd64 && cgo

package memory_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "main.tetra")
	testkit.WriteFiles(t, root, map[string]string{"main.tetra": explicitIslandStaticSourceV2})
	const wantRefusal = "RTM1011 unsupported_target_privilege: standalone static V2 requires " +
		"linux/amd64 without cgo"
	for _, test := range []struct {
		name     string
		existing bool
	}{
		{name: "existing output", existing: true},
		{name: "absent output"},
	} {
		t.Run(test.name, func(t *testing.T) {
			output := filepath.Join(root, strings.ReplaceAll(test.name, " ", "-"))
			want := []byte("existing executable must remain unchanged")
			if test.existing {
				if err := os.WriteFile(output, want, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := compiler.BuildFileWithStatsOpt(
				entry, output, "linux-x64",
				compiler.BuildOptions{
					Jobs: 1, Emit: compiler.EmitExe, MemoryRuntimePolicy: compiler.MemoryRuntimeV2,
				},
			)
			if err == nil || !strings.Contains(err.Error(), wantRefusal) {
				t.Fatalf("explicit closed Island did not reach V2 cgo gate: %v", err)
			}
			got, readErr := os.ReadFile(output)
			if test.existing {
				if readErr != nil || !bytes.Equal(got, want) {
					t.Fatalf("cgo refusal changed existing output: %v", readErr)
				}
			} else if !errors.Is(readErr, os.ErrNotExist) {
				t.Fatalf("cgo refusal created output: %v", readErr)
			}
		})
	}
}
