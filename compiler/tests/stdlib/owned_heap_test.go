package stdlib_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeOwnedBinaryHeap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	fixture := testkit.RepoPath(t, "examples", "cli", "stdlib", "owned_heap.tetra")
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "owned-heap")
			opt := compiler.BuildOptions{
				Jobs: 1, ReleaseOptimize: lane == "optimized", MemoryRuntimeV2: lane != "auto",
			}
			if _, err := compiler.BuildFileWithStatsOpt(fixture, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			// Five nonempty backings, 23 jobs with two owned fields each, and four strings.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 5+23*2+4)
		})
	}
}

func TestOwnedBinaryHeapRejectsChangesWithLiveElement(t *testing.T) {
	const prefix = `module app
import lib.core.collections.heap as heap

func main() -> Int uses alloc, mem:
    var values = heap.new<String>()
    let initial = "live".copy()
    heap.push<String>(values, initial)
    let other = "another".copy()
    let top = heap.peek<String>(values)
`
	const end = `    if let item = top:
        return item.len - 4
    return 1
`
	for _, row := range []struct{ name, action string }{
		{"push", "    heap.push<String>(values, other)\n"},
		{"pop", "    let result = heap.pop<String>(values)\n"},
		{"reserve", "    heap.reserve<String>(values, 5)\n"},
		{"clear", "    heap.clear<String>(values)\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildVectorFixture(t, prefix+row.action+end, "normal")
			if err == nil || !strings.Contains(err.Error(), "no disjoint-owner proof") {
				t.Fatalf("want a live borrow refusal, got %v", err)
			}
		})
	}
}
