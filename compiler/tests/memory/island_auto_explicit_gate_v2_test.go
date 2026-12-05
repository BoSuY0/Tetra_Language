package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestIslandAutoClosedProductSuccessorV2(t *testing.T) {
	t.Parallel()
	for _, source := range []struct {
		name, text string
	}{
		{"scoped", autoIslandClosedLiteralSourceV2},
		{"direct", `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        drop(owner)
        return 0
`},
	} {
		t.Run(source.name, func(t *testing.T) {
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize), func(t *testing.T) {
						dir := t.TempDir()
						input := filepath.Join(dir, "main.tetra")
						output := filepath.Join(dir, "main")
						if err := os.WriteFile(input, []byte(source.text), 0o600); err != nil {
							t.Fatal(err)
						}
						_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
							compiler.BuildOptions{
								Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeAuto,
								IslandsDebug: debug, ReleaseOptimize: optimize,
							})
						if err != nil {
							t.Fatalf("closed Auto Island build: %v", err)
						}
						testkit.RequireIslandNativeReleaseV2(t, output, 0, "")
					})
				}
			}
		})
	}
}
