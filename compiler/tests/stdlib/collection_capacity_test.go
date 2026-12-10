package stdlib_test

import (
	"runtime"
	"testing"

	"tetra_language/compiler/tests/testkit"
)

func TestNativeCompactCollectionGrowth(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native collection fixture requires Linux x86-64")
	}
	const program = `module app
import lib.core.collections.hash as packed
import lib.core.collections.owned_hash as owned
import lib.core.collections.vector as vec

func vector_case() -> Bool uses alloc, mem:
    var values = vec.with_capacity<u16>(1024)
    if !vec.push<u16>(values, 42u16) || !vec.reserve<u16>(values, 1024):
        return false
    return vec.capacity<u16>(values) == 1536 && vec.as_slice<u16>(values)[0] == 42u16

// This hash puts all keys in the last bucket of the 6144-bucket table.
func collide(key: Int) -> u64:
    return 985u64

func equal(left: Int, right: Int) -> Bool:
    return left == right

func packed_case() -> Bool uses alloc, mem:
    var table = packed.new<Int, Int>(collide, equal)
    if !packed.reserve<Int, Int>(table, 3072):
        return false
    for key in 0..<16:
        if !packed.insert<Int, Int>(table, key, key + 100):
            return false
    if !packed.reserve<Int, Int>(table, 3057):
        return false
    let result = packed.remove<Int, Int>(table, 0)
    if let value = result:
        if value != 100:
            return false
    else:
        return false
    return table.len == 15 && packed.contains<Int, Int>(table, 15)

func owned_case() -> Bool uses alloc, mem:
    var table = owned.new<Int, String>()
    if !owned.reserve<Int, String>(table, 3072) || owned.capacity<Int, String>(table) != 3072:
        return false
    // Both keys land at the last bucket after growth; removal moves the second key.
    let first_text = core.string_copy("item")
    let first = owned.entry<Int, String>(9517, first_text)
    if !owned.insert<Int, String>(table, first):
        return false
    let second_text = core.string_copy("item")
    let second = owned.entry<Int, String>(17407, second_text)
    if !owned.insert<Int, String>(table, second) || !owned.reserve<Int, String>(table, 3071):
        return false
    if owned.capacity<Int, String>(table) != 4608:
        return false
    let result = owned.remove<Int, String>(table, 9517)
    if let row = result:
        if row.value.len != 4:
            return false
    else:
        return false
    return table.len == 1 && owned.contains<Int, String>(table, 17407)

func main() -> Int uses alloc, mem:
    if !vector_case():
        return 1
    if !packed_case():
        return 2
    if !owned_case():
        return 3
    return 0
`
	path, err := buildVectorFixture(t, program, "optimized")
	if err != nil {
		t.Fatal(err)
	}
	if output, status := testkit.RunBinaryCombined(t, path); status != 0 || output != "" {
		t.Fatalf("compact collection growth exited %d: %s", status, output)
	}
}
