package stdlib_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

const backedPageConstructorSource = `module app

struct Entry:
    key: String
    value: Int

struct Pages:
    nodes: []i32
    records: []Entry
    root: Int
    len: Int

func new_pages(size: Int) -> Pages uses alloc, mem:
    let records = size
    let p = Pages(nodes: core.make_i32(size * 4), records: core.collection_new<Entry>(records),
        root: 0, len: 0)
    return p

func open(size: Int) -> Pages uses alloc, mem:
    let p = new_pages(size)
    return p

func main() -> Int uses alloc, mem:
    var p = open(8)
    if p.nodes.len != 32 || p.records.len != 8 || p.root != 0:
        return 1
    p.nodes[29] = 17
    if p.nodes[29] != 17 || core.__collection_slot_live_internal(p.records, 7):
        return 2
    return 0
`

func TestNativeCollectionWithScalarDirectory(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, backedPageConstructorSource, lane)
			if err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 2)
		})
	}
}

func TestCollectionRejectsBorrowedScalarDirectory(t *testing.T) {
	source := strings.Replace(backedPageConstructorSource, "open(size: Int)",
		"open(size: Int, borrowed: borrow []i32)", 1)
	source = strings.Replace(source, "let p = new_pages(size)",
		"let p = Pages(nodes: borrowed, records: core.collection_new<Entry>(size), root: 0, len: 0)", 1)
	source = strings.Replace(source, "var p = open(8)",
		"let nodes = core.make_i32(32)\n    var p = open(8, nodes)", 1)
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "aggregate with a collection field") {
		t.Fatalf("want a borrowed directory refusal, got %v", err)
	}
}

const directoryRelocateFunction = `func fits(p: inout Pages, count: Int) -> Bool uses mem:
    return p.len + count <= p.records.len

func push(p: inout Pages, entry: consume Entry) -> Bool uses mem:
    if !fits(p, 1):
        return false
    p.records[p.len] = entry
    p.len += 1
    return true

func move_entry(p: inout Pages) -> Bool uses mem:
    p.nodes[0] = 4
    core.__collection_relocate_internal(p.records, p.nodes[0], 0)
    return p.nodes[0] == 4

`

func TestNativeDirectoryWritebackKeepsBothOwners(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	start := strings.Index(backedPageConstructorSource, "func main")
	source := backedPageConstructorSource[:start] + directoryRelocateFunction + `
func main() -> Int uses alloc, mem:
    var p = open(8)
    let key = "entry".copy()
    let entry = Entry(key: key, value: 47)
    if !push(p, entry) || !move_entry(p):
        return 1
    if p.nodes[0] != 4 || p.records[4].value != 47 || p.records[4].key.len != 5:
        return 2
    if core.__collection_slot_live_internal(p.records, 0):
        return 3
    return 0
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 3)
		})
	}
}

func TestDirectoryWritebackRejectsLiveView(t *testing.T) {
	start := strings.Index(backedPageConstructorSource, "func main")
	source := backedPageConstructorSource[:start] + directoryRelocateFunction + `
func main() -> Int uses alloc, mem:
    var p = open(8)
    let view = core.slice_prefix<Int>(p.nodes, 1)
    move_entry(p)
    return view[0]
`
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "local 'view' has no disjoint-owner proof") {
		t.Fatalf("want a live directory view refusal, got %v", err)
	}
}

func TestNativeDirectoryGrowthRetiresBothBackings(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	start := strings.Index(backedPageConstructorSource, "func main")
	source := strings.Replace(backedPageConstructorSource[:start], "module app",
		"module app\nimport lib.core.collections.storage as storage", 1) + directoryRelocateFunction + `
func move_records(old: inout []Entry, count: Int, size: Int) -> []Entry uses alloc, mem:
    var next = core.collection_new<Entry>(size)
    core.collection_transfer(next, 0, old, 0, count)
    return next

func grow(p: inout Pages, size: Int) -> Bool uses alloc, mem:
    p.records = move_records(p.records, p.len, size)
    p.nodes = storage.copy_packed<Int>(p.nodes, p.nodes.len, size * 4)
    return p.records.len == size

func main() -> Int uses alloc, mem:
    var p = open(8)
    p.nodes[29] = 47
    let key = "entry".copy()
    let entry = Entry(key: key, value: 47)
    if !push(p, entry) || !grow(p, 16):
        return 1
    if p.nodes.len != 64 || p.nodes[29] != 47:
        return 2
    if p.records[0].value != 47 || p.records[0].key.len != 5:
        return 3
    if core.__collection_slot_live_internal(p.records, 15):
        return 4
    return 0
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 5)
		})
	}
}
