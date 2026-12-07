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

func TestNativeOwnedVectorClearRetainsCapacity(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app
import lib.core.collections.vector as vector

struct Row:
    key: Int
    label: String
    payload: []u8

func reset(values: inout vector.Vec<Row>) -> Int uses mem:
    return vector.clear<Row>(values)

func main() -> Int uses alloc, mem:
    var values = vector.with_capacity<Row>(7)
    reset(values)
    for i in 0..<3:
        let row = Row(key: i, label: "old".copy(), payload: core.make_u8(2))
        if !vector.push<Row>(values, row):
            return 1
    reset(values)
    if values.len != 0 || vector.capacity<Row>(values) != 7:
        return 2
    reset(values)
    let replacement = Row(key: 4, label: "new".copy(), payload: core.make_u8(1))
    if !vector.push<Row>(values, replacement):
        return 3
    let view = vector.as_slice<Row>(values)
    if view.len != 1 || view[0].key != 4 || view[0].label.len != 3:
        return 4
    return 0
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorClearFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			// One backing and two owned fields per row. Clear does not allocate.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 1+4*2)
		})
	}
}

func TestOwnedVectorClearRejectsAliases(t *testing.T) {
	const source = `module app
import lib.core.collections.vector as vector

func reset(values: inout vector.Vec<String>) -> Int uses mem:
    return vector.clear<String>(values)

func main() -> Int uses alloc, mem:
    var values = vector.with_capacity<String>(1)
    let label: String = "owned".copy()
    vector.push<String>(values, label)
    ALIAS
    CALL
    return RESULT
`
	const view = "let view = vector.as_slice<String>(values)"
	const element = "let item = core.string_borrow(vector.as_slice<String>(values)[0])"
	for _, row := range []struct {
		name, alias, call, result, want string
	}{
		{"direct", view, "vector.clear<String>(values)", "view.len", "view"},
		{"forwarded", view, "reset(values)", "view.len", "view"},
		{"element", element, "reset(values)", "item.len", "item"},
	} {
		t.Run(row.name, func(t *testing.T) {
			code := strings.NewReplacer(
				"ALIAS", row.alias, "CALL", row.call, "RESULT", row.result,
			).Replace(source)
			_, err := buildVectorClearFixture(t, code, "normal")
			if err == nil || !strings.Contains(err.Error(), "has no disjoint-owner proof") ||
				!strings.Contains(err.Error(), "local '"+row.want+"'") {
				t.Fatalf("want refusal for live alias %q, got %v", row.want, err)
			}
		})
	}
}

func TestNativeCollectionDropPrefixChecksBounds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native prefix checks require Linux x86-64")
	}
	const source = `func main() -> Int uses alloc, mem:
    var values: []String = core.collection_new<String>(3)
    let first: String = "first".copy()
    let second: String = "second".copy()
    values[0] = first
    values[1] = second
    core.__collection_drop_prefix_internal(values, COUNT)
    return values[INDEX].len
`
	for _, row := range []struct {
		name, count, index string
		exit               int
		trap               bool
	}{
		{"empty prefix", "0", "0", 5, false},
		{"untouched tail", "1", "1", 6, false},
		{"vacant record", "1", "0", 1, true},
		{"negative count", "-1", "1", 1, true},
		{"excess count", "4", "1", 1, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			code := strings.NewReplacer("COUNT", row.count, "INDEX", row.index).Replace(source)
			path, err := buildVectorClearFixture(t, code, "optimized")
			if err != nil {
				t.Fatal(err)
			}
			if row.trap {
				run(t, path, row.exit, "")
			} else {
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, row.exit, 3)
			}
		})
	}
}

func buildVectorClearFixture(t *testing.T, source, lane string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "app.tetra")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "vector-clear")
	opt := compiler.BuildOptions{
		Jobs: 1, ReleaseOptimize: lane == "optimized", MemoryRuntimeV2: lane != "auto",
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt)
	return output, err
}
