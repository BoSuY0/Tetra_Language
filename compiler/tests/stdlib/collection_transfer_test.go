package stdlib_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestNativeGrowthOfOwnedCollectionBacking(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	for _, lane := range []string{"normal", "optimized"} {
		t.Run(lane, func(t *testing.T) {
			entry := testkit.RepoPath(t, "examples", "stdlib", "collection_growth.tetra")
			output := filepath.Join(t.TempDir(), "collection-growth")
			opt := compiler.BuildOptions{
				Jobs: 1, ReleaseOptimize: lane == "optimized", MemoryRuntimeV2: true,
			}
			if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			// Four backings, four strings, and three rows with two owned fields each.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, output, 0, 4+4+3*2)
		})
	}
}

func TestNativeCollectionTransferChecksOperands(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native transfer checks require Linux x86-64")
	}
	const source = `func main() -> Int uses alloc, mem:
    var source: []String = core.collection_new<String>(2)
    var destination: []String = core.collection_new<String>(2)
    let first: String = core.string_copy("first")
    source[0] = first
INSERT
    core.collection_transfer(TARGET, TO, source, FROM, COUNT)
    return 42
`
	const occupied = `    let a: String = core.string_copy("second")
    let b: String = core.string_copy("occupied")
    source[1] = a
    destination[1] = b`
	for _, row := range []struct {
		name, target, to, from, count, insert, refusal string
	}{
		{"negative count", "destination", "0", "0", "-1", "", ""},
		{"source range", "destination", "0", "2", "1", "", ""},
		{"destination range", "destination", "2", "0", "1", "", ""},
		{"empty source record", "destination", "0", "0", "2", "", ""},
		{"live destination record", "destination", "0", "0", "2", occupied, ""},
		{"same owner", "source", "0", "0", "1", "", "used more than once"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "transfer.tetra"), filepath.Join(dir, "transfer")
			replace := strings.NewReplacer(
				"TARGET", row.target, "TO", row.to, "FROM", row.from,
				"COUNT", row.count, "INSERT", row.insert,
			)
			if err := os.WriteFile(input, []byte(replace.Replace(source)), 0o600); err != nil {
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
