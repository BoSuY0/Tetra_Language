package stdlib_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

const ownedTreeSource = `module app

import lib.core.collections.owned_btree as tree

func valid(row: borrow tree.Entry<Int, String>) -> Bool:
    return row.value.len == 1 || row.value.len == 3

func main() -> Int uses alloc, mem:
    var map = tree.new<Int, String>()
    for index in 0..<337:
        let value = "v".copy()
        let row = tree.entry<Int, String>((index * 127) % 337, value)
        if !tree.insert<Int, String>(map, row):
            return 1
    if map.len != 337 || !tree.each<Int, String>(map, valid):
        return 2
    let replacement = "new".copy()
    let update = tree.entry<Int, String>(143, replacement)
    if !tree.insert<Int, String>(map, update) || map.len != 337:
        return 3
    for check in 0..<337:
        let item = tree.get<Int, String>(map, check)
        if let found = item:
            if check == 143:
                if found.value.len != 3:
                    return 4
            else:
                if found.value.len != 1:
                    return 5
        else:
            return 6
    for deletion in 0..<337:
        let key = (deletion * 163) % 337
        if !tree.remove<Int, String>(map, key) || tree.contains<Int, String>(map, key):
            return 7
    if map.len != 0 || tree.remove<Int, String>(map, 0):
        return 8
    for replacement_key in 0..<337:
        let refill = "v".copy()
        let next = tree.entry<Int, String>(replacement_key, refill)
        if !tree.insert<Int, String>(map, next):
            return 9
    for verify in 0..<337:
        if !tree.contains<Int, String>(map, verify):
            return 10
    return 0
`

func TestNativeOwnedBTree(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, ownedTreeSource, lane)
			if err != nil {
				t.Fatal(err)
			}
			// Two backings, five pairs of replacements, and every inserted string.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 2+2*5+2*337+1)
		})
	}
}

const ownedTreeKeySource = `module app

import lib.core.collections.owned_btree as tree

func value_at(map: borrow tree.BTreeMap<String, Int>, key: borrow String) -> Int uses mem:
    let item = tree.get<String, Int>(map, key)
    if let row = item:
        return row.value
    return -1

func main() -> Int uses alloc, mem:
    var map = tree.new<String, Int>()
    let short = "prefix".copy()
    let first = tree.entry<String, Int>(short, 10)
    if !tree.insert<String, Int>(map, first):
        return 1
    let long = "prefix-more".copy()
    let second = tree.entry<String, Int>(long, 20)
    if !tree.insert<String, Int>(map, second):
        return 1
    let other = "other".copy()
    let third = tree.entry<String, Int>(other, 30)
    if !tree.insert<String, Int>(map, third):
        return 2
    let same = "prefix".copy()
    let update = tree.entry<String, Int>(same, 47)
    if !tree.insert<String, Int>(map, update) || map.len != 3:
        return 3
    if value_at(map, "prefix") != 47 || value_at(map, "prefix-more") != 20:
        return 4
    if !tree.remove<String, Int>(map, "prefix") || value_at(map, "prefix") != -1:
        return 5
    return 0
`

func TestNativeOwnedBTreeKeys(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	path, err := buildVectorFixture(t, ownedTreeKeySource, "optimized")
	if err != nil {
		t.Fatal(err)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 6)
}

func TestOwnedBTreeRejectsRemovalWithLiveEntry(t *testing.T) {
	const end = `    if !tree.remove<String, Int>(map, "prefix")`
	const borrowed = `    let view = tree.get<String, Int>(map, "prefix")
    tree.remove<String, Int>(map, "prefix")
    if let row = view:
        return row.value
    return 0
`
	source := ownedTreeKeySource[:strings.Index(ownedTreeKeySource, end)] + borrowed
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "local 'view' has no disjoint-owner proof") {
		t.Fatalf("want a live entry borrow refusal, got %v", err)
	}
}
