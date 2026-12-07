package stdlib_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func TestNativeVectorOfOwnedBuffers(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires Linux x86-64")
	}
	const source = `module app
import lib.core.collections.vector as vector

func packet(tag: u8, length: Int) -> []u8 uses alloc, mem:
    var data = core.make_u8(length)
    data[0] = tag
    return data

func prefix_ok(values: borrow vector.Vec<[]u8>) -> Bool uses mem:
    let items = vector.as_slice<[]u8>(values)
    var tags: Int = 0
    for item in items:
        tags = tags * 100 + (item[0] as Int)
    return items.len == 3 && tags == 112233

func main() -> Int uses alloc, mem:
    var values = vector.with_capacity<[]u8>(1)
    let first = packet(11u8, 1)
    if !vector.push<[]u8>(values, first):
        return 1
    let last = packet(33u8, 3)
    if !vector.push<[]u8>(values, last) || vector.capacity<[]u8>(values) != 4:
        return 2
    let middle = packet(22u8, 2)
    if !vector.insert<[]u8>(values, 1, middle):
        return 2
    if !vector.reserve<[]u8>(values, 9) || !prefix_ok(values):
        return 3
    let removed = vector.remove<[]u8>(values, 1)
    let tail = vector.pop<[]u8>(values)
    vector.clear<[]u8>(values)
    if values.len != 0 || vector.capacity<[]u8>(values) != 12:
        return 4
    let replacement = packet(44u8, 4)
    if !vector.push<[]u8>(values, replacement):
        return 5
    if let data = removed:
        if data.len != 2 || data[0] != 22u8:
            return 6
    else:
        return 6
    if let data = tail:
        if data.len != 3 || data[0] != 33u8:
            return 7
    else:
        return 7
    return vector.as_slice<[]u8>(values)[0][0] as Int - 44
`
	for _, lane := range []string{"normal", "optimized", "auto"} {
		t.Run(lane, func(t *testing.T) {
			path, err := buildVectorFixture(t, source, lane)
			if err != nil {
				t.Fatal(err)
			}
			// Three backings and four packets. Moves allocate no copies.
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 3+4)
		})
	}
}

func TestVectorOfOwnedBuffersRejectsBorrowedGrowth(t *testing.T) {
	const source = `module app
import lib.core.collections.vector as vector

func main() -> Int uses alloc, mem:
    var values = vector.with_capacity<[]u8>(1)
    let value = core.make_u8(1)
    vector.push<[]u8>(values, value)
    let view = vector.as_slice<[]u8>(values)
    vector.reserve<[]u8>(values, 2)
    return view[0].len
`
	_, err := buildVectorFixture(t, source, "normal")
	want := "local 'view' has no disjoint-owner proof"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want %q, got %v", want, err)
	}
}
