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
)

const standaloneStaticV2CGORefusalSource = `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`

func TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "main.tetra")
	if err := os.WriteFile(entry, []byte(standaloneStaticV2CGORefusalSource), 0o600); err != nil {
		t.Fatal(err)
	}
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
			want := []byte("prior output must remain unchanged")
			if test.existing {
				if err := os.WriteFile(output, want, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := compiler.BuildFileWithStatsOpt(
				entry, output, "linux-x64", compiler.BuildOptions{Jobs: 1, Emit: compiler.EmitExe},
			)
			if err == nil || !strings.Contains(err.Error(), wantRefusal) {
				t.Fatalf("Auto closed Island did not reach the cgo admission gate: %v", err)
			}
			got, readErr := os.ReadFile(output)
			if test.existing {
				if readErr != nil || !bytes.Equal(got, want) {
					t.Fatalf("cgo refusal changed the prior output: %v", readErr)
				}
			} else if !errors.Is(readErr, os.ErrNotExist) {
				t.Fatalf("cgo refusal created an output: %v", readErr)
			}
		})
	}
}
