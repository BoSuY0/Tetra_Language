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

func TestNativeOwnedVectorReserveRetainsPrefix(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	// Seed the backing directly so this test exercises reserve independently of push.
	const fixture = `
func seed(items: inout []String, index: Int, text: borrow String) -> Int uses alloc, mem:
    let value: String = core.string_copy(text)
    items[index] = value
    return 0

func label_bytes(value: borrow String) -> u64:
    var bytes = 0u64
    for byte in value:
        bytes = (bytes << 8) | (byte as u64)
    return bytes

func main() -> Int uses alloc, mem:
    var values = with_capacity<String>(4)
    seed(values.items, 0, "left")
    seed(values.items, 1, "right")
    values.len = 2
    if !reserve<String>(values, 2) || capacity<String>(values) != 4:
        return 1
    if !reserve<String>(values, 3) || capacity<String>(values) != 8:
        return 2
    if !reserve<String>(values, 15) || capacity<String>(values) != 17:
        return 3
    let prefix = as_slice<String>(values)
    if prefix.len != 2 || prefix[0].len != 4 || prefix[1].len != 5:
        return 4
    if label_bytes(prefix[0]) != label_bytes("left"):
        return 5
    if label_bytes(prefix[1]) != label_bytes("right"):
        return 6
    return 0
`
	rel := filepath.Join("lib", "core", "collections", "vector.tetra")
	root := testkit.RepoRoot(t)
	source, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	entry := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(entry), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry, append(source, fixture...), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, lane := range []struct {
		name     string
		optimize bool
	}{{"normal", false}, {"optimized", true}} {
		t.Run(lane.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "vector-reserve")
			opt := compiler.BuildOptions{
				Jobs: 1, ReleaseOptimize: lane.optimize, MemoryRuntimeV2: true,
				DependencyRoots: []compiler.ModuleRoot{{Root: root}},
			}
			if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, output, 0, 3+2)
		})
	}
}

func TestNativePackedVectorReserveLegacy(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("this fixture uses Linux x86-64 allocation")
	}
	const fixture = `module app
import lib.core.collections.vector as vector

func main() -> Int uses alloc, mem:
    var values = vector.new<u16>()
    if !vector.push<u16>(values, 123u16) || !vector.reserve<u16>(values, 8):
        return 1
    let middle = 321u16
    if !vector.insert<u16>(values, 0, middle):
        return 2
    let prefix = vector.as_slice<u16>(values)
    if prefix.len != 2 || prefix[0] != middle || prefix[1] != 123u16:
        return 3
    let capacity_before = vector.capacity<u16>(values)
    vector.clear<u16>(values)
    let cleared = vector.as_slice<u16>(values)
    if cleared.len != 0 || vector.capacity<u16>(values) != capacity_before:
        return 4
    return 0
`
	dir := t.TempDir()
	entry := filepath.Join(dir, "app.tetra")
	if err := os.WriteFile(entry, []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "vector")
	opt := compiler.BuildOptions{
		Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
	}
	if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	run(t, output, 0, "")
}

func TestNativeOwnedVectorGrowth(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			entry := testkit.RepoPath(t, "examples", "cli", "stdlib", "owned_vector.tetra")
			output := filepath.Join(t.TempDir(), "vector-growth")
			opt := compiler.BuildOptions{
				Jobs: 1, ReleaseOptimize: lane == "optimized", MemoryRuntimeV2: lane != "auto",
			}
			if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			// Eight backings, 13 Strings, and five records with two owned fields each.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, output, 0, 8+13+5*2)
		})
	}
}

func TestNativeOwnedVectorGrowthRejectsAliases(t *testing.T) {
	const prefix = `module app
import lib.core.collections.vector as vector

func main() -> Int uses alloc, mem:
    var values = vector.with_capacity<String>(1)
    let label: String = core.string_copy("owned")
`
	for _, row := range []struct {
		name   string
		caller string
		want   string
	}{
		{
			name: "moved element",
			caller: `    vector.push<String>(values, label)
    return label.len
`,
			want: "cannot use consumed value 'label'",
		},
		{
			name: "live borrowed prefix",
			caller: `    let view = vector.as_slice<String>(values)
    vector.push<String>(values, label)
    return view.len
`,
			want: "local 'view' has no disjoint-owner proof",
		},
		{
			name: "insert moves element",
			caller: `    vector.insert<String>(values, 0, label)
    return label.len
`,
			want: "cannot use consumed value 'label'",
		},
		{
			name: "insert rejects live borrowed prefix",
			caller: `    let view = vector.as_slice<String>(values)
    vector.insert<String>(values, 0, label)
    return view.len
`,
			want: "local 'view' has no disjoint-owner proof",
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			entry := filepath.Join(dir, "app.tetra")
			if err := os.WriteFile(entry, []byte(prefix+row.caller), 0o600); err != nil {
				t.Fatal(err)
			}
			opt := compiler.BuildOptions{
				Jobs: 1, MemoryRuntimeV2: true,
				DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
			}
			output := filepath.Join(dir, "vector")
			_, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", opt)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("want %q, got %v", row.want, err)
			}
		})
	}
}
