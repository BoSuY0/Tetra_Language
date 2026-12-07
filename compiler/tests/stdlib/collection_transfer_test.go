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
			// Twelve backings, ten strings, and six rows with two owned fields each.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, output, 0, 12+10+6*2)
		})
	}
}

func TestManagedCollectionResizeRejectsUnprovenOwners(t *testing.T) {
	const fresh = `func fresh(items: inout []String, size: Int) -> []String
uses alloc, mem:
    var result: []String = core.collection_new<String>(size)
    core.collection_transfer(result, 0, items, 0, 1)
    return result
`
	const carrier = `struct Carrier<T>:
    used: Int
    items: []T
func grow<T>(value: inout Carrier<T>, size: Int) -> Int
uses alloc, mem:
    return resize(value.items, size)
`
	const source = `EXTRA
PRODUCER
func resize(items: inout []String, size: Int) -> IntTHROWS
uses alloc, mem:
    items = fresh(items, size)
    return items.len

func main() -> Int
uses alloc, mem:
    var items: []String = core.collection_new<String>(1)
    let value: String = core.string_copy("held")
    items[0] = value
CALLER
`
	for _, row := range []struct {
		name, producer, throws, extra, caller, refusal string
	}{
		{
			name: "aliased producer result",
			producer: `func fresh(items: inout []String, size: Int) -> []String:
    return items
`,
			caller:  "    return resize(items, 2)",
			refusal: "requires a checked direct fresh slice producer",
		},
		{
			name:    "throwing writeback",
			throws:  " throws Int",
			caller:  "    return resize(items, 2)",
			refusal: "throwing transaction proof is unavailable",
		},
		{
			name: "borrowed element view",
			caller: `    let view = core.string_borrow(items[0])
    return resize(items, 2) + view.len`,
			refusal: "local 'view' has no disjoint-owner proof",
		},
		{
			name: "inout view without a release claim",
			extra: `func forward(items: inout []String) -> Int
uses alloc, mem:
    return resize(items, 2)
`,
			caller:  "    return forward(items)",
			refusal: "requires a named local owner",
		},
		{
			name:  "carrier alias survives writeback",
			extra: carrier,
			caller: `    var owner = Carrier<String>(used: 1, items: core.collection_new<String>(1))
    let view = owner
    return grow<String>(owner, 2) + view.items.len`,
			refusal: "local 'view' has no disjoint-owner proof",
		},
		{
			name:  "carrier backing belongs to another binding",
			extra: carrier,
			caller: `    var owner = Carrier<String>(used: 1, items: items)
    return grow<String>(owner, 2)`,
			refusal: "requires a named local owner",
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			producer := row.producer
			if producer == "" {
				producer = fresh
			}
			replace := strings.NewReplacer("PRODUCER", producer, "THROWS", row.throws,
				"EXTRA", row.extra, "CALLER", row.caller)
			dir := t.TempDir()
			input, output := filepath.Join(dir, "resize.tetra"), filepath.Join(dir, "resize")
			if err := os.WriteFile(input, []byte(replace.Replace(source)), 0o600); err != nil {
				t.Fatal(err)
			}
			opt := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt)
			if err == nil || !strings.Contains(err.Error(), row.refusal) {
				t.Fatalf("expected %q, got %v", row.refusal, err)
			}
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
