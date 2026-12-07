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
