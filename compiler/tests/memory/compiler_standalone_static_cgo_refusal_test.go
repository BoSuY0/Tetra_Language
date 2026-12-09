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
	t.Parallel()
	checkStandaloneStaticV2CGORefusal(t, "u8", compiler.MemoryRuntimeAuto)
	for _, element := range []string{"u8", "u16", "i32", "bool"} {
		if element != "u8" {
			t.Run(element+"/auto", func(t *testing.T) {
				checkStandaloneStaticV2CGORefusal(t, element, compiler.MemoryRuntimeAuto)
			})
		}
		t.Run(element+"/explicit", func(t *testing.T) {
			checkStandaloneStaticV2CGORefusal(t, element, compiler.MemoryRuntimeV2)
		})
	}
}

func checkStandaloneStaticV2CGORefusal(
	t *testing.T, element string, policy compiler.MemoryRuntimePolicy,
) {
	t.Helper()
	root := t.TempDir()
	entry := filepath.Join(root, "main.tetra")
	source := strings.ReplaceAll(standaloneStaticV2CGORefusalSource, "u8", element)
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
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
			opt := compiler.BuildOptions{
				Jobs: 1, Emit: compiler.EmitExe, MemoryRuntimePolicy: policy,
			}
			_, err := compiler.BuildFileWithStatsOpt(
				entry, output, "linux-x64", opt,
			)
			if err == nil || !strings.Contains(err.Error(), wantRefusal) {
				t.Fatalf("closed Island did not reach the cgo admission gate: %v", err)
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
