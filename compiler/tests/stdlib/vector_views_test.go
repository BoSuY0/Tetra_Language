package stdlib_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func TestNativeVectorBorrowedIteration(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app
import lib.core.collections.vector as vector

struct Row:
    key: Int
    label: String
    bytes: []u8

func texts() -> Int uses alloc, mem:
    var values = vector.with_capacity<String>(2)
    let first: String = "five!".copy()
    let second: String = "x".copy()
    vector.push<String>(values, first)
    vector.push<String>(values, second)
    var cursor = vector.iter()
    var size: Int = 0
    while true:
        let selection = vector.next<String>(values, cursor)
        if let text = selection:
            size += text.len
        else:
            break
    vector.clear<String>(values)
    return size - 6 + values.len

func first_row(values: borrow vector.Vec<Row>) -> borrow Row? uses mem:
    let item = vector.get<Row>(values, 0)
    return item

func make_row() -> Row uses alloc, mem:
    var bytes = core.make_u8(1)
    bytes[0] = 17u8
    return Row(key: 4, label: "entry".copy(), bytes: bytes)

func rows() -> Int uses alloc, mem:
    var values = vector.with_capacity<Row>(1)
    let row = make_row()
    vector.push<Row>(values, row)
    let seen = first_row(values)
    var cursor = vector.iter()
    let repeated = vector.next<Row>(values, cursor)
    let missing = vector.next<Row>(values, cursor)
    if let unused = missing:
        return 2
    if let first = seen:
        if first.key != 4 || first.label.len != 5 || first.bytes[0] != 17u8:
            return 3
    else:
        return 3
    if let again = repeated:
        return again.bytes[0] as Int - 17
    return 4

func buffers() -> Int uses alloc, mem:
    var values = vector.with_capacity<[]u8>(1)
    let bytes = core.make_u8(4)
    vector.push<[]u8>(values, bytes)
    let before = vector.get<[]u8>(values, -1)
    let after = vector.get<[]u8>(values, 1)
    if let bad_index = before:
        return 5
    if let past_end = after:
        return 6
    if let data = (vector.get<[]u8>(values, 0)):
        return data.len - 4
    return 7

func main() -> Int uses alloc, mem:
    let text_status = texts()
    if text_status != 0:
        return text_status
    let row_status = rows()
    if row_status != 0:
        return row_status
    return buffers()
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			// Three backings, three Strings, and two byte slices. Reads allocate nothing.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 3+3+2)
		})
	}
}

func TestVectorBorrowRejectsGrowthWithLiveElement(t *testing.T) {
	const source = `module app
import lib.core.collections.vector as vector

func main() -> Int uses alloc, mem:
    var values = vector.with_capacity<String>(1)
    let text: String = "guard".copy()
    vector.push<String>(values, text)
    let seen = vector.get<String>(values, 0)
    vector.reserve<String>(values, 2)
    if let item = seen:
        return item.len - 5
    return 1
`
	_, err := buildVectorFixture(t, source, "normal")
	want := "no disjoint-owner proof"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want %q, got %v", want, err)
	}
}

func TestCollectionElementBorrowRejectsOwnerChanges(t *testing.T) {
	const prefix = `module app

func get(values: borrow [][]u8, index: Int) -> borrow []u8? uses mem:
    if index < 0 || index >= values.len:
        return none
    return values[index]

func main() -> Int uses alloc, mem:
    var values = core.collection_new<[]u8>(1)
    let bytes = core.make_u8(4)
    values[0] = bytes
    let seen = get(values, 0)
`
	const suffix = `    if let item = seen:
        return item.len - 4
    return 1
`
	for _, row := range []struct{ name, change string }{
		{"overwrite", "    let fresh = core.make_u8(3)\n    values[0] = fresh\n"},
		{"take", "    let moved: []u8 = values[0]\n    drop(moved)\n"},
		{"move", "    let moved = values\n    drop(moved)\n"},
		{"drop", "    drop(values)\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildVectorFixture(t, prefix+row.change+suffix, "normal")
			want := "'seen' borrows a collection element"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
		})
	}
}

func TestCollectionElementBorrowRejectsScopeEscape(t *testing.T) {
	const source = `module app

func get(values: borrow []String, index: Int) -> borrow String? uses mem:
    if index < 0 || index >= values.len:
        return none
    return values[index]

func main() -> Int uses alloc, mem:
    var escaped: String? = none
    if true:
        var values = core.collection_new<String>(1)
        let text: String = "scope".copy()
        values[0] = text
        let view = get(values, 0)
        escaped = view
    if let item = escaped:
        return item.len - 5
    return 1
`
	_, err := buildVectorFixture(t, source, "normal")
	want := "collection element borrow cannot leave the scope of 'values'"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want %q, got %v", want, err)
	}
}
