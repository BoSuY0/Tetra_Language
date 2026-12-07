package stdlib_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func TestNativeOwnedVectorTake(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app
import lib.core.collections.vector as vector

struct Row:
    key: Int
    text: String
    data: []u8

struct Payload:
    bytes: []u8
    size: Int

func make_row(key: Int) -> Row uses alloc, mem:
    var bytes = core.make_u8(1)
    bytes[0] = key as u8
    return Row(key: key, text: "row".copy(), data: bytes)

func rows() -> Int uses alloc, mem:
    var values = vector.with_capacity<Row>(7)
    for i in 0..<4:
        let row = make_row(i)
        if !vector.push<Row>(values, row):
            return 1
    let negative = vector.remove<Row>(values, -1)
    let past = vector.remove<Row>(values, 4)
    values.len = 8
    let oversize = vector.remove<Row>(values, 0)
    values.len = 4
    let middle = vector.remove<Row>(values, 1)
    let last = vector.pop<Row>(values)
    if values.len != 2 || vector.capacity<Row>(values) != 7:
        return 2
    let fresh = make_row(8)
    if !vector.push<Row>(values, fresh):
        return 3
    let view = vector.as_slice<Row>(values)
    if view.len != 3 || view[0].key != 0 || view[1].key != 2 || view[2].key != 8:
        return 4
    if let middle_row = middle:
        if middle_row.key != 1 || middle_row.data[0] != 1 || middle_row.text.len != 3:
            return 5
    else:
        return 5
    if let last_row = last:
        if last_row.key != 3 || last_row.data[0] != 3 || last_row.text.len != 3:
            return 6
    else:
        return 6
    if let missing_negative = negative:
        return 7
    if let missing_past = past:
        return 7
    if let missing_oversize = oversize:
        return 7
    return 0

func strings() -> Int uses alloc, mem:
    var values = vector.with_capacity<String>(2)
    let empty = vector.pop<String>(values)
    let first: String = "first".copy()
    let second: String = "two".copy()
    vector.push<String>(values, first)
    vector.push<String>(values, second)
    let tail = vector.pop<String>(values)
    let head = vector.remove<String>(values, 0)
    if values.len != 0 || vector.capacity<String>(values) != 2:
        return 8
    if let text = empty:
        return 9
    if let text = tail:
        if text.len != 3:
            return 10
    else:
        return 10
    if let text = head:
        return text.len - 5
    return 11

func buffers() -> Int uses alloc, mem:
    var values = vector.with_capacity<Payload>(1)
    let data = Payload(bytes: core.make_u8(4), size: 3)
    if !vector.push<Payload>(values, data):
        return 12
    let result = vector.pop<Payload>(values)
    if let payload = result:
        return payload.bytes.len + payload.size - 7
    return 13

func drain() -> Int uses alloc, mem:
    var values = vector.with_capacity<String>(2)
    for i in 0..<2:
        let word: String = "owned".copy()
        vector.push<String>(values, word)
    var size: Int = 0
    while values.len > 0:
        let item = vector.pop<String>(values)
        if let text = item:
            size += text.len
    return size - 10

func main() -> Int uses alloc, mem:
    let status = rows()
    if status != 0:
        return status
    let text_status = strings()
    if text_status != 0:
        return text_status
    let buffer_status = buffers()
    if buffer_status != 0:
        return buffer_status
    return drain()
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			// Four backings, five rows with two leaves each, four Strings, and one byte slice.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 4+5*2+4+1)
		})
	}
}

func TestOwnedVectorTakeRejectsAliases(t *testing.T) {
	const source = `module app
import lib.core.collections.vector as vector

func main() -> Int uses alloc, mem:
    var values = vector.with_capacity<String>(2)
    let text: String = "owned".copy()
    vector.push<String>(values, text)
    ALIAS
    let removed = TAKE
    return view.len
`
	for _, row := range []struct{ name, alias, take string }{
		{"pop", "vector.as_slice<String>(values)", "vector.pop<String>(values)"},
		{"remove", "vector.as_slice<String>(values)", "vector.remove<String>(values, 0)"},
		{
			"element", "core.string_borrow(vector.as_slice<String>(values)[0])",
			"vector.pop<String>(values)",
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			code := strings.NewReplacer("ALIAS", "let view = "+row.alias, "TAKE", row.take).
				Replace(source)
			_, err := buildVectorFixture(t, code, "normal")
			want := "local 'view' has no disjoint-owner proof"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
		})
	}
}
