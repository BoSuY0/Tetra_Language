package stdlib_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeOwnedHashMap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	fixture := testkit.RepoPath(t, "examples", "cli", "stdlib", "owned_hash.tetra")
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "owned-hash")
			opt := compiler.BuildOptions{
				Jobs: 1, ReleaseOptimize: lane == "optimized", MemoryRuntimeV2: lane != "auto",
			}
			if _, err := compiler.BuildFileWithStatsOpt(fixture, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			// Four backings, 21 values, two String keys, and two byte buffers.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 4+21+2+2)
		})
	}
}

func TestOwnedHashMapRejectsMutationWithLiveEntry(t *testing.T) {
	const prefix = `module app
import lib.core.collections.owned_hash as hash

func main() -> Int uses alloc, mem:
    var table = hash.new<Int, String>()
    let payload = "first".copy()
    let first = hash.entry<Int, String>(3, payload)
    hash.insert<Int, String>(table, first)
    let other = "second".copy()
    let staged = hash.entry<Int, String>(3, other)
    let view = hash.get<Int, String>(table, 3)
`
	const end = `    if let item = view:
        return item.value.len - 5
    return 1
`
	for _, row := range []struct{ name, action string }{
		{"reserve", "    hash.reserve<Int, String>(table, 20)\n"},
		{"insert", "    hash.insert<Int, String>(table, staged)\n"},
		{"remove", "    let removed = hash.remove<Int, String>(table, 3)\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildVectorFixture(t, prefix+row.action+end, "normal")
			want := "local 'view' has no disjoint-owner proof"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
		})
	}
}

const ownedSetPrefix = `module app
import lib.core.collections.owned_hash as hash

func main() -> Int uses alloc, mem:
    var set = hash.new_set<String>()
    let key = "first".copy()
    if !hash.set_insert<String>(set, key):
        return 2
`

func TestNativeOwnedHashSet(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = ownedSetPrefix + `    let duplicate = "first".copy()
    if !hash.set_insert<String>(set, duplicate):
        return 3
    if set.len != 1 || !hash.set_contains<String>(set, "first"):
        return 4
    let second = "é".copy()
    if !hash.set_insert<String>(set, second) || !hash.set_reserve<String>(set, 20):
        return 5
    if !hash.set_contains<String>(set, "é") || set.len != 2:
        return 6
    if !hash.set_remove<String>(set, "é") || hash.set_remove<String>(set, "é"):
        return 7
    if set.len != 1 || hash.set_contains<String>(set, "é"):
        return 8
    var cursor = hash.iter()
    let selected = hash.set_next<String>(set, cursor)
    if let row = selected:
        if !hash.key<String, Bool>(row).key_equals("first"):
            return 9
    else:
        return 10
    let more = hash.set_next<String>(set, cursor)
    if let unexpected = more:
        return 11
    return 0
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			// Two backings and three keys. Replacement and removal release a key each.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 5)
		})
	}
}

func TestOwnedHashSetRejectsRemovalWithBorrowedKey(t *testing.T) {
	const source = ownedSetPrefix + `    var cursor = hash.iter()
    let view = hash.set_next<String>(set, cursor)
    if let row = view:
        let alias = hash.key<String, Bool>(row)
        if hash.set_remove<String>(set, alias):
            return 0
    return 3
`
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "no disjoint-owner proof") {
		t.Fatalf("want a live key borrow refusal, got %v", err)
	}
}

const ownedHashEditFixture = `module app
import lib.core.collections.owned_hash as hash

struct Replace:
    enabled: Bool

extension Replace:
    func edit(self: borrow Replace, old: borrow String) -> String uses alloc, mem:
        if self.enabled && old.len == 5:
            return "edited".copy()
        return old.copy()

impl Replace: hash.ValueEditor:
    type Value = String

func main() -> Int uses alloc, mem:
    var table = hash.new<String, String>()
    let key = "test".copy()
    let value = "first".copy()
    let row = hash.entry<String, String>(key, value)
    if !hash.insert<String, String>(table, row):
        return 1
    let editor = Replace(enabled: true)
`

func TestNativeOwnedHashEditsValue(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = ownedHashEditFixture + `    if hash.get_mut<String, String, Replace>(
        table, "missing", editor
    ):
        return 2
    if !hash.get_mut<String, String, Replace>(table, "test", editor):
        return 3
    if table.len != 1:
        return 4
    let result = hash.get<String, String>(table, "test")
    if let current = result:
        return current.value.len - 6
    return 5
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			// One backing, one key, and two values. A missing key skips the editor.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 4)
		})
	}
}

func TestOwnedHashRejectsEditWithLiveValue(t *testing.T) {
	const source = ownedHashEditFixture + `    let before = hash.get<String, String>(table, "test")
    hash.get_mut<String, String, Replace>(table, "test", editor)
    if let view = before:
        return view.value.len - 5
    return 1
`
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "no disjoint-owner proof") {
		t.Fatalf("want a live value borrow refusal, got %v", err)
	}
}
