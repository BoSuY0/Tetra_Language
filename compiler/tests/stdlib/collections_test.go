package stdlib_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeScalarCollections(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the collection fixture uses Linux x86-64 owned slice allocation")
	}
	for _, lane := range []string{"auto", "memory-v2", "legacy"} {
		t.Run(lane, func(t *testing.T) {
			file := testkit.RepoPath(t, "examples", "cli", "stdlib", "production_collections.tetra")
			program := filepath.Join(t.TempDir(), "collections")
			opt := compiler.BuildOptions{
				Jobs: 1, ReleaseOptimize: true, MemoryRuntimeV2: lane == "memory-v2",
			}
			if lane == "legacy" {
				opt.MemoryRuntimePolicy = compiler.MemoryRuntimeLegacy
			}
			if _, err := compiler.BuildFileWithStatsOpt(file, program, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			run(t, program, 0, "")
		})
	}
}

func TestNativeSortOwnedCollections(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	for _, lane := range []string{"normal", "optimized"} {
		t.Run(lane, func(t *testing.T) {
			file := testkit.RepoPath(t, "examples", "cli", "stdlib", "owned_sort.tetra")
			program := filepath.Join(t.TempDir(), "owned-sort")
			opt := compiler.BuildOptions{Jobs: 1, ReleaseOptimize: lane == "optimized",
				MemoryRuntimeV2: true}
			if _, err := compiler.BuildFileWithStatsOpt(file, program, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			// Two backings, four Strings, and two independently owned values per row.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, program, 0, 2+4+2*32)
		})
	}
}

func TestNativeCollectionSwapChecksOperands(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native swap checks require Linux x86-64")
	}
	const source = `func exchange(values: inout []String) -> Int uses mem:
    core.collection_swap(values, INDEX, 1)
    return 42
func main() -> Int uses alloc, mem:
    var values: []String = core.collection_new<String>(2)
    let first: String = "full".copy()
    values[0] = first
    return exchange(values)
`
	for _, row := range []struct {
		name, index, receiver, refusal string
	}{
		{"negative index", "-1", "inout", ""},
		{"index past end", "2", "inout", ""},
		{"empty record", "0", "inout", ""},
		{"borrowed receiver", "0", "borrow", "cannot be passed as inout"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "swap.tetra"), filepath.Join(dir, "swap")
			code := strings.NewReplacer("INDEX", row.index, "inout", row.receiver).Replace(source)
			if err := os.WriteFile(input, []byte(code), 0o600); err != nil {
				t.Fatal(err)
			}
			opt := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt)
			if row.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), row.refusal) {
					t.Fatalf("expected %q, got %v", row.refusal, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			run(t, output, 1, "")
		})
	}
}
