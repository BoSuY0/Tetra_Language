package stdlib_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestNativeScalarCollections(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the collection fixture uses Linux x86-64 owned slice allocation")
	}
	for _, lane := range []string{"auto", "memory-v2"} {
		t.Run(lane, func(t *testing.T) {
			file := testkit.RepoPath(t, "examples", "stdlib", "production_collections.tetra")
			program := filepath.Join(t.TempDir(), "collections")
			opt := compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true, MemoryRuntimeV2: lane != "auto"}
			if _, err := compiler.BuildFileWithStatsOpt(file, program, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			run(t, program, 0, "")
		})
	}
}
