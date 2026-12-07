package stdlib_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func TestNativeSparseCollectionRelocation(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app

struct Entry:
    score: Int
    label: String
    data: []u8

func live(slots: borrow []Entry, index: Int) -> Bool uses mem:
    return core.__collection_slot_live_internal(slots, index)

func main() -> Int uses alloc, mem:
    var slots = core.collection_new<Entry>(4)
    if live(slots, 0) || live(slots, 3):
        return 2
    var bytes = core.make_u8(1)
    bytes[0] = 71u8
    let row = Entry(score: 17, label: "entry".copy(), data: bytes)
    slots[3] = row
    if !live(slots, 3):
        return 3
    core.__collection_relocate_internal(slots, 1, 3)
    if live(slots, 3) || !live(slots, 1):
        return 4
    core.__collection_relocate_internal(slots, 0, 1)
    if live(slots, 1) || !live(slots, 0):
        return 5
    if slots[0].score != 17 || slots[0].label.len != 5 || slots[0].data[0] != 71u8:
        return 6
    core.__collection_drop_prefix_internal(slots, 1)
    if live(slots, 0):
        return 7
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

func TestNativeSparseCollectionChecksOperands(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native bounds checks require Linux x86-64")
	}
	const prefix = `module app

func main() -> Int uses alloc, mem:
    var slots = core.collection_new<String>(4)
    let first = "first".copy()
    let second = "second".copy()
    slots[0] = first
    slots[1] = second
`
	for _, row := range []struct{ name, operation string }{
		{"occupied destination", "core.__collection_relocate_internal(slots, 1, 0)"},
		{"empty source", "core.__collection_relocate_internal(slots, 3, 2)"},
		{"same slot", "core.__collection_relocate_internal(slots, 0, 0)"},
		{"move outside backing", "core.__collection_relocate_internal(slots, 4, 0)"},
		{"negative slot", "let present = core.__collection_slot_live_internal(slots, -1)"},
		{"slot outside backing", "let present = core.__collection_slot_live_internal(slots, 4)"},
	} {
		t.Run(row.name, func(t *testing.T) {
			path, err := buildVectorFixture(t, prefix+"    "+row.operation+"\n    return 0\n", "normal")
			if err != nil {
				t.Fatal(err)
			}
			run(t, path, 1, "")
		})
	}
}

func TestSparseCollectionRejectsBorrowedRelocation(t *testing.T) {
	const source = `module app

func main() -> Int uses alloc, mem:
    var slots = core.collection_new<String>(2)
    let word = "first".copy()
    slots[0] = word
    let view = core.slice_prefix<String>(slots, 1)
    core.__collection_relocate_internal(slots, 1, 0)
    return view[0].len - 5
`
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "no disjoint-owner proof") {
		t.Fatalf("want a live borrow refusal, got %v", err)
	}
}

const sparseCollectionTakeSource = `module app

struct Entry:
    key: Int
    label: String
    data: []u8

struct Table:
    slots: []Entry
    len: Int

func new_table() -> Table uses alloc, mem:
    let table = Table(slots: core.collection_new<Entry>(8), len: 0)
    return table

func entry() -> Entry uses alloc, mem:
    var bytes = core.make_u8(1)
    bytes[0] = 91u8
    let label = "first".copy()
    let row = Entry(key: 13, label: label, data: bytes)
    return row

func fits(table: inout Table, count: Int) -> Bool:
    return table.len + count <= table.slots.len

func push(table: inout Table, row: consume Entry) -> Bool uses mem:
    if !fits(table, 1):
        return false
    table.slots[table.len] = row
    table.len += 1
    return true

func take(table: inout Table, index: Int, other: Int) -> Entry? uses mem:
    if table.len <= 0:
        return none
    if index < 0:
        return none
    if index >= table.slots.len:
        return none
    if !core.__collection_slot_live_internal(table.slots, index):
        return none
    let count = table.len - 1
    let removed: Entry = table.slots[index]
    table.len = count
    return removed

func main() -> Int uses alloc, mem:
    var table = new_table()
    let row = entry()
    if !push(table, row):
        return 2
    core.__collection_relocate_internal(table.slots, 6, 0)
    let absent = take(table, 3, 6)
    if let unexpected = absent:
        return 3
    if table.len != 1:
        return 4
    let occupied = take(table, 6, 3)
    if let bucket = occupied:
        if bucket.key != 13 || bucket.label.len != 5 || bucket.data[0] != 91u8:
            return 5
    else:
        return 6
    if table.len != 0 || core.__collection_slot_live_internal(table.slots, 6):
        return 7
    return 0
`

func TestNativeSparseCollectionTake(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	for _, lane := range []string{"normal", "optimized"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, sparseCollectionTakeSource, lane)
			if err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 3)
		})
	}
}

func TestSparseCollectionTakeRejectsDifferentGuardIndex(t *testing.T) {
	source := strings.Replace(sparseCollectionTakeSource,
		"core.__collection_slot_live_internal(table.slots, index)",
		"core.__collection_slot_live_internal(table.slots, other)", 1)
	_, err := buildVectorFixture(t, source, "normal")
	if err == nil || !strings.Contains(err.Error(), "must be restored on every exit") {
		t.Fatalf("want take refusal for a different slot, got %v", err)
	}
}

func TestNativeCollectionRestoresEditedRecord(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app

struct Row:
    label: String
    value: Int

func update(slots: inout []Row, at: Int, replacement: Int) -> Int uses mem:
    var current: Row = slots[at]
    current.value = replacement
    slots[at] = current
    return 0

func main() -> Int uses alloc, mem:
    var items = core.collection_new<Row>(1)
    let label = "key".copy()
    let row = Row(label: label, value: 11)
    items[0] = row
    update(items, 0, 22)
    if items[0].value != 22 || items[0].label.len != 3:
        return 1
    return 0
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 2)
		})
	}
}
